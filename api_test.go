package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

const pw = "correct horse battery"

func open(t *testing.T) *API {
	t.Helper()
	a := NewAPI(t.TempDir())
	a.screenLocked = func() bool { return false } // whatever this computer is doing
	if err := a.CreateProfile("Test", pw); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAutoLock(t *testing.T) {
	a := open(t)
	a.tick()
	if !a.State().Unlocked {
		t.Fatal("locked while in use")
	}
	a.touched = a.touched.Add(-time.Duration(vault.DefaultPrefs.AutoLockMinutes) * time.Minute)
	a.tick()
	if a.State().Unlocked {
		t.Fatal("did not lock when idle")
	}
	if err := a.Send("x", []byte("ls\n")); err != vault.ErrLocked {
		t.Fatalf("a locked app sent input to a terminal: %v", err)
	}
	if _, err := a.List(); err != vault.ErrLocked {
		t.Fatalf("listed items while locked: %v", err)
	}
}

func TestLocksWithTheScreen(t *testing.T) {
	a := open(t)
	locked := false
	a.screenLocked = func() bool { return locked }
	a.tick()
	if !a.State().Unlocked {
		t.Fatal("locked while the screen was not")
	}
	locked = true
	a.tick()
	if a.State().Unlocked {
		t.Fatal("stayed open while the screen was locked")
	}
}

func TestPastedAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"ssh ubuntu@10.0.0.4":     "ubuntu 10.0.0.4 22",
		"ubuntu@10.0.0.4:2222":    "ubuntu 10.0.0.4 2222",
		"ssh://ops@db.internal":   "ops db.internal 22",
		"root@[2001:db8::1]:2200": "root 2001:db8::1 2200",
		"root@2001:db8::1":        "root 2001:db8::1 22",
	} {
		var it vault.Item
		if err := setHost(&it, in, 22); err != nil {
			t.Errorf("%s: %v", in, err)
		} else if got := strings.Join([]string{it.Username, it.Host, strconv.Itoa(it.Port)}, " "); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "u@host name", "u@host/path"} {
		var it vault.Item
		if setHost(&it, in, 22) == nil {
			t.Errorf("accepted %q", in)
		}
	}
}

func TestOnlyWebAddresses(t *testing.T) {
	if u, err := cleanURL("grafana.example.com/d/1"); err != nil || u != "https://grafana.example.com/d/1" {
		t.Fatal(u, err)
	}
	for _, in := range []string{"file:///etc/passwd", "javascript://x/%0aalert(1)", "ssh://host", "https://", ""} {
		if u, err := cleanURL(in); err == nil {
			t.Errorf("accepted %q as %q", in, u)
		}
	}
}

func TestKeyIsReplacedAndRemoved(t *testing.T) {
	a := open(t)
	dir := t.TempDir()
	gen := func(name, pass string) string {
		p := filepath.Join(dir, name)
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-f", p).CombinedOutput(); err != nil {
			t.Skipf("ssh-keygen: %s", out)
		}
		b, _ := os.ReadFile(p)
		return string(b)
	}
	pass := "open sesame"
	in := ItemInput{Kind: "server", Name: "s", Host: "h", Username: "u", KeyText: gen("a", pass)}
	if _, err := a.Save(in); err == nil {
		t.Fatal("saved a protected key without its passphrase")
	}
	in.Passphrase = &pass
	v, err := a.Save(in)
	if err != nil || !v.HasKey || v.KeyFingerprint == "" {
		t.Fatalf("%+v %v", v, err)
	}

	// Renaming keeps the key.
	keep, err := a.Save(ItemInput{ID: v.ID, Kind: "server", Name: "s2", Host: "h", Username: "u"})
	if err != nil || !keep.HasKey || keep.KeyFingerprint != v.KeyFingerprint {
		t.Fatalf("%+v %v", keep, err)
	}
	// A new key without a passphrase drops the old passphrase.
	next, err := a.Save(ItemInput{ID: v.ID, Kind: "server", Name: "s2", Host: "h", Username: "u", KeyText: gen("b", "")})
	if err != nil || next.KeyFingerprint == v.KeyFingerprint {
		t.Fatalf("%+v %v", next, err)
	}
	if p, _ := a.vault().Secret(v.ID, vault.Passphrase); p != nil {
		t.Fatal("old passphrase was kept")
	}
	gone, err := a.Save(ItemInput{ID: v.ID, Kind: "server", Name: "s2", Host: "h", Username: "u", RemoveKey: true})
	if err != nil || gone.HasKey || gone.KeyFingerprint != "" {
		t.Fatalf("%+v %v", gone, err)
	}
}

func save(t *testing.T, a *API, name string) {
	t.Helper()
	if _, err := a.Save(ItemInput{Kind: "server", Name: name, Host: "10.0.0.4", Username: "u"}); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, a *API) string {
	t.Helper()
	items, err := a.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, i := range items {
		out = append(out, i.Name)
	}
	return strings.Join(out, ",")
}

func TestProfiles(t *testing.T) {
	const other = "another long password"
	a := open(t)
	first := a.State().Profile
	save(t, a, "one")
	if err := a.CreateProfile("Work", other); err == nil {
		t.Fatal("made a profile while another was open")
	}
	if err := a.ChooseProfile(first); err == nil {
		t.Fatal("changed the profile while it was open")
	}
	a.vault().Lock()
	for _, bad := range []string{"", "test", "a\x00b"} {
		if err := a.CreateProfile(bad, other); err == nil {
			t.Errorf("accepted the name %q", bad)
		}
	}
	if err := a.CreateProfile("Work", "short"); err == nil || len(a.State().Profiles) != 1 {
		t.Fatal("a refused password left a profile behind")
	}
	if err := a.CreateProfile("Work", other); err != nil {
		t.Fatal(err)
	}
	work := a.State().Profile
	if work == first || names(t, a) != "" {
		t.Fatal("the new profile is not empty")
	}
	save(t, a, "two")
	a.vault().Lock()

	// Starting again chooses the profile that was opened last.
	a = NewAPI(a.profiles.Dir)
	a.screenLocked = func() bool { return false }
	if a.State().Profile != work || len(a.State().Profiles) != 2 {
		t.Fatalf("%+v", a.State())
	}
	if err := a.Unlock(pw); err == nil {
		t.Fatal("one profile's password opened the other")
	}
	if err := a.ChooseProfile("../.."); err == nil {
		t.Fatal("left the data folder")
	}
	if err := a.ChooseProfile(first); err != nil {
		t.Fatal(err)
	}
	if err := a.Unlock(pw); err != nil || names(t, a) != "one" {
		t.Fatal(err)
	}
	if err := a.RenameProfile("work"); err == nil {
		t.Fatal("two profiles with one name")
	}
	if err := a.RenameProfile("Home"); err != nil {
		t.Fatal(err)
	}

	// Deleting one leaves the other as it was, even though its folder is inside.
	if err := a.DeleteProfile("wrong password here"); err == nil {
		t.Fatal("deleted without the password")
	}
	p := a.current.Load()
	if err := a.DeleteProfile(pw); err != nil {
		t.Fatal(err)
	}
	if s := a.State(); len(s.Profiles) != 1 || s.Profile != work || s.Unlocked || p.vault.Unlocked() {
		t.Fatalf("%+v", s)
	}
	if err := a.Unlock(other); err != nil || names(t, a) != "two" {
		t.Fatal(err)
	}
}

// A slow unlock must not open a profile that the user has already left.
func TestLeavingWhileUnlocking(t *testing.T) {
	a := open(t)
	p := a.current.Load()
	a.choose("")
	if err := p.vault.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if a.unlocked(p) || p.vault.Unlocked() {
		t.Fatal("left a vault open that nobody can see")
	}
}

func TestVaultFromBeforeProfiles(t *testing.T) {
	dir := t.TempDir()
	if err := vault.New(dir).Create(pw); err != nil {
		t.Fatal(err)
	}
	a := NewAPI(dir)
	s := a.State()
	if len(s.Profiles) != 1 || s.Profiles[0].Name != "Personal" || s.Path != filepath.Join(dir, vault.FileName) {
		t.Fatalf("%+v", s)
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreAsProfile(t *testing.T) {
	a := open(t)
	save(t, a, "one")
	backup := filepath.Join(t.TempDir(), "b.oplk")
	if err := a.vault().Export(backup); err != nil {
		t.Fatal(err)
	}
	a.vault().Lock()
	if err := a.restore(a.current.Load(), "Copy", backup); err != nil {
		t.Fatal(err)
	}
	if err := a.Unlock(pw); err != nil || names(t, a) != "one" || len(a.State().Profiles) != 2 {
		t.Fatalf("%v %+v", err, a.State())
	}
}
