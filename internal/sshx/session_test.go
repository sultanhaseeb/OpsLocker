package sshx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests talk to a real OpenSSH server, and are skipped where there is
// none (or where the test user cannot start one).
type server struct {
	port int
	user string
	key  []byte
	dir  string
	stop func()
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Skipf("%s: %v %s", name, err, out)
	}
}

func start(t *testing.T, dir string, port int, hostKey string) func() {
	t.Helper()
	bin, err := exec.LookPath("sshd")
	if err != nil {
		if _, e := os.Stat("/usr/sbin/sshd"); e != nil {
			t.Skip("no sshd here")
		}
		bin = "/usr/sbin/sshd"
	}
	os.MkdirAll("/run/sshd", 0o755)
	cfg := filepath.Join(dir, "sshd_config")
	os.WriteFile(cfg, fmt.Appendf(nil, "Port %d\nListenAddress 127.0.0.1\nHostKey %s\nAuthorizedKeysFile %s\nStrictModes no\nUsePAM no\nPasswordAuthentication no\nPermitRootLogin yes\nPidFile none\n",
		port, hostKey, filepath.Join(dir, "authorized")), 0o600)
	cmd := exec.Command(bin, "-D", "-e", "-f", cfg)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	for range 50 {
		if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			c.Close()
			return func() { cmd.Process.Kill(); cmd.Wait() }
		}
		time.Sleep(50 * time.Millisecond)
	}
	cmd.Process.Kill()
	t.Skip("sshd did not start")
	return nil
}

func newServer(t *testing.T) *server {
	t.Helper()
	dir := t.TempDir()
	run(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, "host1"))
	run(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, "host2"))
	run(t, "ssh-keygen", "-q", "-t", "rsa", "-b", "2048", "-m", "PEM", "-N", "", "-f", filepath.Join(dir, "user.pem"))
	pub, _ := os.ReadFile(filepath.Join(dir, "user.pem.pub"))
	os.WriteFile(filepath.Join(dir, "authorized"), pub, 0o600)
	key, _ := os.ReadFile(filepath.Join(dir, "user.pem"))
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	u, _ := user.Current()
	s := &server{port: port, user: u.Username, key: key, dir: dir}
	s.stop = start(t, dir, port, filepath.Join(dir, "host1"))
	t.Cleanup(func() { s.stop() })
	return s
}

func (s *server) target() Target {
	return Target{Host: "127.0.0.1", Port: s.port, User: s.user, Key: s.key, Cols: 80, Rows: 24}
}

func waitFor(t *testing.T, m *Manager, want string) string {
	t.Helper()
	var all bytes.Buffer
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		for _, c := range m.Poll(ctx) {
			all.Write(c.Data)
			if c.Closed {
				fmt.Fprintf(&all, "[closed: %s]", c.Reason)
			}
		}
		if strings.Contains(all.String(), want) {
			return all.String()
		}
	}
	t.Fatalf("never saw %q in %q", want, all.String())
	return ""
}

func TestTerminal(t *testing.T) {
	s := newServer(t)
	m := NewManager()
	defer m.CloseAll()

	// An unknown server must stop before any login is tried.
	var hk, wrong *HostKeyError
	if _, _, err := m.Open(t.Context(), s.target()); !errors.As(err, &hk) || hk.Changed {
		t.Fatalf("unknown server: %v", err)
	}
	bad := s.target()
	bad.Accept = "SHA256:something-else"
	if _, _, err := m.Open(t.Context(), bad); !errors.As(err, &wrong) {
		t.Fatalf("accepted the wrong fingerprint: %v", err)
	}

	ok := s.target()
	ok.Accept = hk.Fingerprint
	id, key, err := m.Open(t.Context(), ok)
	if err != nil {
		t.Fatal(err)
	}
	m.Resize(id, 101, 33)
	m.Send(id, []byte("echo size $(stty size); echo sum $((40+2))\n"))
	waitFor(t, m, "size 33 101")
	m.Send(id, []byte("seq 1 300000 | tail -c 20; seq 1 200000; echo do''ne\n")) // more than the buffer
	waitFor(t, m, "200000\r\ndone")
	m.Send(id, []byte("exit\n"))
	waitFor(t, m, "[closed: The session ended.]")
	if err := m.Send(id, []byte("x")); err == nil {
		t.Fatal("sent to a closed session")
	}

	// The same server is now known.
	again := s.target()
	again.Known = key.Marshal()
	if _, _, err := m.Open(t.Context(), again); err != nil {
		t.Fatal(err)
	}

	// Another host key on the same address must be refused, even if the user
	// "accepts" it without forgetting the old one first.
	s.stop()
	s.stop = start(t, s.dir, s.port, filepath.Join(s.dir, "host2"))
	if _, _, err := m.Open(t.Context(), again); !errors.As(err, &hk) || !hk.Changed {
		t.Fatalf("changed server: %v", err)
	}
	again.Accept = hk.Fingerprint
	if _, _, err := m.Open(t.Context(), again); !errors.As(err, &hk) || !hk.Changed {
		t.Fatalf("changed server accepted: %v", err)
	}
}

func TestLoginRefused(t *testing.T) {
	s := newServer(t)
	run(t, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(s.dir, "other"))
	other, _ := os.ReadFile(filepath.Join(s.dir, "other"))
	m := NewManager()
	tg := s.target()
	tg.Key = other
	var hk *HostKeyError
	_, _, err := m.Open(t.Context(), tg)
	errors.As(err, &hk)
	tg.Accept = hk.Fingerprint
	if _, _, err := m.Open(t.Context(), tg); err == nil || !strings.Contains(err.Error(), "did not accept the login") {
		t.Fatalf("got %v", err)
	}
	tg.Port = 1
	if _, _, err := m.Open(t.Context(), tg); err == nil || !strings.Contains(err.Error(), "refused the connection") {
		t.Fatalf("got %v", err)
	}
}

func TestInspect(t *testing.T) {
	dir := t.TempDir()
	for _, a := range [][]string{{"plain", "ed25519", ""}, {"locked", "ed25519", "open sesame"}} {
		run(t, "ssh-keygen", "-q", "-t", a[1], "-N", a[2], "-f", filepath.Join(dir, a[0]))
	}
	read := func(n string) []byte { b, _ := os.ReadFile(filepath.Join(dir, n)); return b }
	if k, err := Inspect(read("plain"), nil); err != nil || k.Encrypted || k.Fingerprint == "" {
		t.Fatalf("%+v %v", k, err)
	}
	if k, err := Inspect(read("locked"), nil); err != nil || !k.Encrypted {
		t.Fatalf("%+v %v", k, err)
	}
	if _, err := Inspect(read("locked"), []byte("wrong")); !errors.Is(err, ErrBadPassphrase) {
		t.Fatal(err)
	}
	if k, err := Inspect(read("locked"), []byte("open sesame")); err != nil || !k.Encrypted {
		t.Fatalf("%+v %v", k, err)
	}
	if _, err := Inspect(read("plain.pub"), nil); err == nil || !strings.Contains(err.Error(), "public key") {
		t.Fatal(err)
	}
}
