package main

import (
	"errors"
	"testing"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

func TestRecovery(t *testing.T) {
	a := open(t)
	save(t, a, "bastion")
	if a.State().Recovery {
		t.Fatal("has a recovery key before one was made")
	}
	if err := a.SaveRecovery(pw); err == nil {
		t.Fatal("saved a key that nobody saw")
	}
	code, err := a.NewRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if a.State().Recovery {
		t.Fatal("a key counts before the user has written it down")
	}
	if err := a.SaveRecovery("wrong password here"); err == nil || a.State().Recovery {
		t.Fatalf("saved without the password: %v", err)
	}
	if err := a.SaveRecovery(pw); err != nil || !a.State().Recovery {
		t.Fatal(err)
	}
	if err := a.SaveRecovery(pw); err == nil {
		t.Fatal("kept the key after saving it")
	}
	if err := a.Recover(code, "another long password"); !errors.Is(err, errLockFirst) {
		t.Fatalf("recovered an open profile: %v", err)
	}
	a.Lock()
	if s := a.State(); !s.Recovery || s.Unlocked {
		t.Fatal("the lock screen can't tell that there is a recovery key")
	}
	if err := a.Recover(code, "another long password"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, a); got != "bastion" {
		t.Fatalf("got %q", got)
	}
	a.Lock()
	if err := a.Unlock("another long password"); err != nil {
		t.Fatal(err)
	}
}

func TestLockingForgetsAnUnsavedRecoveryKey(t *testing.T) {
	a := open(t)
	if _, err := a.NewRecovery(); err != nil {
		t.Fatal(err)
	}
	a.Lock()
	if _, err := a.NewRecovery(); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("made a key while locked: %v", err)
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveRecovery(pw); err == nil || a.State().Recovery {
		t.Fatal("remembered the key after locking")
	}
}

// Each profile has its own recovery key.
func TestRecoveryIsPerProfile(t *testing.T) {
	a := open(t)
	code, _ := a.NewRecovery()
	if err := a.SaveRecovery(pw); err != nil {
		t.Fatal(err)
	}
	a.Lock()
	if err := a.CreateProfile("Work", pw); err != nil {
		t.Fatal(err)
	}
	if a.State().Recovery {
		t.Fatal("a new profile has the recovery key of another one")
	}
	a.Lock()
	if err := a.Recover(code, "another long password"); !errors.Is(err, vault.ErrNoRecovery) {
		t.Fatalf("got %v", err)
	}
}
