package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const pw2 = "another long password"

func withRecovery(t *testing.T) (v *Vault, it Item, code string) {
	t.Helper()
	v = fresh(t)
	it = add(t, v, "bastion", "s3cret-value")
	code = NewRecoveryCode()
	if err := v.SetRecovery(pw, code); err != nil {
		t.Fatal(err)
	}
	return v, it, code
}

func opens(t *testing.T, v *Vault, it Item) {
	t.Helper()
	if got, err := v.Secret(it.ID, Password); err != nil || string(got) != "s3cret-value" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func parsed(t *testing.T, v *Vault) *file {
	t.Helper()
	raw, err := os.ReadFile(v.Path())
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRecover(t *testing.T) {
	v, it, code := withRecovery(t)
	if !regexp.MustCompile(`^([0-9A-HJKMNP-TV-Z]{4}-){7}[0-9A-HJKMNP-TV-Z]{4}$`).MatchString(code) || code == NewRecoveryCode() {
		t.Fatalf("code %q", code)
	}
	opens(t, v, it)
	v.Lock()

	w := New(v.dir)
	if !w.HasRecovery() {
		t.Fatal("a locked vault does not say that it has a recovery key")
	}
	for c, want := range map[string]error{NewRecoveryCode(): ErrWrongRecovery, "": ErrRecoveryTypo, code[:38]: ErrRecoveryTypo, code + "A": ErrRecoveryTypo, "U" + code[1:]: ErrRecoveryTypo, pw: ErrRecoveryTypo} {
		if err := w.Recover(c, pw2); !errors.Is(err, want) || w.Unlocked() {
			t.Errorf("%q: %v", c, err)
		}
	}
	if err := w.Recover(code, "short"); err == nil || w.Unlocked() {
		t.Fatal("took a short password")
	}
	if err := New(v.dir).Unlock(pw); err != nil {
		t.Fatalf("failed attempts changed something: %v", err)
	}
	// As people type it.
	typed := " " + strings.NewReplacer("-", " ", "0", "o", "1", "l").Replace(strings.ToLower(code)) + "\n"
	if err := w.Recover(typed, pw2); err != nil {
		t.Fatal(err)
	}
	opens(t, w, it)
	w.Lock()
	if err := w.Unlock(pw); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("the forgotten password still works: %v", err)
	}
	if err := w.Unlock(pw2); err != nil {
		t.Fatal(err)
	}
	opens(t, w, it)
	w.Lock()
	if err := w.Recover(code, pw); err != nil {
		t.Fatalf("the key works only once: %v", err)
	}
}

func TestRecoveryLastsThroughSavesAndPasswords(t *testing.T) {
	v, it, code := withRecovery(t)
	old, _ := os.ReadFile(v.Path())
	if err := v.ChangePassword(pw, pw2); err != nil {
		t.Fatal(err)
	}
	add(t, v, "later", "x")
	v.Lock()

	// The password and file from before must not open what was saved later.
	f, _ := parseFile(old)
	dk, b, err := openFile(f, pw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openBody(parsed(t, v), dk); err == nil {
		t.Fatal("the old data key opens the new file")
	}
	if len(b.Recovery) != 32 || strings.Contains(string(old), code) {
		t.Fatal("the vault should keep only the public half")
	}
	if err := v.Recover(code, "a third long password"); err != nil {
		t.Fatal(err)
	}
	opens(t, v, it)
}

func TestNewRecoveryKeyReplacesTheOldOne(t *testing.T) {
	v, it, first := withRecovery(t)
	was := bytes.Clone(v.dataKey)
	second := NewRecoveryCode()
	if err := v.SetRecovery("wrong password here", second); !errors.Is(err, errMasterPassword) {
		t.Fatalf("made a key without the password: %v", err)
	}
	if err := v.SetRecovery(pw, second); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(was, v.dataKey) {
		t.Fatal("kept the data key that the first recovery key opens")
	}
	v.Lock()
	if err := v.SetRecovery(pw, first); !errors.Is(err, ErrLocked) {
		t.Fatalf("made a key while locked: %v", err)
	}
	if err := v.Recover(first, pw2); !errors.Is(err, ErrWrongRecovery) {
		t.Fatalf("the replaced key: %v", err)
	}
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	opens(t, v, it)
	v.Lock()
	if err := v.Recover(second, pw2); err != nil {
		t.Fatal(err)
	}
	opens(t, v, it)
}

// OpsLocker 1.1.0 reads version 1 and would drop the recovery key, so only a vault
// without one may keep that number.
func TestRecoveryRaisesTheVersion(t *testing.T) {
	v := fresh(t)
	if f := parsed(t, v); f.Version != 1 || f.Recovery != nil || v.HasRecovery() {
		t.Fatalf("version %d without a recovery key", f.Version)
	}
	v.Lock()
	if err := v.Recover(NewRecoveryCode(), pw2); !errors.Is(err, ErrNoRecovery) {
		t.Fatal(err)
	}
	v, _, _ = withRecovery(t)
	add(t, v, "b", "c")
	if f := parsed(t, v); f.Version != 2 || f.Recovery == nil {
		t.Fatalf("version %d with a recovery key", f.Version)
	}
}

func TestRecoveryNoticesChanges(t *testing.T) {
	v, _, code := withRecovery(t)
	v.Lock()
	raw, _ := os.ReadFile(v.Path())
	for name, edit := range map[string]func(f *file){
		"peer":     func(f *file) { f.Recovery.Peer[3] ^= 1 },
		"bad peer": func(f *file) { f.Recovery.Peer = []byte{1} },
		"no peer":  func(f *file) { f.Recovery = &recovery{} },
		"key":      func(f *file) { f.Recovery.Key.Data[3] ^= 1 },
		"salt":     func(f *file) { f.KDF.Salt[0] ^= 1 },
		"body":     func(f *file) { f.Body.Data[3] ^= 1 },
	} {
		f, _ := parseFile(raw)
		edit(f)
		changed, _ := json.Marshal(f)
		os.WriteFile(v.Path(), changed, 0o600)
		if err := v.Recover(code, pw2); !errors.Is(err, ErrWrongRecovery) || v.Unlocked() {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Someone who only removes it from the file does not get rid of it.
	f, _ := parseFile(raw)
	f.Recovery, f.Version = nil, 1
	changed, _ := json.Marshal(f)
	os.WriteFile(v.Path(), changed, 0o600)
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	add(t, v, "b", "c")
	v.Lock()
	if err := v.Recover(code, pw2); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverABackup(t *testing.T) {
	v, it, code := withRecovery(t)
	dst := filepath.Join(t.TempDir(), "copy.oplk")
	if err := v.Export(dst); err != nil {
		t.Fatal(err)
	}
	w := New(t.TempDir()) // a new laptop
	if err := w.Restore(dst); err != nil {
		t.Fatal(err)
	}
	if err := w.Recover(code, pw2); err != nil {
		t.Fatal(err)
	}
	opens(t, w, it)
}

func TestFailedRecoveryChangesNothing(t *testing.T) {
	if os.Getuid() <= 0 {
		t.Skip("needs folder permissions")
	}
	v, _, code := withRecovery(t)
	v.Lock()
	v.dailyBackup() // it is there already, so only the vault itself is written
	os.Chmod(v.dir, 0o500)
	defer os.Chmod(v.dir, 0o700)
	if err := v.Recover(code, pw2); err == nil || v.Unlocked() {
		t.Fatalf("got %v", err)
	}
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
}
