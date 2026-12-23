// Package touchid asks a Mac's Secure Enclave to guard a key with a fingerprint.
//
// Only Apple's Swift library offers this to apps without a paid Apple account,
// so the work is in touchid.swift. It is part of the app that
// scripts/package-mac.sh makes; after a plain "go build", Touch ID is simply not
// offered.
package touchid

import (
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// ErrCancelled means that the user chose to type the password instead.
var ErrCancelled = errors.New("cancelled")

// ErrInterrupted means that the wait ended without an answer: nobody came, or
// the app or macOS stopped it. It is also an ErrCancelled.
var ErrInterrupted = fmt.Errorf("interrupted: %w", ErrCancelled)

type caller func(command string, input []byte, window unsafe.Pointer) []byte

// native runs touchid.swift, when it is part of this build.
var native caller

// Spot is the middle of the fingerprint sign, in points from the window's top left.
type Spot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Sensor is the Mac's fingerprint sensor. It implements vault.Chip, and macOS
// shows its own box when it asks for a finger. See In for the other way.
type Sensor struct {
	call   caller
	window unsafe.Pointer
	spot   *Spot
}

func Find() Sensor { return Sensor{call: native} }

// In returns a sensor that shows the fingerprint sign inside a window instead of
// in a macOS box. It waits until Cancel, and listens only while that window is in
// front. A new wait ends the one before.
func (s Sensor) In(window unsafe.Pointer, at Spot) Sensor {
	s.window, s.spot = window, &at
	return s
}

// Move follows the page when the window changes size.
func (s Sensor) Move(to Spot) { _, _ = s.run("move", to) }

// Cancel ends the wait in the window, if there is one.
func (s Sensor) Cancel() { _, _ = s.run("cancel", nil) }

type reply struct {
	Key       []byte `json:"key"`
	PublicKey []byte `json:"publicKey"`
	Secret    []byte `json:"secret"`
	Error     string `json:"error"`
	Detail    string `json:"detail"`
}

func (s Sensor) run(command string, input any) (reply, error) {
	var r reply
	if s.call == nil {
		return r, problem("unavailable")
	}
	in, err := json.Marshal(input)
	if err != nil {
		return r, err
	}
	out := s.call(command, in, s.window)
	defer clear(out)
	if json.Unmarshal(out, &r) != nil {
		return r, problem("failed")
	}
	if r.Error != "" {
		return r, problem(r.Error)
	}
	return r, nil
}

func problem(code string) error {
	switch code {
	case "cancelled":
		return ErrCancelled
	case "interrupted":
		return ErrInterrupted
	case "unavailable":
		return errors.New("Touch ID is not available right now; use your master password")
	case "lockout":
		return errors.New("Touch ID is locked after too many tries; use your master password")
	case "nomatch":
		return errors.New("that fingerprint did not match; try again, or use your master password")
	case "stale":
		return vault.ErrQuickStale
	}
	return errors.New("Touch ID did not work; use your master password")
}

// Available reports whether this computer can use a fingerprint now. It is false
// when a laptop's lid is closed, for example.
func (s Sensor) Available() bool {
	_, err := s.run("status", nil)
	return err == nil
}

func (s Sensor) Create() (handle, public []byte, err error) {
	r, err := s.run("create", nil)
	return r.Key, r.PublicKey, err
}

func (s Sensor) Agree(handle, peer []byte) ([]byte, error) {
	r, err := s.run("agree", struct {
		Key  []byte `json:"key"`
		Peer []byte `json:"peer"`
		Spot *Spot  `json:"spot,omitempty"`
	}{handle, peer, s.spot})
	if err != nil {
		return nil, err
	}
	if len(r.Secret) != 32 {
		return nil, problem("failed")
	}
	return r.Secret, nil
}
