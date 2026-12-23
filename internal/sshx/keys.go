// Package sshx opens SSH terminals with credentials that stay in memory.
package sshx

import (
	"bytes"
	"errors"

	"golang.org/x/crypto/ssh"
)

// KeyInfo describes a private key without revealing it.
type KeyInfo struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Encrypted   bool   `json:"encrypted"` // the file has its own passphrase
}

var (
	ErrNeedPassphrase = errors.New("this key has a passphrase; enter it to continue")
	ErrBadPassphrase  = errors.New("that passphrase does not open this key")
)

// Inspect checks a private key. An encrypted key with no passphrase gives
// Encrypted set, and a type and fingerprint only when the file shows them.
func Inspect(pem, passphrase []byte) (KeyInfo, error) {
	s, err := parse(pem, passphrase)
	if err == nil {
		return info(s.PublicKey(), len(passphrase) > 0), nil
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		k := KeyInfo{Encrypted: true}
		if missing.PublicKey != nil {
			k = info(missing.PublicKey, true)
		}
		return k, nil
	}
	return KeyInfo{}, err
}

func info(k ssh.PublicKey, encrypted bool) KeyInfo {
	return KeyInfo{Type: k.Type(), Fingerprint: ssh.FingerprintSHA256(k), Encrypted: encrypted}
}

func parse(pem, passphrase []byte) (ssh.Signer, error) {
	pem = bytes.TrimSpace(pem)
	if len(passphrase) > 0 {
		s, err := ssh.ParsePrivateKeyWithPassphrase(pem, passphrase)
		if err == nil {
			return s, nil
		}
		// A passphrase saved for a key that has none is harmless.
		if s, plainErr := ssh.ParsePrivateKey(pem); plainErr == nil {
			return s, nil
		}
		return nil, ErrBadPassphrase
	}
	s, err := ssh.ParsePrivateKey(pem)
	if err == nil {
		return s, nil
	}
	var missing *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &missing):
		return nil, err
	case bytes.HasPrefix(pem, []byte("PuTTY-User-Key-File")):
		return nil, errors.New("this is a PuTTY key; in PuTTYgen, export it as an OpenSSH key first")
	case bytes.HasPrefix(pem, []byte("ssh-")), bytes.HasPrefix(pem, []byte("ecdsa-")):
		return nil, errors.New("this is a public key; choose the private key file instead")
	case bytes.Contains(pem, []byte("BEGIN CERTIFICATE")):
		return nil, errors.New("this is a certificate, not a private key")
	}
	return nil, errors.New("this file is not a private key that OpsLocker can read")
}
