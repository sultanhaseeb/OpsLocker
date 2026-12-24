package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// guarded is an open vault that asks, with a server and a login in Prod.
func guarded(t *testing.T) (a *API, server, login ItemView) {
	t.Helper()
	a = open(t)
	p := a.vault().Prefs()
	p.Confirm = vault.ConfirmOn
	if err := a.SetPrefs(p); err != nil {
		t.Fatal(err)
	}
	secret := "hunter2"
	var err error
	// Nothing listens on port 1, so a connection that is let through fails at once.
	if server, err = a.Save(ItemInput{Kind: "server", Name: "db", Host: "127.0.0.1", Port: 1, Username: "u", Env: "prod", Password: &secret}); err != nil {
		t.Fatal(err)
	}
	if login, err = a.Save(ItemInput{Kind: "login", Name: "site", URL: "https://example.com", Env: "prod", Password: &secret}); err != nil {
		t.Fatal(err)
	}
	return a, server, login
}

func TestSecretsNeedAConfirmation(t *testing.T) {
	a, server, login := guarded(t)
	if _, err := a.Reveal(login.ID); err != errConfirm {
		t.Fatalf("showed a password: %v", err)
	}
	if err := a.CopyPassword(login.ID); err != errConfirm {
		t.Fatalf("copied a password: %v", err)
	}
	if _, err := a.Connect(context.Background(), server.ID, "", 80, 24); err != errConfirm {
		t.Fatalf("connected: %v", err)
	}
	if err := a.ConfirmPassword(toShow+login.ID, "not the password"); err == nil {
		t.Fatal("took a wrong password")
	}
	if _, err := a.Reveal(login.ID); err != errConfirm {
		t.Fatalf("showed a password after a wrong answer: %v", err)
	}

	// An answer counts once, and only for what was asked.
	if err := a.ConfirmPassword(toShow+login.ID, pw); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Reveal(server.ID); err != errConfirm {
		t.Error("the answer worked for another item")
	}
	if err := a.CopyPassword(login.ID); err != errConfirm {
		t.Error("the answer worked for another action")
	}
	if got, err := a.Reveal(login.ID); err != nil || got != "hunter2" {
		t.Fatal(got, err)
	}
	if _, err := a.Reveal(login.ID); err != errConfirm {
		t.Error("the answer worked twice")
	}
	if err := a.ConfirmPassword(toConnect+server.ID, pw); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Connect(context.Background(), server.ID, "", 80, 24); err == nil || err == errConfirm {
		t.Errorf("did not try to connect: %v", err)
	}
}

func TestAnswersDoNotLast(t *testing.T) {
	a, _, login := guarded(t)
	if err := a.ConfirmPassword(toShow+login.ID, pw); err != nil {
		t.Fatal(err)
	}
	a.confirmed[toShow+login.ID] = now().Add(-time.Second)
	if _, err := a.Reveal(login.ID); err != errConfirm {
		t.Error("an old answer still worked")
	}
	if err := a.ConfirmPassword(toShow+login.ID, pw); err != nil {
		t.Fatal(err)
	}
	a.Lock()
	if err := a.ConfirmPassword(toShow+login.ID, pw); err != vault.ErrLocked {
		t.Errorf("confirmed while locked: %v", err)
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Reveal(login.ID); err != errConfirm {
		t.Error("an answer from before locking still worked")
	}
}

func TestNoWayAroundTheConfirmation(t *testing.T) {
	a, server, login := guarded(t)
	staging, err := a.SaveEnv(vault.Env{Name: "Staging", Color: "amber"})
	if err != nil {
		t.Fatal(err)
	}
	move := func(i ItemView, change func(*ItemInput)) error {
		in := ItemInput{ID: i.ID, Kind: i.Kind, Name: i.Name, URL: i.URL, Host: i.Host, Port: i.Port, Username: i.Username, Env: i.Env}
		change(&in)
		_, err := a.Save(in)
		return err
	}
	prefs := a.vault().Prefs()
	for name, try := range map[string]func() error{
		"turn it off":            func() error { p := prefs; p.Confirm = vault.ConfirmOff; return a.SetPrefs(p) },
		"make it undecided":      func() error { p := prefs; p.Confirm = ""; return a.SetPrefs(p) },
		"stop asking in Prod":    func() error { _, err := a.SaveEnv(vault.Env{ID: "prod", Name: "Prod", Color: "red"}); return err },
		"delete Prod":            func() error { return a.DeleteEnv("prod") },
		"move the server":        func() error { return move(server, func(in *ItemInput) { in.Env = staging.ID }) },
		"take it out of Prod":    func() error { return move(server, func(in *ItemInput) { in.Env = "" }) },
		"send it to another one": func() error { return move(server, func(in *ItemInput) { in.Host = "evil.example.com" }) },
		"another port":           func() error { return move(server, func(in *ItemInput) { in.Port = 2222 }) },
		"another website":        func() error { return move(login, func(in *ItemInput) { in.URL = "https://evil.example.com" }) },
	} {
		if err := try(); err != errConfirm {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Other changes do not ask.
	if err := move(server, func(in *ItemInput) { in.Name, in.Tags = "database", []string{"Zurich"} }); err != nil {
		t.Error(err)
	}
	p := prefs
	p.AutoLockMinutes = 1
	if err := a.SetPrefs(p); err != nil {
		t.Error(err)
	}
	if _, err := a.SaveEnv(vault.Env{ID: "prod", Name: "Production", Color: "purple", Ask: true}); err != nil {
		t.Error(err)
	}
	// A confirmed change goes through.
	if err := a.ConfirmPassword(toChange+server.ID, pw); err != nil {
		t.Fatal(err)
	}
	if err := move(server, func(in *ItemInput) { in.Env = staging.ID }); err != nil {
		t.Error(err)
	}
	if _, err := a.Connect(context.Background(), server.ID, "", 80, 24); err == errConfirm {
		t.Error("asked in an environment that should not ask")
	}
	if err := a.ConfirmPassword(toSettings, pw); err != nil {
		t.Fatal(err)
	}
	p.Confirm = vault.ConfirmOff
	if err := a.SetPrefs(p); err != nil {
		t.Fatal(err)
	}
	if got, err := a.Reveal(login.ID); err != nil || got != "hunter2" {
		t.Error("asked after it was turned off", err)
	}
}

func TestConfirmationStartsWithTouchID(t *testing.T) {
	a := open(t)
	if a.vault().Prefs().Confirm != "" {
		t.Fatal("it is on without Touch ID")
	}
	if _, err := a.SaveEnv(vault.Env{ID: "prod", Name: "Prod", Color: "red"}); err != nil { // as saved before
		t.Fatal(err)
	}
	a.Lock()
	file := filepath.Join(filepath.Dir(a.vault().Path()), "touchid.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if a.vault().Prefs().Confirm != vault.ConfirmOn || !asks(a.vault(), "prod") {
		t.Fatal("it did not turn on")
	}
	// Deleting the Touch ID file must not turn it off again.
	a.Lock()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if a.vault().Prefs().Confirm != vault.ConfirmOn {
		t.Error("deleting a file turned it off")
	}
}

// One answer is enough for a first connection, which also asks about the server's
// fingerprint. It must not leave a second connection open to anyone.
func TestOneAnswerForAFirstConnection(t *testing.T) {
	a, server, _ := guarded(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	conf := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, os.ErrPermission }}
	conf.AddHostKey(signer)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { _, _, _, _ = ssh.NewServerConn(c, conf); c.Close() }()
		}
	}()
	in := ItemInput{ID: server.ID, Kind: "server", Name: "db", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Username: "u", Env: "prod"}
	if err := a.ConfirmPassword(toChange+server.ID, pw); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Save(in); err != nil {
		t.Fatal(err)
	}

	if err := a.ConfirmPassword(toConnect+server.ID, pw); err != nil {
		t.Fatal(err)
	}
	r, err := a.Connect(context.Background(), server.ID, "", 80, 24)
	if err != nil || r.Question != "unknown" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := a.Connect(context.Background(), server.ID, r.Fingerprint, 80, 24); err == nil || err == errConfirm {
		t.Fatalf("did not go on after the answer: %v", err) // the server refuses the password
	}
	if _, err := a.Connect(context.Background(), server.ID, r.Fingerprint, 80, 24); err != errConfirm {
		t.Errorf("connected again without asking: %v", err)
	}
}
