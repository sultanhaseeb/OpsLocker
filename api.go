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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/sultanhaseeb/OpsLocker/internal/sshx"
	"github.com/sultanhaseeb/OpsLocker/internal/touchid"
	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// API is what the window can call. Its exported methods are reachable from the
// page, so each one checks its input and the lock itself.
type API struct {
	vault *vault.Vault
	touch touchid.Helper
	ssh   *sshx.Manager
	app   *application.App

	mu        sync.Mutex
	touched   time.Time
	picked    map[string]pickedKey // keys chosen from disk, not saved yet
	clipboard string               // what we put there and still have to clear
	clearAt   time.Time
}

type pickedKey struct{ data []byte }

func NewAPI(dir string) *API {
	return &API{vault: vault.New(dir), touch: touchid.Find(), ssh: sshx.NewManager(), picked: map[string]pickedKey{}}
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
	a.vault.Lock()
	a.clearClipboard(true)
}

// now drops the monotonic clock, which stops while a laptop sleeps.
func now() time.Time { return time.Now().Round(0) }

func (a *API) tick() {
	a.clearClipboard(false)
	if !a.vault.Unlocked() {
		return
	}
	limit := time.Duration(a.vault.Prefs().AutoLockMinutes) * time.Minute
	a.mu.Lock()
	idle := now().Sub(a.touched)
	a.mu.Unlock()
	if idle >= limit {
		a.Lock()
	}
}

// State is what the window needs before anything is unlocked.
type State struct {
	Exists   bool        `json:"exists"`
	Unlocked bool        `json:"unlocked"`
	Platform string      `json:"platform"`
	Version  string      `json:"version"`
	Path     string      `json:"path"`
	Prefs    vault.Prefs `json:"prefs"`
}

func (a *API) State() State {
	return State{a.vault.Exists(), a.vault.Unlocked(), runtime.GOOS, version, a.vault.Path(), a.vault.Prefs()}
}

func (a *API) Create(password string) error {
	a.Touch()
	return a.vault.Create(password)
}

func (a *API) Unlock(password string) error {
	a.Touch()
	return a.vault.Unlock(password)
}

// Lock forgets the keys. Open terminals keep running but take no input until
// the vault is unlocked again.
func (a *API) Lock() {
	a.vault.Lock()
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
	quick := a.vault.QuickEnabled()
	if err := a.vault.ChangePassword(current, next); err != nil {
		return err
	}
	if quick {
		// If this fails, Touch ID is off and the new password still works.
		_ = a.vault.RenewQuick(a.touch)
	}
	return nil
}

// TouchID says whether this computer can use a fingerprint, and whether the user
// turned that on.
type TouchID struct {
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
}

func (a *API) TouchID() TouchID { return TouchID{a.touch.Available(), a.vault.QuickEnabled()} }

// UnlockTouchID returns false when the user cancels.
func (a *API) UnlockTouchID() (bool, error) {
	err := a.vault.UnlockQuick(a.touch)
	if errors.Is(err, touchid.ErrCancelled) {
		return false, nil
	}
	if errors.Is(err, vault.ErrQuickStale) {
		_ = a.vault.DisableQuick() // so that the window offers to set it up again
	}
	a.Touch()
	return err == nil, err
}

// SetTouchID turns fingerprint unlock on or off. Turning it on asks for a
// fingerprint, and returns false when the user cancels.
func (a *API) SetTouchID(on bool) (bool, error) {
	if !a.vault.Unlocked() {
		return false, vault.ErrLocked
	}
	if !on {
		return true, a.vault.DisableQuick()
	}
	err := a.vault.EnableQuick(a.touch)
	if errors.Is(err, touchid.ErrCancelled) {
		return false, nil
	}
	a.Touch()
	return err == nil, err
}

func (a *API) SetPrefs(p vault.Prefs) error { return a.vault.SetPrefs(p) }

// ItemView is an item without its secrets.
type ItemView struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Name           string    `json:"name"`
	Project        string    `json:"project"`
	Env            string    `json:"env"`
	URL            string    `json:"url"`
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	Username       string    `json:"username"`
	HasPassword    bool      `json:"hasPassword"`
	HasKey         bool      `json:"hasKey"`
	KeyType        string    `json:"keyType"`
	KeyFingerprint string    `json:"keyFingerprint"`
	LastUsedAt     time.Time `json:"lastUsedAt,omitzero"`
}

func view(i vault.Item) ItemView {
	return ItemView{i.ID, i.Kind, i.Name, i.Project, i.Env, i.URL, i.Host, i.Port, i.Username,
		i.Has(vault.Password), i.Has(vault.PrivateKey), i.KeyType, i.KeyFingerprint, i.LastUsedAt}
}

func (a *API) List() ([]ItemView, error) {
	items, err := a.vault.Items()
	out := make([]ItemView, 0, len(items))
	for _, i := range items {
		out = append(out, view(i))
	}
	return out, err
}

// ItemInput is a form. A nil secret stays as it was, and an empty one is
// removed.
type ItemInput struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Name       string  `json:"name"`
	Project    string  `json:"project"`
	Env        string  `json:"env"`
	URL        string  `json:"url"`
	Host       string  `json:"host"`
	Port       int     `json:"port"`
	Username   string  `json:"username"`
	Password   *string `json:"password"`
	Passphrase *string `json:"passphrase"`
	KeyToken   string  `json:"keyToken"` // from PickKey
	KeyText    string  `json:"keyText"`  // pasted
	RemoveKey  bool    `json:"removeKey"`
}

func (a *API) Save(in ItemInput) (ItemView, error) {
	it := vault.Item{ID: in.ID, Kind: in.Kind, Name: strings.TrimSpace(in.Name),
		Project: strings.TrimSpace(in.Project), Env: in.Env, Username: strings.TrimSpace(in.Username)}
	if it.Name == "" {
		return ItemView{}, errors.New("give it a name")
	}
	switch in.Env {
	case "", "dev", "staging", "prod":
	default:
		return ItemView{}, errors.New("unknown environment")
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
	default:
		return ItemView{}, errors.New("unknown kind of item")
	}
	saved, err := a.vault.Save(it, secrets)
	for _, s := range secrets {
		clear(s)
	}
	if err != nil {
		return ItemView{}, err
	}
	a.dropPicked(in.KeyToken)
	return view(saved), nil
}

func (a *API) setKey(it *vault.Item, in ItemInput, secrets map[string][]byte) error {
	var old vault.Item
	if in.ID != "" {
		var err error
		if old, err = a.vault.Item(in.ID); err != nil {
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
		if key, err = a.vault.Secret(in.ID, vault.PrivateKey); err != nil {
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

func (a *API) Delete(id string) error { return a.vault.Delete(id) }

func (a *API) OpenURL(id string) error {
	it, err := a.vault.Item(id)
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
	return a.vault.MarkUsed(id)
}

func (a *API) Reveal(id string) (string, error) {
	b, err := a.vault.Secret(id, vault.Password)
	defer clear(b)
	return string(b), err
}

// CopyPassword puts the password on the clipboard without showing it to the
// page, and clears it again after a while.
func (a *API) CopyPassword(id string) error {
	b, err := a.vault.Secret(id, vault.Password)
	if err != nil {
		return err
	}
	defer clear(b)
	if len(b) == 0 {
		return errors.New("no password is saved here")
	}
	if !a.app.Clipboard.SetText(string(b)) {
		return errors.New("could not use the clipboard")
	}
	wait := time.Duration(a.vault.Prefs().ClipboardSeconds) * time.Second
	a.mu.Lock()
	a.clipboard, a.clearAt = string(b), now().Add(wait)
	a.mu.Unlock()
	return nil
}

func (a *API) CopyUsername(id string) error {
	it, err := a.vault.Item(id)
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
	if !a.vault.Unlocked() {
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
	it, err := a.vault.Item(id)
	if err != nil {
		return ConnectResult{}, err
	}
	if it.Kind != "server" {
		return ConnectResult{}, errors.New("this is not a server")
	}
	t := sshx.Target{Host: it.Host, Port: it.Port, User: it.Username, Accept: accept, Cols: cols, Rows: rows}
	for field, dst := range map[string]*[]byte{vault.PrivateKey: &t.Key, vault.Passphrase: &t.Passphrase, vault.Password: &t.Secret} {
		if *dst, err = a.vault.Secret(id, field); err != nil {
			return ConnectResult{}, err
		}
		defer clear(*dst)
	}
	addr := t.Addr()
	known, isKnown, err := a.vault.HostKey(addr)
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
		return ConnectResult{Question: q, Address: addr, KeyType: hk.Type, Fingerprint: hk.Fingerprint, SavedFingerprint: known.Fingerprint}, nil
	}
	if err != nil {
		return ConnectResult{}, err
	}
	if !isKnown {
		err = a.vault.SetHostKey(addr, vault.HostKey{Type: key.Type(), Key: key.Marshal(), Fingerprint: accept})
		if err != nil {
			a.ssh.Close(session)
			return ConnectResult{}, fmt.Errorf("could not save the server's identity: %w", err)
		}
	}
	_ = a.vault.MarkUsed(id) // only for sorting
	return ConnectResult{Session: session, Address: addr}, nil
}

// ForgetHost removes a saved server identity, so the next connection asks.
func (a *API) ForgetHost(id string) error {
	it, err := a.vault.Item(id)
	if err != nil {
		return err
	}
	return a.vault.ForgetHostKey(net.JoinHostPort(it.Host, strconv.Itoa(it.Port)))
}

// Poll returns terminal output as it arrives.
func (a *API) Poll(ctx context.Context) []sshx.Chunk { return a.ssh.Poll(ctx) }

func (a *API) Send(session string, data []byte) error {
	if !a.vault.Unlocked() {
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
	if !a.vault.Unlocked() {
		return "", vault.ErrLocked
	}
	path, err := a.app.Dialog.SaveFile().CanCreateDirectories(true).
		SetFilename("opslocker-" + time.Now().Format("2006-01-02") + ".oplk").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", nil
	}
	return path, a.vault.Export(path)
}

// RestoreBackup works only while locked. The replaced vault is kept beside the
// new one.
func (a *API) RestoreBackup() (bool, error) {
	if a.vault.Unlocked() {
		return false, errors.New("lock the vault first")
	}
	path, err := a.app.Dialog.OpenFile().SetTitle("Choose an OpsLocker backup").CanChooseFiles(true).PromptForSingleSelection()
	if err != nil || path == "" {
		return false, nil
	}
	return true, a.vault.Restore(path)
}
