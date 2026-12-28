package main

import (
	"errors"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/touchid"
	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// While the vault is open, another program can click in the window as the user
// would. So the user can choose that each use of a secret needs a fingerprint or
// the master password. The page asks for it when a call returns errConfirm, and
// then repeats the call.

// errConfirm is known to the page. See confirm.tsx.
var errConfirm = errors.New("confirm that it is you")

// confirmedFor is how long an answer waits for the call that it belongs to. The
// user may have to accept a server's fingerprint in between.
const confirmedFor = 2 * time.Minute

// What the user can confirm. Most are followed by the ID of an item.
const (
	toShow     = "show:"
	toCopy     = "copy:"
	toConnect  = "connect:"
	toChange   = "change:"
	toSettings = "settings"
)

// confirm lets one call through after the user has confirmed exactly that.
func (a *API) confirm(v *vault.Vault, what string) error {
	if v.Prefs().Confirm != vault.ConfirmOn {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	until, ok := a.confirmed[what]
	delete(a.confirmed, what)
	if !ok || now().After(until) {
		return errConfirm
	}
	return nil
}

func (a *API) grant(p *opened, what string) error {
	a.Touch()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current.Load() != p || !p.vault.Unlocked() {
		return vault.ErrLocked // while the user was answering
	}
	a.confirmed[what] = now().Add(confirmedFor)
	return nil
}

func (a *API) forgetConfirmed() {
	a.mu.Lock()
	clear(a.confirmed)
	a.recovery = ""
	a.mu.Unlock()
}

// ConfirmTouchID shows the fingerprint sign at a place in the window and waits. It
// returns false when the wait ended without an answer.
func (a *API) ConfirmTouchID(what string, at touchid.Spot) (bool, error) {
	p := a.current.Load()
	err := p.vault.CheckQuick(a.touch.In(a.window(), at))
	if errors.Is(err, touchid.ErrCancelled) {
		return false, nil
	}
	if err == nil {
		err = a.grant(p, what)
	}
	return err == nil, err
}

func (a *API) ConfirmPassword(what, password string) error {
	p := a.current.Load()
	if err := p.vault.CheckPassword(password); err != nil {
		return err
	}
	return a.grant(p, what)
}

// asks says whether connecting in this environment needs a confirmation.
func asks(v *vault.Vault, env string) bool {
	for _, e := range v.Envs() {
		if e.ID == env {
			return e.Ask
		}
	}
	return false
}

// confirmChange asks when a change would send a saved secret to another place, or
// let it be used without asking.
func (a *API) confirmChange(v *vault.Vault, it vault.Item) error {
	if it.ID == "" {
		return nil
	}
	old, err := v.Item(it.ID)
	if err != nil || len(old.Secrets) == 0 {
		return err
	}
	if old.Host == it.Host && old.Port == it.Port && old.URL == it.URL && (!asks(v, old.Env) || asks(v, it.Env)) {
		return nil
	}
	return a.confirm(v, toChange+it.ID)
}
