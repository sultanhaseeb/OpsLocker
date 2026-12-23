package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const pw = "correct horse battery"

func fastKDF(t *testing.T) {
	old := defaultKDF
	defaultKDF.Memory, defaultKDF.Time = 19*1024, 1
	t.Cleanup(func() { defaultKDF = old })
}

func fresh(t *testing.T) *Vault {
	t.Helper()
	fastKDF(t)
	v := New(t.TempDir())
	if err := v.Create(pw); err != nil {
		t.Fatal(err)
	}
	return v
}

func add(t *testing.T, v *Vault, name, secret string) Item {
	t.Helper()
	it, err := v.Save(Item{Kind: "server", Name: name, Host: "10.1.2.3"}, map[string][]byte{Password: []byte(secret)})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestRoundTrip(t *testing.T) {
	v := fresh(t)
	it := add(t, v, "bastion", "s3cret-value")
	v.Lock()
	if _, err := v.Items(); !errors.Is(err, ErrLocked) {
		t.Fatalf("items readable while locked: %v", err)
	}
	if _, err := v.Secret(it.ID, Password); !errors.Is(err, ErrLocked) {
		t.Fatalf("secret readable while locked: %v", err)
	}
	w := New(v.dir)
	if err := w.Unlock("wrong password here"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := w.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	got, err := w.Secret(it.ID, Password)
	if err != nil || string(got) != "s3cret-value" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestNothingReadableOnDisk(t *testing.T) {
	v := fresh(t)
	add(t, v, "very-unique-name", "very-unique-secret")
	add(t, v, "second", "x")
	filepath.Walk(v.dir, func(p string, st os.FileInfo, err error) error {
		if st.IsDir() {
			return nil
		}
		raw, _ := os.ReadFile(p)
		for _, s := range []string{"very-unique", "10.1.2.3", pw} {
			if bytes.Contains(raw, []byte(s)) {
				t.Errorf("%s contains %q", p, s)
			}
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v", p, st.Mode())
		}
		return nil
	})
}

// The body in memory must not hold the plain secret either.
func TestSecretsSealedInMemory(t *testing.T) {
	v := fresh(t)
	add(t, v, "a", "very-unique-secret")
	raw, _ := json.Marshal(v.body)
	if bytes.Contains(raw, []byte("very-unique-secret")) {
		t.Fatal("secret is plain inside the unlocked body")
	}
}

func TestTamperingIsDetected(t *testing.T) {
	v := fresh(t)
	add(t, v, "a", "b")
	orig, _ := os.ReadFile(v.Path())
	edits := map[string]func(f *file){
		"body":       func(f *file) { f.Body.Data[5] ^= 1 },
		"key":        func(f *file) { f.Key.Data[5] ^= 1 },
		"nonce":      func(f *file) { f.Body.Nonce[0] ^= 1 },
		"kdf time":   func(f *file) { f.KDF.Time++ },
		"kdf memory": func(f *file) { f.KDF.Memory += 1024 },
		"salt":       func(f *file) { f.KDF.Salt[0] ^= 1 },
	}
	for name, edit := range edits {
		f, err := parseFile(orig)
		if err != nil {
			t.Fatal(err)
		}
		edit(f)
		raw, _ := json.Marshal(f)
		os.WriteFile(v.Path(), raw, 0o600)
		if err := New(v.dir).Unlock(pw); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, edit := range map[string]func(f *file){
		"weak memory": func(f *file) { f.KDF.Memory = 8 },
		"huge memory": func(f *file) { f.KDF.Memory = 1 << 31 },
	} {
		f, _ := parseFile(orig)
		edit(f)
		raw, _ := json.Marshal(f)
		if _, err := parseFile(raw); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSecretsCannotBeSwappedBetweenItems(t *testing.T) {
	v := fresh(t)
	a, b := add(t, v, "a", "for-a"), add(t, v, "b", "for-b")
	v.body.Items[0].Secrets[Password] = v.body.Items[1].Secrets[Password]
	if got, err := v.Secret(a.ID, Password); err == nil {
		t.Fatalf("opened another item's secret: %q (%s)", got, b.ID)
	}
}

func TestChangePassword(t *testing.T) {
	v := fresh(t)
	it := add(t, v, "a", "keep-me")
	oldKey := bytes.Clone(v.dataKey)
	if err := v.ChangePassword("not the password", "another long password"); err == nil {
		t.Fatal("changed with a wrong current password")
	}
	if err := v.ChangePassword(pw, "another long password"); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(oldKey, v.dataKey) {
		t.Fatal("data key was not replaced")
	}
	w := New(v.dir)
	if err := w.Unlock(pw); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("old password still works: %v", err)
	}
	if err := w.Unlock("another long password"); err != nil {
		t.Fatal(err)
	}
	for _, x := range []*Vault{v, w} {
		if got, err := x.Secret(it.ID, Password); err != nil || string(got) != "keep-me" {
			t.Fatalf("got %q, %v", got, err)
		}
	}
}

func TestSaveKeepsAndClearsSecrets(t *testing.T) {
	v := fresh(t)
	it := add(t, v, "a", "one")
	it.Name = "renamed"
	if _, err := v.Save(it, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Secret(it.ID, Password); string(got) != "one" {
		t.Fatalf("secret lost on rename: %q", got)
	}
	saved, err := v.Save(it, map[string][]byte{Password: nil})
	if err != nil || saved.Has(Password) {
		t.Fatalf("secret not cleared: %v", err)
	}
}

func TestExportAndRestore(t *testing.T) {
	v := fresh(t)
	it := add(t, v, "a", "one")
	out := filepath.Join(t.TempDir(), "copy.oplk")
	if err := v.Export(out); err != nil {
		t.Fatal(err)
	}
	if err := v.Delete(it.ID); err != nil {
		t.Fatal(err)
	}
	if err := v.Restore(out); err != nil {
		t.Fatal(err)
	}
	if v.Unlocked() {
		t.Fatal("still unlocked after a restore")
	}
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Secret(it.ID, Password); err != nil || string(got) != "one" {
		t.Fatalf("got %q, %v", got, err)
	}
	if kept, _ := filepath.Glob(filepath.Join(v.dir, "vault-replaced-*.oplk")); len(kept) != 1 {
		t.Fatalf("replaced vault not kept: %v", kept)
	}
	bad := filepath.Join(t.TempDir(), "x")
	os.WriteFile(bad, []byte(`{"format":"other"}`), 0o600)
	if err := v.Restore(bad); !errors.Is(err, ErrNotAVault) {
		t.Fatalf("restored a file that is not a vault: %v", err)
	}
}

func TestRules(t *testing.T) {
	fastKDF(t)
	v := New(t.TempDir())
	if err := v.Create("short"); err == nil {
		t.Fatal("short master password accepted")
	}
	if err := v.Create(pw); err != nil {
		t.Fatal(err)
	}
	if err := v.Create(pw); !errors.Is(err, ErrExists) {
		t.Fatalf("overwrote a vault: %v", err)
	}
	if err := v.SetPrefs(Prefs{AutoLockMinutes: 0, ClipboardSeconds: 20}); err == nil {
		t.Fatal("auto-lock could be turned off")
	}
}

func BenchmarkUnlock(b *testing.B) {
	p := newKDF()
	for b.Loop() {
		wipe(p.derive(pw))
	}
}
