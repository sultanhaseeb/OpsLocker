package vault

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	FileName          = "vault.oplk"
	backupDir         = "backups"
	backupsKept       = 7
	MinPasswordLength = 12
)

var (
	ErrLocked   = errors.New("the vault is locked")
	ErrNotFound = errors.New("that item no longer exists")
	ErrExists   = errors.New("a vault already exists on this computer")

	errMasterPassword = errors.New("the master password is wrong")
)

// Item is what is stored. Secret fields are sealed and never leave this
// package except through Secret.
type Item struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"` // "server", "login" or "variable"
	Name     string   `json:"name"`
	Project  string   `json:"project"`
	Env      string   `json:"env"` // the ID of an Env, or empty
	Tags     []string `json:"tags,omitempty"`
	URL      string   `json:"url,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Username string   `json:"username,omitempty"`

	KeyType        string `json:"keyType,omitempty"`
	KeyFingerprint string `json:"keyFingerprint,omitempty"`

	Expiry *Expiry `json:"expiry,omitempty"` // only a variable has one

	Secrets map[string]sealed `json:"secrets,omitempty"`

	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
}

// Names of the secret fields.
const (
	Password   = "password"
	PrivateKey = "privateKey"
	Passphrase = "passphrase"
)

func (i Item) Has(field string) bool { _, ok := i.Secrets[field]; return ok }

// HostKey is a server identity that the user has accepted.
type HostKey struct {
	Type        string    `json:"type"`
	Key         []byte    `json:"key"`
	Fingerprint string    `json:"fingerprint"`
	AcceptedAt  time.Time `json:"acceptedAt"`
}

// Prefs are stored inside the vault, so nobody can weaken them from outside.
type Prefs struct {
	AutoLockMinutes  int `json:"autoLockMinutes"`
	ClipboardSeconds int `json:"clipboardSeconds"`

	// Confirm says whether the app asks who is there before it uses a secret. It is
	// empty until the user chooses, or turns on Touch ID.
	Confirm string `json:"confirm"`
}

const (
	ConfirmOn  = "on"
	ConfirmOff = "off"
)

var DefaultPrefs = Prefs{AutoLockMinutes: 5, ClipboardSeconds: 20}

func (p Prefs) check() error {
	if p.AutoLockMinutes < 1 || p.AutoLockMinutes > 120 {
		return errors.New("auto-lock must be between 1 and 120 minutes")
	}
	if p.ClipboardSeconds < 5 || p.ClipboardSeconds > 300 {
		return errors.New("clipboard clearing must be between 5 and 300 seconds")
	}
	if p.Confirm != "" && p.Confirm != ConfirmOn && p.Confirm != ConfirmOff {
		return errors.New("choose whether to confirm before a secret is used")
	}
	return nil
}

type body struct {
	Items []Item             `json:"items"`
	Hosts map[string]HostKey `json:"hosts"`
	Prefs Prefs              `json:"prefs"`
	Envs  []Env              `json:"envs"` // nil only in vaults from before it existed
	Tasks []Task             `json:"tasks,omitempty"`

	Recovery []byte `json:"recovery,omitempty"` // the public half of the recovery key
	Cloud    *Cloud `json:"cloud,omitempty"`
}

// Vault is safe for use from several goroutines.
type Vault struct {
	mu        sync.Mutex
	dir       string
	kdf       kdfParams
	wrapped   sealed
	dataKey   []byte
	secretKey []byte
	body      *body // nil while locked
}

func New(dir string) *Vault { return &Vault{dir: dir} }

func (v *Vault) Path() string { return filepath.Join(v.dir, FileName) }

func (v *Vault) Exists() bool {
	_, err := os.Stat(v.Path())
	return err == nil
}

func (v *Vault) Unlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.body != nil
}

func checkNewPassword(p string) error {
	if utf8.RuneCountInString(p) < MinPasswordLength {
		return fmt.Errorf("use at least %d characters; a short sentence works well", MinPasswordLength)
	}
	return nil
}

// Create makes an empty vault and leaves it unlocked.
func (v *Vault) Create(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Exists() {
		return ErrExists
	}
	if err := checkNewPassword(password); err != nil {
		return err
	}
	if err := v.setKeys(password); err != nil {
		return err
	}
	b := &body{Hosts: map[string]HostKey{}, Prefs: DefaultPrefs, Envs: slices.Clone(firstEnvs)}
	if err := v.write(b); err != nil {
		v.lock()
		return err
	}
	v.body = b
	return nil
}

// setKeys makes a new salt and data key, wrapped by the password.
func (v *Vault) setKeys(password string) error {
	kdf, dataKey := newKDF(), randomBytes(keySize)
	kek := kdf.derive(password)
	defer wipe(kek)
	w, err := seal(kek, dataKey, kdf.aad())
	if err != nil {
		return err
	}
	sk, err := secretKey(dataKey)
	if err != nil {
		return err
	}
	v.kdf, v.wrapped, v.dataKey, v.secretKey = kdf, w, dataKey, sk
	return nil
}

func openFile(f *file, password string) (dataKey []byte, b *body, err error) {
	kek := f.KDF.derive(password)
	defer wipe(kek)
	dataKey, err = f.Key.open(kek, f.KDF.aad())
	if err != nil {
		return nil, nil, ErrWrongPassword
	}
	b, err = openBody(f, dataKey)
	if err != nil {
		wipe(dataKey)
		return nil, nil, err
	}
	return dataKey, b, nil
}

func openBody(f *file, dataKey []byte) (*body, error) {
	plain, err := f.Body.open(dataKey, bodyAAD(f.KDF))
	if err != nil {
		return nil, ErrWrongPassword
	}
	defer wipe(plain)
	b := &body{}
	if err := json.Unmarshal(plain, b); err != nil {
		return nil, fmt.Errorf("could not read the vault: %w", err)
	}
	if b.Hosts == nil {
		b.Hosts = map[string]HostKey{}
	}
	if b.Prefs.check() != nil {
		b.Prefs = DefaultPrefs
	}
	if b.Envs == nil {
		b.Envs = slices.Clone(oldEnvs)
	}
	return b, nil
}

func (v *Vault) read() (*file, error) {
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		return nil, fmt.Errorf("could not open the vault file: %w", err)
	}
	return parseFile(raw)
}

func (v *Vault) Unlock(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	f, err := v.read()
	if err != nil {
		return err
	}
	dk, b, err := openFile(f, password)
	if err != nil {
		return err
	}
	return v.unlockWith(f, dk, b)
}

func (v *Vault) unlockWith(f *file, dk []byte, b *body) error {
	sk, err := secretKey(dk)
	if err != nil {
		return err
	}
	v.lock()
	v.kdf, v.wrapped, v.dataKey, v.secretKey, v.body = f.KDF, f.Key, dk, sk, b
	return nil
}

func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lock()
}

func (v *Vault) lock() {
	wipe(v.dataKey)
	wipe(v.secretKey)
	v.dataKey, v.secretKey, v.body = nil, nil, nil
}

// CheckPassword says whether this is the master password of the open vault.
func (v *Vault) CheckPassword(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.checkPassword(password)
}

func (v *Vault) checkPassword(password string) error {
	if v.body == nil {
		return ErrLocked
	}
	kek := v.kdf.derive(password)
	defer wipe(kek)
	check, err := v.wrapped.open(kek, v.kdf.aad())
	if err != nil {
		return errMasterPassword
	}
	wipe(check)
	return nil
}

// Destroy locks the vault and deletes it with its backups in the same folder. It
// touches only files that this package makes.
func (v *Vault) Destroy() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lock()
	if err := v.DisableQuick(); err != nil {
		return err
	}
	var files []string
	for dir, pattern := range map[string]string{v.dir: "vault-replaced-*.oplk", filepath.Join(v.dir, backupDir): "vault-????-??-??.oplk"} {
		found, _ := os.ReadDir(dir)
		for _, f := range found {
			if ok, _ := filepath.Match(pattern, f.Name()); ok {
				files = append(files, filepath.Join(dir, f.Name()))
			}
		}
	}
	// The vault goes last: if a backup cannot be deleted, the profile is still listed.
	for _, f := range append(files, v.Path()) {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("could not delete everything: %w", err)
		}
	}
	_ = os.Remove(filepath.Join(v.dir, backupDir)) // only when it is empty
	return nil
}

// ChangePassword also replaces the data key and encrypts everything again, so
// the old password and an old copy of the file open nothing saved later.
func (v *Vault) ChangePassword(old, next string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return ErrLocked
	}
	if err := checkNewPassword(next); err != nil {
		return err
	}
	if err := v.checkPassword(old); errors.Is(err, errMasterPassword) {
		return errors.New("the current master password is wrong")
	} else if err != nil {
		return err
	}
	return v.rekey(next, v.body.clone())
}

// rekey saves nb, a copy of the open vault, with a new data key that the password
// unwraps. When it fails, nothing has changed.
func (v *Vault) rekey(password string, nb *body) error {
	// Keep the old keys in case the write fails.
	kdf, wrapped, dataKey, oldSecretKey := v.kdf, v.wrapped, v.dataKey, v.secretKey
	undo := func() { v.kdf, v.wrapped, v.dataKey, v.secretKey = kdf, wrapped, dataKey, oldSecretKey }
	if err := v.setKeys(password); err != nil {
		return err
	}
	for i := range nb.Items {
		it := &nb.Items[i]
		for field, s := range it.Secrets {
			plain, err := s.open(oldSecretKey, secretAAD(it.ID, field))
			if err == nil {
				it.Secrets[field], err = seal(v.secretKey, plain, secretAAD(it.ID, field))
				wipe(plain)
			}
			if err != nil {
				undo()
				return fmt.Errorf("could not re-encrypt %q; nothing was changed", it.Name)
			}
		}
	}
	if err := v.write(nb); err != nil {
		undo()
		return err
	}
	wipe(dataKey)
	wipe(oldSecretKey)
	v.body = nb
	return nil
}

func (b *body) clone() *body {
	c := &body{Prefs: b.Prefs, Envs: slices.Clone(b.Envs), Tasks: slices.Clone(b.Tasks), Recovery: b.Recovery, Cloud: b.Cloud, Hosts: make(map[string]HostKey, len(b.Hosts)), Items: make([]Item, len(b.Items))}
	for k, h := range b.Hosts {
		c.Hosts[k] = h
	}
	for i, it := range b.Items {
		s := make(map[string]sealed, len(it.Secrets))
		for k, x := range it.Secrets {
			s[k] = x
		}
		it.Secrets = s
		c.Items[i] = it
	}
	return c
}

// change applies fn to a copy and keeps it only once it is on disk.
func (v *Vault) change(fn func(b *body) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return ErrLocked
	}
	nb := v.body.clone()
	if err := fn(nb); err != nil {
		return err
	}
	if err := v.write(nb); err != nil {
		return err
	}
	v.body = nb
	return nil
}

func (v *Vault) Items() ([]Item, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return nil, ErrLocked
	}
	return v.body.clone().Items, nil
}

func (v *Vault) Item(id string) (Item, error) {
	items, err := v.Items()
	if err != nil {
		return Item{}, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return Item{}, ErrNotFound
}

// Save adds the item, or replaces it when it has an ID. A secret that maps to
// nil is removed, and one that is not in the map stays as it was.
func (v *Vault) Save(in Item, secrets map[string][]byte) (Item, error) {
	var out Item
	if in.Expiry != nil {
		if err := in.Expiry.check(); err != nil {
			return Item{}, err
		}
	}
	err := v.change(func(b *body) error {
		if in.Env != "" && b.env(in.Env) < 0 {
			return errNoEnv
		}
		var err error
		if in.Tags, err = b.cleanTags(in.Tags, in.ID); err != nil {
			return err
		}
		now := time.Now().UTC()
		if in.Expiry != nil {
			in.Expiry = &Expiry{At: in.Expiry.At.UTC(), Days: in.Expiry.Days, Seen: now}
		}
		idx := -1
		if in.ID == "" {
			in.ID = hex.EncodeToString(randomBytes(16))
			in.CreatedAt = now
			in.Secrets = map[string]sealed{}
		} else {
			for i := range b.Items {
				if b.Items[i].ID == in.ID {
					idx = i
				}
			}
			if idx < 0 {
				return ErrNotFound
			}
			in.CreatedAt, in.LastUsedAt, in.Secrets = b.Items[idx].CreatedAt, b.Items[idx].LastUsedAt, b.Items[idx].Secrets
			if in.Expiry.Same(b.Items[idx].Expiry) {
				in.Expiry = b.Items[idx].Expiry // its reminders go on
			}
		}
		in.UpdatedAt = now
		for field, plain := range secrets {
			if plain == nil {
				delete(in.Secrets, field)
				continue
			}
			s, err := seal(v.secretKey, plain, secretAAD(in.ID, field))
			if err != nil {
				return err
			}
			in.Secrets[field] = s
		}
		if idx < 0 {
			b.Items = append(b.Items, in)
		} else {
			b.Items[idx] = in
		}
		out = in
		return nil
	})
	return out, err
}

func (v *Vault) Delete(id string) error {
	return v.change(func(b *body) error {
		for i := range b.Items {
			if b.Items[i].ID == id {
				b.Items = append(b.Items[:i], b.Items[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
}

// MarkUsed records when an item was last opened.
func (v *Vault) MarkUsed(id string) error {
	return v.change(func(b *body) error {
		for i := range b.Items {
			if b.Items[i].ID == id {
				b.Items[i].LastUsedAt = time.Now().UTC()
				return nil
			}
		}
		return ErrNotFound
	})
}

// Secret opens one secret. It returns nil when the item does not have it.
func (v *Vault) Secret(id, field string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return nil, ErrLocked
	}
	for _, it := range v.body.Items {
		if it.ID != id {
			continue
		}
		s, ok := it.Secrets[field]
		if !ok {
			return nil, nil
		}
		return s.open(v.secretKey, secretAAD(id, field))
	}
	return nil, ErrNotFound
}

func (v *Vault) Prefs() Prefs {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return DefaultPrefs
	}
	return v.body.Prefs
}

func (v *Vault) SetPrefs(p Prefs) error {
	if err := p.check(); err != nil {
		return err
	}
	return v.change(func(b *body) error { b.setPrefs(p); return nil })
}

func (b *body) setPrefs(p Prefs) {
	if b.Prefs.Confirm == "" && p.Confirm == ConfirmOn {
		for i, e := range b.Envs { // saved before environments had this choice
			b.Envs[i].Ask = e.Ask || e.ID == "prod" || e.Color == "red"
		}
	}
	b.Prefs = p
}

// StartConfirm turns on the question before a secret is used, unless the user has
// chosen already.
func (v *Vault) StartConfirm() error {
	p := v.Prefs()
	if p.Confirm != "" {
		return nil
	}
	p.Confirm = ConfirmOn
	return v.SetPrefs(p)
}

func (v *Vault) HostKey(addr string) (HostKey, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return HostKey{}, false, ErrLocked
	}
	h, ok := v.body.Hosts[addr]
	return h, ok, nil
}

func (v *Vault) SetHostKey(addr string, h HostKey) error {
	h.AcceptedAt = time.Now().UTC()
	return v.change(func(b *body) error { b.Hosts[addr] = h; return nil })
}

func (v *Vault) ForgetHostKey(addr string) error {
	return v.change(func(b *body) error { delete(b.Hosts, addr); return nil })
}

// write encrypts b and swaps it in, so a crash leaves the old file or the new
// one and never half of each.
func (v *Vault) write(b *body) error {
	plain, err := json.Marshal(b)
	if err != nil {
		return err
	}
	defer wipe(plain)
	enc, err := seal(v.dataKey, plain, bodyAAD(v.kdf))
	if err != nil {
		return err
	}
	f := file{Format: formatName, Version: 1, KDF: v.kdf, Key: v.wrapped, Body: enc}
	if b.Recovery != nil {
		f.Version = 2 // an older OpsLocker would drop the recovery key, so it must not open this
		if f.Recovery, err = wrapRecovery(b.Recovery, v.dataKey, v.kdf); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	v.dailyBackup()
	return WriteAtomic(v.Path(), raw)
}

// WriteAtomic replaces a file in one step. Only this user can read it.
func WriteAtomic(path string, data []byte) error {
	t, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	if _, err = t.Write(data); err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(t.Name(), path)
}

// dailyBackup keeps one encrypted copy for each day of use. It is best effort:
// a failure here must not stop a save.
func (v *Vault) dailyBackup() {
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		return
	}
	dir := filepath.Join(v.dir, backupDir)
	dst := filepath.Join(dir, "vault-"+time.Now().Format("2006-01-02")+".oplk")
	if _, err := os.Stat(dst); err == nil {
		return
	}
	if os.MkdirAll(dir, 0o700) != nil || WriteAtomic(dst, raw) != nil {
		return
	}
	old, _ := filepath.Glob(filepath.Join(dir, "vault-????-??-??.oplk"))
	sort.Strings(old)
	for len(old) > backupsKept {
		os.Remove(old[0])
		old = old[1:]
	}
}

// Export writes a copy of the encrypted file to dst.
func (v *Vault) Export(dst string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if filepath.Clean(dst) == filepath.Clean(v.Path()) {
		return errors.New("choose another place; that is the vault itself")
	}
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		return err
	}
	return WriteAtomic(dst, raw)
}

// Restore replaces the vault with a backup and keeps the replaced file beside
// it. The backup opens with the master password it had when it was made.
func (v *Vault) Restore(src string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if st.Size() > 256<<20 {
		return ErrNotAVault
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if _, err := parseFile(raw); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lock()
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	if cur, err := os.ReadFile(v.Path()); err == nil {
		name := strings.TrimSuffix(FileName, ".oplk") + "-replaced-" + time.Now().Format("20060102-150405") + ".oplk"
		if err := WriteAtomic(filepath.Join(v.dir, name), cur); err != nil {
			return err
		}
	}
	// Quick unlock belongs to the vault that was replaced.
	if err := v.DisableQuick(); err != nil {
		return err
	}
	return WriteAtomic(v.Path(), raw)
}
