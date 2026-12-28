package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/sultanhaseeb/OpsLocker/internal/profile"
	"github.com/sultanhaseeb/OpsLocker/internal/sshx"
	"github.com/sultanhaseeb/OpsLocker/internal/touchid"
	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// API is what the window can call. Its exported methods are reachable from the
// page, so each one checks its input and the lock itself.
type API struct {
	profiles profile.Store
	current  atomic.Pointer[opened]
	touch    touchid.Sensor
	ssh      *sshx.Manager
	app      *application.App

	reminders *reminders

	screenLocked func() bool
	window       func() unsafe.Pointer // the native window, for the fingerprint sign

	mu        sync.Mutex
	touched   time.Time
	picked    map[string]pickedKey // keys chosen from disk, not saved yet
	confirmed map[string]time.Time // what the user has confirmed, and until when
	recovery  string               // a recovery key that is on the screen, not saved yet
	clipboard string               // what we put there and still have to clear
	clearAt   time.Time
	terminals string // the profile that the open terminals belong to
}

// opened is the profile that is chosen on the lock screen or in use. Its ID is
// empty until there is a first profile.
type opened struct {
	id    string
	vault *vault.Vault
}

// vault is the vault of the chosen profile. Work that takes a while should ask
// once, because the user can lock it and choose another profile meanwhile.
func (a *API) vault() *vault.Vault { return a.current.Load().vault }

type pickedKey struct{ data []byte }

func NewAPI(dir string) *API {
	a := &API{profiles: profile.Store{Dir: dir}, touch: touchid.Find(), ssh: sshx.NewManager(), picked: map[string]pickedKey{}, confirmed: map[string]time.Time{}, reminders: newReminders(),
		screenLocked: screenLocked, window: func() unsafe.Pointer { return nil }}
	a.choose(a.profiles.Last())
	return a
}

// choose changes the profile and leaves the one before it locked.
func (a *API) choose(id string) {
	old := a.current.Swap(&opened{id, a.profiles.Vault(id)})
	a.forgetConfirmed()
	a.touch.Cancel()
	if old != nil {
		old.vault.Lock()
	}
}

// unlocked runs when a profile was opened. Terminals of another profile must not
// be in reach here, so they are closed. It returns false when the user chose
// another profile in the meantime.
func (a *API) unlocked(p *opened) bool {
	if a.current.Load() != p {
		p.vault.Lock()
		return false
	}
	a.touch.Cancel()
	a.mu.Lock()
	other := a.terminals != p.id
	a.terminals = p.id
	a.mu.Unlock()
	if other {
		a.ssh.CloseAll()
	}
	_ = a.profiles.Opened(p.id) // only to choose it next time
	if p.vault.QuickEnabled() {
		_ = p.vault.StartConfirm() // for those who had Touch ID before this existed
	}
	a.loadReminders(p, "", true)
	return true
}

func (a *API) start(app *application.App) {
	a.app = app
	go func() {
		for range time.Tick(time.Second) {
			a.tick()
		}
	}()
}

func (a *API) shutdown() {
	a.ssh.CloseAll()
	a.hideReminders(a.current.Load())
	a.vault().Lock()
	a.clearClipboard(true)
	a.handOver()
}

// now drops the monotonic clock, which stops while a laptop sleeps.
func now() time.Time { return time.Now().Round(0) }

func (a *API) tick() {
	a.clearClipboard(false)
	a.autoLock()
	a.remind(now()) // last, so that a locked screen never shows what a task is
}

func (a *API) autoLock() {
	if !a.vault().Unlocked() {
		return
	}
	limit := time.Duration(a.vault().Prefs().AutoLockMinutes) * time.Minute
	a.mu.Lock()
	idle := now().Sub(a.touched)
	a.mu.Unlock()
	if idle >= limit || a.screenLocked() {
		a.Lock()
	}
}

// State is what the window needs before anything is unlocked.
type State struct {
	Profiles []profile.Profile `json:"profiles"`
	Profile  string            `json:"profile"` // the ID of the chosen one
	Unlocked bool              `json:"unlocked"`
	Platform string            `json:"platform"`
	Version  string            `json:"version"`
	Path     string            `json:"path"`
	Recovery bool              `json:"recovery"` // whether there is a recovery key
	Prefs    vault.Prefs       `json:"prefs"`
	Envs     []vault.Env       `json:"envs"`    // empty while locked
	S3       *vault.Cloud      `json:"s3"`      // nil while locked, or without an S3 backup
	Ringing  int               `json:"ringing"` // reminders that wait for an answer
}

func (a *API) State() State {
	p := a.current.Load()
	return State{a.profiles.List(), p.id, p.vault.Unlocked(), runtime.GOOS, version, p.vault.Path(), p.vault.HasRecovery(), p.vault.Prefs(), p.vault.Envs(), p.vault.Cloud(),
		len(a.reminders.ringing(p.id))}
}

var errLockFirst = errors.New("lock the vault first")

// ChooseProfile selects the profile to unlock.
func (a *API) ChooseProfile(id string) error {
	if a.vault().Unlocked() {
		return errLockFirst
	}
	if !slices.ContainsFunc(a.profiles.List(), func(p profile.Profile) bool { return p.ID == id }) {
		return errors.New("that profile no longer exists")
	}
	if a.current.Load().id != id {
		a.choose(id)
	}
	return nil
}

// CreateProfile makes a profile with an empty vault and leaves it unlocked.
func (a *API) CreateProfile(name, password string) error {
	a.Touch()
	if a.vault().Unlocked() {
		return errLockFirst
	}
	id, v, err := a.profiles.Add(name, func(v *vault.Vault) error { return v.Create(password) })
	if v == nil {
		return err
	}
	p := &opened{id, v}
	a.current.Swap(p).vault.Lock()
	a.unlocked(p)
	return err
}

func (a *API) RenameProfile(name string) error {
	p := a.current.Load()
	if !p.vault.Unlocked() {
		return vault.ErrLocked
	}
	return a.profiles.Rename(p.id, name)
}

// DeleteProfile deletes the open profile, its vault and its daily backups.
func (a *API) DeleteProfile(password string) error {
	p := a.current.Load()
	if err := p.vault.CheckPassword(password); err != nil {
		return err
	}
	a.ssh.CloseAll()
	err := a.profiles.Delete(p.id) // this also locks it
	if err == nil {
		a.dropReminders(p.id)
		a.choose(a.profiles.Last())
	}
	a.Lock()
	return err
}

func (a *API) Unlock(password string) error {
	a.Touch()
	p := a.current.Load()
	if err := p.vault.Unlock(password); err != nil {
		return err
	}
	a.unlocked(p)
	return nil
}

// Lock forgets the keys. Open terminals keep running but take no input until
// the vault is unlocked again.
func (a *API) Lock() {
	p := a.current.Load()
	a.hideReminders(p)
	p.vault.Lock()
	a.forgetConfirmed()
	a.touch.Cancel()
	a.mu.Lock()
	for id, k := range a.picked {
		clear(k.data)
		delete(a.picked, id)
	}
	a.mu.Unlock()
	a.clearClipboard(true)
	if a.app != nil {
		a.app.Event.Emit("locked")
	}
}

// Touch tells the auto-lock timer that the user is here.
func (a *API) Touch() {
	a.mu.Lock()
	a.touched = now()
	a.mu.Unlock()
}

func (a *API) ChangePassword(current, next string) error {
	v := a.vault()
	return a.rekeyed(v, func() error { return v.ChangePassword(current, next) })
}

// rekeyed runs something that gives the vault a new data key, and moves Touch ID to it.
func (a *API) rekeyed(v *vault.Vault, change func() error) error {
	quick := v.QuickEnabled()
	if err := change(); err != nil {
		return err
	}
	if quick {
		// If this fails, Touch ID is off and the master password still works.
		_ = v.RenewQuick(a.touch)
	}
	return nil
}

// TouchID says whether this computer can use a fingerprint, and whether the user
// turned that on.
type TouchID struct {
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
}

func (a *API) TouchID() TouchID { return TouchID{a.touch.Available(), a.vault().QuickEnabled()} }

// UnlockTouchID shows the fingerprint sign at a place in the window and waits. It
// returns false when the wait ended without an answer, and the page may start again.
func (a *API) UnlockTouchID(at touchid.Spot) (bool, error) {
	p := a.current.Load()
	if p.vault.Unlocked() {
		return true, nil
	}
	err := p.vault.UnlockQuick(a.touch.In(a.window(), at))
	if errors.Is(err, touchid.ErrCancelled) {
		return a.vault().Unlocked(), nil // it also ends when the password opened the vault
	}
	if errors.Is(err, vault.ErrQuickStale) {
		_ = p.vault.DisableQuick() // so that the window offers to set it up again
	}
	a.Touch()
	return err == nil && a.unlocked(p), err
}

// CancelTouchID stops waiting for a finger.
func (a *API) CancelTouchID() { a.touch.Cancel() }

// MoveTouchID follows the page when the window changes size.
func (a *API) MoveTouchID(to touchid.Spot) { a.touch.Move(to) }

// SetTouchID turns fingerprint unlock on or off. Turning it on asks for a
// fingerprint, and returns false when the user cancels.
func (a *API) SetTouchID(on bool) (bool, error) {
	if !a.vault().Unlocked() {
		return false, vault.ErrLocked
	}
	if !on {
		return true, a.vault().DisableQuick()
	}
	err := a.vault().EnableQuick(a.touch)
	if errors.Is(err, touchid.ErrCancelled) {
		return false, nil
	}
	a.Touch()
	if err == nil {
		_ = a.vault().StartConfirm()
	}
	return err == nil, err
}

func (a *API) SetPrefs(p vault.Prefs) error {
	v := a.vault()
	if p.Confirm != vault.ConfirmOn {
		if err := a.confirm(v, toSettings); err != nil {
			return err
		}
	}
	return v.SetPrefs(p)
}

// SaveEnv adds an environment, or changes the one with that ID.
func (a *API) SaveEnv(e vault.Env) (vault.Env, error) {
	v := a.vault()
	if asks(v, e.ID) && !e.Ask {
		if err := a.confirm(v, toSettings); err != nil {
			return vault.Env{}, err
		}
	}
	return v.SaveEnv(e)
}

func (a *API) DeleteEnv(id string) error {
	v := a.vault()
	if asks(v, id) {
		if err := a.confirm(v, toSettings); err != nil {
			return err
		}
	}
	return v.DeleteEnv(id)
}

// ItemView is an item without its secrets.
type ItemView struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Name           string    `json:"name"`
	Project        string    `json:"project"`
	Env            string    `json:"env"`
	Tags           []string  `json:"tags"`
	URL            string    `json:"url"`
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	Username       string    `json:"username"`
	HasPassword    bool      `json:"hasPassword"`
	HasKey         bool      `json:"hasKey"`
	KeyType        string    `json:"keyType"`
	KeyFingerprint string    `json:"keyFingerprint"`
	LastUsedAt     time.Time `json:"lastUsedAt,omitzero"`
	Expires        time.Time `json:"expires,omitzero"`
	WarnDays       int       `json:"warnDays"` // from the first reminder to Expires
	Ringing        bool      `json:"ringing"`  // the window should show its reminder now
}

func view(i vault.Item) ItemView {
	var e vault.Expiry
	if i.Expiry != nil {
		e = *i.Expiry
	}
	return ItemView{i.ID, i.Kind, i.Name, i.Project, i.Env, append([]string{}, i.Tags...), i.URL, i.Host, i.Port, i.Username,
		i.Has(vault.Password), i.Has(vault.PrivateKey), i.KeyType, i.KeyFingerprint, i.LastUsedAt, e.At, e.Days, false}
}

func (a *API) List() ([]ItemView, error) {
	p := a.current.Load()
	items, err := p.vault.Items()
	ringing := a.reminders.ringing(p.id)
	out := make([]ItemView, 0, len(items))
	for _, i := range items {
		w := view(i)
		w.Ringing = slices.Contains(ringing, i.ID)
		out = append(out, w)
	}
	return out, err
}

// ItemInput is a form. A nil secret stays as it was, and an empty one is
// removed.
type ItemInput struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Project    string   `json:"project"`
	Env        string   `json:"env"`
	Tags       []string `json:"tags"`
	URL        string   `json:"url"`
	Host       string   `json:"host"`
	Port       int      `json:"port"`
	Username   string   `json:"username"`
	Password   *string  `json:"password"`
	Passphrase *string  `json:"passphrase"`
	KeyToken   string   `json:"keyToken"` // from PickKey
	KeyText    string   `json:"keyText"`  // pasted
	RemoveKey  bool     `json:"removeKey"`

	Expires  *time.Time `json:"expires"` // only for a variable
	WarnDays int        `json:"warnDays"`
}

func (a *API) Save(in ItemInput) (ItemView, error) {
	it := vault.Item{ID: in.ID, Kind: in.Kind, Name: strings.TrimSpace(in.Name),
		Project: strings.TrimSpace(in.Project), Env: in.Env, Tags: in.Tags, Username: strings.TrimSpace(in.Username)}
	if it.Name == "" {
		return ItemView{}, errors.New("give it a name")
	}
	secrets := map[string][]byte{}
	set := func(field string, v *string) {
		if v == nil {
			return
		}
		secrets[field] = nil
		if *v != "" {
			secrets[field] = []byte(*v)
		}
	}
	set(vault.Password, in.Password)

	switch in.Kind {
	case "login":
		u, err := cleanURL(in.URL)
		if err != nil {
			return ItemView{}, err
		}
		it.URL = u
	case "server":
		if err := setHost(&it, in.Host, in.Port); err != nil {
			return ItemView{}, err
		}
		if err := a.setKey(&it, in, secrets); err != nil {
			return ItemView{}, err
		}
	case "variable": // its value is the password
		it.Username = ""
		if err := a.needValue(in); err != nil {
			return ItemView{}, err
		}
		if in.Expires != nil {
			it.Expiry = &vault.Expiry{At: *in.Expires, Days: in.WarnDays}
		}
	default:
		return ItemView{}, errors.New("unknown kind of item")
	}
	p := a.current.Load()
	v := p.vault
	if err := a.confirmChange(v, it); err != nil {
		return ItemView{}, err
	}
	old, _ := v.Item(in.ID) // empty for a new one
	saved, err := v.Save(it, secrets)
	for _, s := range secrets {
		clear(s)
	}
	if err != nil {
		return ItemView{}, err
	}
	a.dropPicked(in.KeyToken)
	if !saved.Expiry.Same(old.Expiry) {
		a.loadReminders(p, saved.ID, false)
	}
	return view(saved), nil
}

func (a *API) setKey(it *vault.Item, in ItemInput, secrets map[string][]byte) error {
	var old vault.Item
	if in.ID != "" {
		var err error
		if old, err = a.vault().Item(in.ID); err != nil {
			return err
		}
	}
	if in.Passphrase != nil {
		secrets[vault.Passphrase] = nil
		if *in.Passphrase != "" {
			secrets[vault.Passphrase] = []byte(*in.Passphrase)
		}
	}
	if in.RemoveKey {
		secrets[vault.PrivateKey], secrets[vault.Passphrase] = nil, nil
		return nil
	}
	var key []byte
	switch {
	case in.KeyToken != "":
		a.mu.Lock()
		p, ok := a.picked[in.KeyToken]
		a.mu.Unlock()
		if !ok {
			return errors.New("choose the key file again")
		}
		key = append([]byte(nil), p.data...)
	case strings.TrimSpace(in.KeyText) != "":
		key = []byte(strings.TrimSpace(in.KeyText) + "\n")
	}
	newKey := key != nil
	if !newKey {
		if !old.Has(vault.PrivateKey) {
			delete(secrets, vault.Passphrase)
			return nil
		}
		it.KeyType, it.KeyFingerprint = old.KeyType, old.KeyFingerprint
		if in.Passphrase == nil {
			return nil
		}
		var err error
		if key, err = a.vault().Secret(in.ID, vault.PrivateKey); err != nil {
			return err
		}
		defer clear(key)
	}
	pass := secrets[vault.Passphrase]
	info, err := sshx.Inspect(key, pass)
	if err != nil {
		return err
	}
	if info.Encrypted && len(pass) == 0 {
		return sshx.ErrNeedPassphrase
	}
	it.KeyType, it.KeyFingerprint = info.Type, info.Fingerprint
	if newKey {
		secrets[vault.PrivateKey] = key
		if in.Passphrase == nil {
			secrets[vault.Passphrase] = nil // it belonged to the key being replaced
		}
	}
	return nil
}

// setHost also takes what people paste, such as "ssh ubuntu@10.0.0.4" or
// "10.0.0.4:2222".
func setHost(it *vault.Item, host string, port int) error {
	host = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(host), "ssh://"), "ssh ")
	if u, h, ok := strings.Cut(host, "@"); ok {
		host = h
		if it.Username == "" {
			it.Username = strings.TrimSpace(u)
		}
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			host, port = h, n
		}
	}
	host = strings.Trim(host, "[] ")
	if port == 0 {
		port = 22
	}
	switch {
	case host == "":
		return errors.New("add the server's address")
	case strings.ContainsAny(host, " /\\\t\n"):
		return errors.New("the address should be a name or IP, such as 10.0.0.4")
	case port < 1 || port > 65535:
		return errors.New("the port must be between 1 and 65535")
	case it.Username == "":
		return errors.New("add the username you sign in with")
	}
	it.Host, it.Port = host, port
	return nil
}

func (a *API) needValue(in ItemInput) error {
	if in.Password == nil && in.ID != "" {
		old, err := a.vault().Item(in.ID)
		if err != nil || old.Has(vault.Password) {
			return err
		}
	}
	if in.Password == nil || *in.Password == "" {
		return errors.New("add the value")
	}
	return nil
}

func cleanURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("add the web address")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	// Only web pages: other schemes can start programs.
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("the address should start with https:// or http://")
	}
	return u.String(), nil
}

func (a *API) Delete(id string) error {
	p := a.current.Load()
	err := p.vault.Delete(id)
	if err == nil {
		a.loadReminders(p, id, false)
	}
	return err
}

func (a *API) OpenURL(id string) error {
	it, err := a.vault().Item(id)
	if err != nil {
		return err
	}
	u, err := cleanURL(it.URL)
	if err != nil {
		return err
	}
	if err := a.app.Browser.OpenURL(u); err != nil {
		return errors.New("could not open your browser")
	}
	return a.vault().MarkUsed(id)
}

func (a *API) Reveal(id string) (string, error) {
	v := a.vault()
	if err := a.confirm(v, toShow+id); err != nil {
		return "", err
	}
	b, err := v.Secret(id, vault.Password)
	defer clear(b)
	return string(b), err
}

// CopyPassword puts the password on the clipboard without showing it to the
// page, and clears it again after a while.
func (a *API) CopyPassword(id string) error {
	v := a.vault()
	if err := a.confirm(v, toCopy+id); err != nil {
		return err
	}
	b, err := v.Secret(id, vault.Password)
	if err != nil {
		return err
	}
	defer clear(b)
	if len(b) == 0 {
		return errors.New("no password is saved here")
	}
	return a.copyForNow(v, string(b))
}

// copyForNow puts a secret on the clipboard. tick clears it again.
func (a *API) copyForNow(v *vault.Vault, secret string) error {
	if !a.app.Clipboard.SetText(secret) {
		return errors.New("could not use the clipboard")
	}
	wait := time.Duration(v.Prefs().ClipboardSeconds) * time.Second
	a.mu.Lock()
	a.clipboard, a.clearAt = secret, now().Add(wait)
	a.mu.Unlock()
	return nil
}

func (a *API) CopyUsername(id string) error {
	it, err := a.vault().Item(id)
	if err != nil {
		return err
	}
	if !a.app.Clipboard.SetText(it.Username) {
		return errors.New("could not use the clipboard")
	}
	return nil
}

// clearClipboard empties the clipboard if our password is still on it.
func (a *API) clearClipboard(force bool) {
	a.mu.Lock()
	secret := a.clipboard
	if secret == "" || (!force && now().Before(a.clearAt)) {
		a.mu.Unlock()
		return
	}
	a.clipboard = ""
	a.mu.Unlock()
	if cur, ok := a.app.Clipboard.Text(); ok && cur == secret {
		a.app.Clipboard.SetText("")
	}
}

// PickedKey describes a key file that the user chose. The key itself stays on
// this side.
type PickedKey struct {
	Token string `json:"token"`
	Path  string `json:"path"`
	sshx.KeyInfo
}

func (a *API) PickKey() (*PickedKey, error) {
	if !a.vault().Unlocked() {
		return nil, vault.ErrLocked
	}
	d := a.app.Dialog.OpenFile().SetTitle("Choose a private key").ShowHiddenFiles(true).CanChooseFiles(true)
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, ".ssh")
		if _, err := os.Stat(dir); err != nil {
			dir = home
		}
		d = d.SetDirectory(dir)
	}
	path, err := d.PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, nil // the user cancelled
	}
	return a.readKey(path)
}

func (a *API) readKey(path string) (*PickedKey, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("could not read the file: %w", err)
	}
	if !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return nil, errors.New("that file is too large to be a private key")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read the file: %w", err)
	}
	info, err := sshx.Inspect(data, nil)
	if err != nil {
		clear(data)
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	token := fmt.Sprintf("key-%d", time.Now().UnixNano())
	a.picked[token] = pickedKey{data}
	return &PickedKey{token, path, info}, nil
}

func (a *API) dropPicked(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if k, ok := a.picked[token]; ok {
		clear(k.data)
		delete(a.picked, token)
	}
}

// ConnectResult is either an open session, or a question about the server.
type ConnectResult struct {
	Session          string `json:"session"`
	Question         string `json:"question"` // "", "unknown" or "changed"
	Address          string `json:"address"`
	KeyType          string `json:"keyType"`
	Fingerprint      string `json:"fingerprint"`
	SavedFingerprint string `json:"savedFingerprint"`
}

// Connect opens a terminal. accept is the fingerprint that the user has just
// confirmed, or empty.
func (a *API) Connect(ctx context.Context, id, accept string, cols, rows int) (ConnectResult, error) {
	p := a.current.Load()
	v := p.vault
	it, err := v.Item(id)
	if err != nil {
		return ConnectResult{}, err
	}
	if it.Kind != "server" {
		return ConnectResult{}, errors.New("this is not a server")
	}
	if asks(v, it.Env) {
		if err := a.confirm(v, toConnect+id); err != nil {
			return ConnectResult{}, err
		}
	}
	t := sshx.Target{Host: it.Host, Port: it.Port, User: it.Username, Accept: accept, Cols: cols, Rows: rows}
	for field, dst := range map[string]*[]byte{vault.PrivateKey: &t.Key, vault.Passphrase: &t.Passphrase, vault.Password: &t.Secret} {
		if *dst, err = v.Secret(id, field); err != nil {
			return ConnectResult{}, err
		}
		defer clear(*dst)
	}
	addr := t.Addr()
	known, isKnown, err := v.HostKey(addr)
	if err != nil {
		return ConnectResult{}, err
	}
	t.Known = known.Key

	session, key, err := a.ssh.Open(ctx, t)
	var hk *sshx.HostKeyError
	if errors.As(err, &hk) {
		q := "unknown"
		if hk.Changed {
			q = "changed"
		}
		if asks(v, it.Env) {
			_ = a.grant(p, toConnect+id) // the same connection goes on after the answer
		}
		return ConnectResult{Question: q, Address: addr, KeyType: hk.Type, Fingerprint: hk.Fingerprint, SavedFingerprint: known.Fingerprint}, nil
	}
	if err != nil {
		return ConnectResult{}, err
	}
	if a.vault() != v {
		a.ssh.Close(session) // the user went to another profile
		return ConnectResult{}, vault.ErrLocked
	}
	if !isKnown {
		err = v.SetHostKey(addr, vault.HostKey{Type: key.Type(), Key: key.Marshal(), Fingerprint: accept})
		if err != nil {
			a.ssh.Close(session)
			return ConnectResult{}, fmt.Errorf("could not save the server's identity: %w", err)
		}
	}
	_ = v.MarkUsed(id) // only for sorting
	return ConnectResult{Session: session, Address: addr}, nil
}

// ForgetHost removes a saved server identity, so the next connection asks.
func (a *API) ForgetHost(id string) error {
	it, err := a.vault().Item(id)
	if err != nil {
		return err
	}
	return a.vault().ForgetHostKey(net.JoinHostPort(it.Host, strconv.Itoa(it.Port)))
}

// Poll returns terminal output as it arrives.
func (a *API) Poll(ctx context.Context) []sshx.Chunk { return a.ssh.Poll(ctx) }

func (a *API) Send(session string, data []byte) error {
	if !a.vault().Unlocked() {
		return vault.ErrLocked
	}
	a.Touch()
	return a.ssh.Send(session, data)
}

func (a *API) Resize(session string, cols, rows int) error { return a.ssh.Resize(session, cols, rows) }

func (a *API) CloseSession(session string) { a.ssh.Close(session) }

// ExportBackup saves an encrypted copy where the user chooses, and returns the
// path, or nothing when the user cancels.
func (a *API) ExportBackup() (string, error) {
	v := a.vault()
	if !v.Unlocked() {
		return "", vault.ErrLocked
	}
	path, err := a.app.Dialog.SaveFile().CanCreateDirectories(true).
		SetFilename("opslocker-" + time.Now().Format("2006-01-02") + ".oplk").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", nil
	}
	return path, v.Export(path)
}

// RestoreBackup works only while locked. With a name it makes a new profile from
// the backup. Without one it replaces the vault of the chosen profile, and keeps
// the replaced file beside it.
func (a *API) RestoreBackup(name string) (bool, error) {
	p := a.current.Load()
	if p.vault.Unlocked() {
		return false, errLockFirst
	}
	path, err := a.app.Dialog.OpenFile().SetTitle("Choose an OpsLocker backup").CanChooseFiles(true).PromptForSingleSelection()
	if err != nil || path == "" {
		return false, nil
	}
	return true, a.restore(p, name, path)
}

func (a *API) restore(p *opened, name, path string) error {
	if name != "" || p.id == "" {
		id, v, err := a.profiles.Add(name, func(v *vault.Vault) error { return v.Restore(path) })
		if v != nil {
			a.choose(id)
		}
		return err
	}
	if err := p.vault.Restore(path); err != nil {
		return err
	}
	a.dropReminders(p.id)
	a.touch.Cancel() // it was waiting to open the vault that is now replaced
	return nil
}
