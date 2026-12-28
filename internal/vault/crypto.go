// Package vault stores items in one encrypted file.
//
// Layout: the master password goes through Argon2id to give a key that only
// unwraps a random data key. The data key encrypts the body. Passwords and
// private keys are sealed a second time inside the body, so an unlocked vault
// does not keep them in memory as plain text until one is used.
package vault

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	formatName    = "opslocker-vault"
	formatVersion = 2 // the newest that this version reads; see write
	keySize       = chacha20poly1305.KeySize
	saltSize      = 32
)

// Errors that the app shows to the user as they are.
var (
	ErrWrongPassword = errors.New("wrong master password, or the vault file is damaged")
	ErrNotAVault     = errors.New("this file is not an OpsLocker vault")
	ErrTooNew        = errors.New("this vault was made by a newer version of OpsLocker")
)

// kdfParams are saved in the file so that they can be raised later.
type kdfParams struct {
	Name    string `json:"name"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memoryKiB"`
	Threads uint8  `json:"threads"`
	Salt    []byte `json:"salt"`
}

// defaultKDF costs roughly half a second and 256 MiB for each guess.
var defaultKDF = kdfParams{Name: "argon2id", Time: 3, Memory: 256 * 1024, Threads: 4}

func newKDF() kdfParams {
	p := defaultKDF
	p.Salt = randomBytes(saltSize)
	return p
}

// check rejects values that are weak, or that would exhaust memory.
func (p kdfParams) check() error {
	if p.Name != "argon2id" || len(p.Salt) < 16 || len(p.Salt) > 64 ||
		p.Time < 1 || p.Time > 32 ||
		p.Memory < 19*1024 || p.Memory > 2*1024*1024 ||
		p.Threads < 1 || p.Threads > 64 {
		return ErrNotAVault
	}
	return nil
}

func (p kdfParams) derive(password string) []byte {
	pw := []byte(password)
	defer wipe(pw)
	return argon2.IDKey(pw, p.Salt, p.Time, p.Memory, p.Threads, keySize)
}

// aad ties the wrapped key to the exact settings, so they cannot be edited.
func (p kdfParams) aad() []byte {
	return fmt.Appendf(nil, "opslocker/v1/key|%s|%d|%d|%d|%s", p.Name, p.Time, p.Memory, p.Threads,
		base64.StdEncoding.EncodeToString(p.Salt))
}

// sealed is one XChaCha20-Poly1305 message. The 24-byte random nonce is safe
// to pick at random for every write.
type sealed struct {
	Nonce []byte `json:"nonce"`
	Data  []byte `json:"data"`
}

func seal(key, plain, aad []byte) (sealed, error) {
	a, err := chacha20poly1305.NewX(key)
	if err != nil {
		return sealed{}, err
	}
	n := randomBytes(a.NonceSize())
	return sealed{Nonce: n, Data: a.Seal(nil, n, plain, aad)}, nil
}

func (s sealed) open(key, aad []byte) ([]byte, error) {
	a, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	if len(s.Nonce) != a.NonceSize() {
		return nil, errors.New("bad nonce")
	}
	return a.Open(nil, s.Nonce, s.Data, aad)
}

type file struct {
	Format  string    `json:"format"`
	Version int       `json:"version"`
	KDF     kdfParams `json:"kdf"`
	Key     sealed    `json:"key"`
	Body    sealed    `json:"body"`

	Recovery *recovery `json:"recovery,omitempty"`
}

func parseFile(b []byte) (*file, error) {
	var f file
	if err := json.Unmarshal(b, &f); err != nil || f.Format != formatName {
		return nil, ErrNotAVault
	}
	if f.Version > formatVersion {
		return nil, ErrTooNew
	}
	if f.Version < 1 {
		return nil, ErrNotAVault
	}
	return &f, f.KDF.check()
}

func bodyAAD(p kdfParams) []byte {
	return append([]byte("opslocker/v1/body|"), p.Salt...)
}

// secretKey is a separate key for the second layer around each secret.
func secretKey(dataKey []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, dataKey, nil, "opslocker/v1/secret", keySize)
}

func secretAAD(itemID, field string) []byte { return []byte(itemID + "/" + field) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never returns an error since Go 1.24; it stops the program instead
	return b
}

func wipe(b []byte) { clear(b) }
