package vault

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fakeChip stands in for the Secure Enclave. Its keys stay in memory, like the
// real ones stay in the chip.
type fakeChip struct {
	keys   map[string]*ecdh.PrivateKey
	refuse error
	asked  int
}

func newChip() *fakeChip { return &fakeChip{keys: map[string]*ecdh.PrivateKey{}} }

func (c *fakeChip) Create() ([]byte, []byte, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	h := randomBytes(16)
	c.keys[string(h)] = k
	return h, k.PublicKey().Bytes(), err
}

func (c *fakeChip) Agree(handle, peer []byte) ([]byte, error) {
	c.asked++
	if c.refuse != nil {
		return nil, c.refuse
	}
	k, ok := c.keys[string(handle)]
	if !ok {
		return nil, ErrQuickStale
	}
	p, err := ecdh.P256().NewPublicKey(peer)
	if err != nil {
		return nil, err
	}
	return k.ECDH(p)
}

func TestQuickUnlock(t *testing.T) {
	v, chip := fresh(t), newChip()
	it := add(t, v, "a", "one")
	if err := v.EnableQuick(chip); err != nil || !v.QuickEnabled() || chip.asked != 1 {
		t.Fatalf("enable: %v, asked %d times", err, chip.asked)
	}
	// A save after the setup must still open with a fingerprint.
	add(t, v, "b", "two")
	v.Lock()
	w := New(v.dir)
	if err := w.UnlockQuick(chip); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Secret(it.ID, Password); err != nil || string(got) != "one" {
		t.Fatalf("got %q, %v", got, err)
	}
	if items, _ := w.Items(); len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	// The password keeps working.
	if err := New(v.dir).Unlock(pw); err != nil {
		t.Fatal(err)
	}
}

func TestQuickNeedsTheChipAndTheFinger(t *testing.T) {
	v, chip := fresh(t), newChip()
	if err := v.EnableQuick(chip); err != nil {
		t.Fatal(err)
	}
	dataKey := bytes.Clone(v.dataKey)
	v.Lock()
	if err := v.UnlockQuick(newChip()); err == nil || v.Unlocked() {
		t.Fatalf("opened on another computer: %v", err)
	}
	chip.refuse = errors.New("no match")
	if err := v.UnlockQuick(chip); err == nil || v.Unlocked() {
		t.Fatalf("opened without a fingerprint: %v", err)
	}
	raw, _ := os.ReadFile(v.quickPath())
	if bytes.Contains(raw, dataKey) || bytes.Contains(raw, []byte(pw)) {
		t.Fatal("the file holds a readable key")
	}
	if err := v.EnableQuick(chip); !errors.Is(err, ErrLocked) {
		t.Fatalf("enabled while locked: %v", err)
	}
}

func TestQuickIsNotSavedWhenTheTestFails(t *testing.T) {
	v, chip := fresh(t), newChip()
	chip.refuse = errors.New("cancelled")
	if err := v.EnableQuick(chip); err == nil || v.QuickEnabled() {
		t.Fatalf("saved a setup that was never confirmed: %v", err)
	}
}

func TestQuickAfterPasswordChange(t *testing.T) {
	v, chip := fresh(t), newChip()
	if err := v.EnableQuick(chip); err != nil {
		t.Fatal(err)
	}
	old, _ := os.ReadFile(v.quickPath())
	if err := v.ChangePassword(pw, "another long password"); err != nil {
		t.Fatal(err)
	}
	if err := v.RenewQuick(chip); err != nil {
		t.Fatal(err)
	}
	renewed, _ := os.ReadFile(v.quickPath())
	v.Lock()
	if err := v.UnlockQuick(chip); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	os.WriteFile(v.quickPath(), old, 0o600)
	if err := v.UnlockQuick(chip); !errors.Is(err, ErrQuickStale) {
		t.Fatalf("a setup from before the change still works: %v", err)
	}
	os.WriteFile(v.quickPath(), bytes.Replace(renewed, []byte(`"handle":"`), []byte(`"handle":"AAAA`), 1), 0o600)
	if err := v.UnlockQuick(chip); err == nil {
		t.Fatal("opened with a changed file")
	}
}

func TestRestoreAndDisableTurnQuickOff(t *testing.T) {
	v, chip := fresh(t), newChip()
	if err := v.EnableQuick(chip); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "copy.oplk")
	if err := v.Export(out); err != nil {
		t.Fatal(err)
	}
	if err := v.Restore(out); err != nil || v.QuickEnabled() {
		t.Fatalf("still on after a restore: %v", err)
	}
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if err := v.EnableQuick(chip); err != nil {
		t.Fatal(err)
	}
	if err := v.DisableQuick(); err != nil || v.QuickEnabled() {
		t.Fatal("still on")
	}
	if err := v.DisableQuick(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckQuick(t *testing.T) {
	v, chip := fresh(t), newChip()
	if err := v.CheckQuick(chip); !errors.Is(err, ErrQuickStale) {
		t.Fatalf("passed without Touch ID: %v", err)
	}
	if err := v.EnableQuick(chip); err != nil {
		t.Fatal(err)
	}
	if err := v.CheckQuick(chip); err != nil {
		t.Fatal(err)
	}
	chip.refuse = errors.New("no finger")
	if err := v.CheckQuick(chip); err != chip.refuse {
		t.Fatalf("passed without a finger: %v", err)
	}
	chip.refuse = nil

	// Another program can write the file, with a key that needs no finger. It does
	// not know this vault's key, so its file must not count.
	forged, _, err := wrapQuick(chip, randomBytes(keySize))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.saveQuick(forged); err != nil {
		t.Fatal(err)
	}
	if err := v.CheckQuick(chip); !errors.Is(err, ErrQuickStale) {
		t.Fatalf("took a forged file: %v", err)
	}
	v.Lock()
	if err := v.CheckQuick(chip); !errors.Is(err, ErrLocked) {
		t.Fatalf("checked while locked: %v", err)
	}
}
