package vault

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Quick unlock opens the vault with a fingerprint. The data key is wrapped for a
// private key that lives in the computer's security chip, and the chip uses that
// key only after a fingerprint match. The master password is not stored, and the
// file is useless on another computer.

const (
	quickFile   = "touchid.json"
	quickFormat = "opslocker-touchid"
)

// ErrQuickStale means that quick unlock has to be set up again.
var ErrQuickStale = errors.New("Touch ID has to be set up again; use your master password this time")

// Chip is a security chip that guards a P-256 key with a fingerprint.
type Chip interface {
	// Create makes a key. handle is a sealed reference that only this chip can
	// use, and public is the uncompressed public key.
	Create() (handle, public []byte, err error)
	// Agree asks for a fingerprint, then returns the ECDH secret with peer.
	Agree(handle, peer []byte) ([]byte, error)
}

type quick struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Handle  []byte `json:"handle"`
	Public  []byte `json:"public"`
	Peer    []byte `json:"peer"`
	Key     sealed `json:"key"`
}

func (v *Vault) quickPath() string { return filepath.Join(v.dir, quickFile) }

func (v *Vault) QuickEnabled() bool {
	_, err := os.Stat(v.quickPath())
	return err == nil
}

func quickKey(secret, public, peer []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, append(bytes.Clone(public), peer...), "opslocker/v1/touchid", keySize)
}

// EnableQuick sets up quick unlock with a new chip key. It asks for a fingerprint
// once, so that a setup that does not work is never saved.
func (v *Vault) EnableQuick(chip Chip) error {
	v.mu.Lock()
	dataKey := bytes.Clone(v.dataKey)
	unlocked := v.body != nil
	v.mu.Unlock()
	defer wipe(dataKey)
	if !unlocked {
		return ErrLocked
	}
	q, secret, err := wrapQuick(chip, dataKey)
	if err != nil {
		return err
	}
	defer wipe(secret)
	got, err := chip.Agree(q.Handle, q.Peer)
	if err != nil {
		return err
	}
	defer wipe(got)
	if !bytes.Equal(got, secret) {
		return errors.New("the Touch ID test did not work; nothing was changed")
	}
	return v.saveQuick(q)
}

func (v *Vault) saveQuick(q *quick) error {
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	return WriteAtomic(v.quickPath(), raw)
}

func wrapQuick(chip Chip, dataKey []byte) (*quick, []byte, error) {
	handle, public, err := chip.Create()
	if err != nil {
		return nil, nil, err
	}
	chipKey, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		return nil, nil, fmt.Errorf("the security chip gave a bad key: %w", err)
	}
	once, err := ecdh.P256().GenerateKey(rand.Reader) // used here and then forgotten
	if err != nil {
		return nil, nil, err
	}
	secret, err := once.ECDH(chipKey)
	if err != nil {
		return nil, nil, err
	}
	q := &quick{Format: quickFormat, Version: 1, Handle: handle, Public: public, Peer: once.PublicKey().Bytes()}
	kek, err := quickKey(secret, q.Public, q.Peer)
	if err != nil {
		return nil, nil, err
	}
	defer wipe(kek)
	q.Key, err = seal(kek, dataKey, []byte(quickFormat))
	return q, secret, err
}

// quickDataKey asks for a fingerprint and unwraps the data key.
func (v *Vault) quickDataKey(chip Chip) ([]byte, error) {
	raw, err := os.ReadFile(v.quickPath())
	if err != nil {
		return nil, ErrQuickStale
	}
	var q quick
	if json.Unmarshal(raw, &q) != nil || q.Format != quickFormat || q.Version != 1 {
		return nil, ErrQuickStale
	}
	secret, err := chip.Agree(q.Handle, q.Peer) // waits for the user, so hold no lock
	if err != nil {
		return nil, err
	}
	defer wipe(secret)
	kek, err := quickKey(secret, q.Public, q.Peer)
	if err != nil {
		return nil, err
	}
	defer wipe(kek)
	dataKey, err := q.Key.open(kek, []byte(quickFormat))
	if err != nil {
		return nil, ErrQuickStale
	}
	return dataKey, nil
}

// CheckQuick asks for a fingerprint while the vault is open. The file beside the
// vault is not trusted: only one that holds this vault's own key counts.
func (v *Vault) CheckQuick(chip Chip) error {
	if !v.Unlocked() {
		return ErrLocked
	}
	dataKey, err := v.quickDataKey(chip)
	if err != nil {
		return err
	}
	defer wipe(dataKey)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return ErrLocked
	}
	if subtle.ConstantTimeCompare(dataKey, v.dataKey) != 1 {
		return ErrQuickStale
	}
	return nil
}

// UnlockQuick asks for a fingerprint and opens the vault.
func (v *Vault) UnlockQuick(chip Chip) error {
	dataKey, err := v.quickDataKey(chip)
	if err != nil {
		return err
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	f, err := v.read()
	if err != nil {
		return err
	}
	b, err := openBody(f, dataKey)
	if err != nil {
		wipe(dataKey)
		return ErrQuickStale
	}
	return v.unlockWith(f, dataKey, b)
}

// DisableQuick forgets the wrapped key. The chip key cannot be used without it.
func (v *Vault) DisableQuick() error {
	err := os.Remove(v.quickPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RenewQuick moves quick unlock to the current data key, after the master
// password has changed. It makes a new chip key and does not trust the public
// key in the old file, because someone could have replaced it.
func (v *Vault) RenewQuick(chip Chip) error {
	if err := v.DisableQuick(); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return ErrLocked
	}
	q, secret, err := wrapQuick(chip, v.dataKey)
	if err != nil {
		return err
	}
	wipe(secret)
	return v.saveQuick(q)
}
