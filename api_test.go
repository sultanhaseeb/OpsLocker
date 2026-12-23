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
	if err := a.Create(pw); err != nil {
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
	if p, _ := a.vault.Secret(v.ID, vault.Passphrase); p != nil {
		t.Fatal("old passphrase was kept")
	}
	gone, err := a.Save(ItemInput{ID: v.ID, Kind: "server", Name: "s2", Host: "h", Username: "u", RemoveKey: true})
	if err != nil || gone.HasKey || gone.KeyFingerprint != "" {
		t.Fatalf("%+v %v", gone, err)
	}
}
