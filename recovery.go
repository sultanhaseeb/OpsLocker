package main

import (
	"errors"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// NewRecovery makes a recovery key for the page to show. It opens nothing until the
// user has written it down and SaveRecovery is called. Locking forgets it.
func (a *API) NewRecovery() (string, error) {
	a.Touch()
	code := vault.NewRecoveryCode()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.vault().Unlocked() {
		return "", vault.ErrLocked
	}
	a.recovery = code
	return code, nil
}

func (a *API) shownRecovery() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.recovery == "" {
		return "", errors.New("make the recovery key again")
	}
	return a.recovery, nil
}

// CopyRecovery copies the key that is on the screen, and clears the clipboard later.
func (a *API) CopyRecovery() error {
	code, err := a.shownRecovery()
	if err != nil {
		return err
	}
	return a.copyForNow(a.vault(), code)
}

// SaveRecovery makes the key on the screen the recovery key of the open profile.
func (a *API) SaveRecovery(password string) error {
	a.Touch()
	v := a.vault()
	code, err := a.shownRecovery()
	if err != nil {
		return err
	}
	if err := a.rekeyed(v, func() error { return v.SetRecovery(password, code) }); err != nil {
		return err
	}
	a.mu.Lock()
	a.recovery = ""
	a.mu.Unlock()
	return nil
}

// Recover opens the chosen profile with its recovery key and sets a new master password.
func (a *API) Recover(code, next string) error {
	a.Touch()
	p := a.current.Load()
	if p.vault.Unlocked() {
		return errLockFirst
	}
	if err := a.rekeyed(p.vault, func() error { return p.vault.Recover(code, next) }); err != nil {
		return err
	}
	a.unlocked(p)
	return nil
}
