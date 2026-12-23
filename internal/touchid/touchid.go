// Package touchid asks a Mac's Secure Enclave to guard a key with a fingerprint.
//
// Only Apple's Swift library offers this to apps without a paid Apple account,
// so the work is in a small helper program inside the app: see helper.swift.
package touchid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// ErrCancelled means that the user chose to type the password instead.
var ErrCancelled = errors.New("cancelled")

const (
	quickTimeout = 5 * time.Second
	touchTimeout = 90 * time.Second
)

// Helper runs the helper program at Path. It implements vault.Chip.
type Helper struct{ Path string }

type reply struct {
	Key       []byte `json:"key"`
	PublicKey []byte `json:"publicKey"`
	Secret    []byte `json:"secret"`
	Error     string `json:"error"`
	Detail    string `json:"detail"`
}

func (h Helper) run(timeout time.Duration, command string, input any) (reply, error) {
	var r reply
	if h.Path == "" {
		return r, problem("unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.Path, command)
	if input != nil {
		in, err := json.Marshal(input)
		if err != nil {
			return r, err
		}
		cmd.Stdin = bytes.NewReader(in)
	}
	out, err := cmd.Output()
	defer clear(out)
	if ctx.Err() != nil {
		return r, ErrCancelled
	}
	if json.Unmarshal(out, &r) != nil {
		return r, problem("failed")
	}
	if r.Error != "" {
		return r, problem(r.Error)
	}
	return r, err
}

func problem(code string) error {
	switch code {
	case "cancelled":
		return ErrCancelled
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
func (h Helper) Available() bool {
	if h.Path == "" {
		return false
	}
	_, err := h.run(quickTimeout, "status", nil)
	return err == nil
}

func (h Helper) Create() (handle, public []byte, err error) {
	r, err := h.run(quickTimeout, "create", nil)
	return r.Key, r.PublicKey, err
}

func (h Helper) Agree(handle, peer []byte) ([]byte, error) {
	r, err := h.run(touchTimeout, "agree", struct {
		Key  []byte `json:"key"`
		Peer []byte `json:"peer"`
	}{handle, peer})
	if err != nil {
		return nil, err
	}
	if len(r.Secret) != 32 {
		return nil, problem("failed")
	}
	return r.Secret, nil
}
