package vault

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"strings"
)

// A recovery key opens the vault when the master password is forgotten. It is a
// random code that the user keeps outside the computer.
//
// The code gives an X25519 key pair. The vault keeps only the public half, inside the
// encrypted body, and every save wraps the data key for it. So the code keeps working
// after the master password changes, and nothing in the vault tells what the code is.

const recoverySize = 20 // bytes, which is 32 characters; no need for a slow KDF

var (
	ErrNoRecovery    = errors.New("this profile has no recovery key")
	ErrRecoveryTypo  = errors.New("a recovery key has 32 letters and digits; check what you typed")
	ErrWrongRecovery = errors.New("that is not the recovery key of this profile, or the vault file is damaged")
)

// recoveryCode has no I, L, O or U, which are easy to misread.
var recoveryCode = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

var misread = strings.NewReplacer("O", "0", "I", "1", "L", "1", "-", "", " ", "", "\t", "", "\n", "", "\r", "")

// NewRecoveryCode makes a code. It opens nothing until SetRecovery gets it.
func NewRecoveryCode() string {
	raw := randomBytes(recoverySize)
	defer wipe(raw)
	s := recoveryCode.EncodeToString(raw)
	var groups []string
	for ; s != ""; s = s[4:] {
		groups = append(groups, s[:4])
	}
	return strings.Join(groups, "-")
}

func recoveryPair(code string) (*ecdh.PrivateKey, error) {
	s := misread.Replace(strings.ToUpper(code))
	if len(s) != recoveryCode.EncodedLen(recoverySize) { // the decoder lets one more pass
		return nil, ErrRecoveryTypo
	}
	raw, err := recoveryCode.DecodeString(s)
	defer wipe(raw)
	if err != nil {
		return nil, ErrRecoveryTypo
	}
	seed, err := hkdf.Key(sha256.New, raw, nil, "opslocker/v1/recovery-pair", keySize)
	if err != nil {
		return nil, err
	}
	defer wipe(seed)
	return ecdh.X25519().NewPrivateKey(seed)
}

// recovery is the data key, wrapped for the public half of a recovery key.
type recovery struct {
	Peer []byte `json:"peer"`
	Key  sealed `json:"key"`
}

func recoveryKey(secret, public, peer []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, append(bytes.Clone(public), peer...), "opslocker/v1/recovery", keySize)
}

func recoveryAAD(p kdfParams) []byte {
	return append([]byte("opslocker/v1/recovery|"), p.Salt...)
}

func wrapRecovery(public, dataKey []byte, p kdfParams) (*recovery, error) {
	pub, err := ecdh.X25519().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	once, err := ecdh.X25519().GenerateKey(rand.Reader) // used here and then forgotten
	if err != nil {
		return nil, err
	}
	secret, err := once.ECDH(pub)
	if err != nil {
		return nil, err
	}
	defer wipe(secret)
	r := &recovery{Peer: once.PublicKey().Bytes()}
	kek, err := recoveryKey(secret, public, r.Peer)
	if err != nil {
		return nil, err
	}
	defer wipe(kek)
	r.Key, err = seal(kek, dataKey, recoveryAAD(p))
	return r, err
}

func (r *recovery) open(pair *ecdh.PrivateKey, p kdfParams) ([]byte, error) {
	peer, err := ecdh.X25519().NewPublicKey(r.Peer)
	if err != nil {
		return nil, err
	}
	secret, err := pair.ECDH(peer)
	if err != nil {
		return nil, err
	}
	defer wipe(secret)
	kek, err := recoveryKey(secret, pair.PublicKey().Bytes(), r.Peer)
	if err != nil {
		return nil, err
	}
	defer wipe(kek)
	return r.Key.open(kek, recoveryAAD(p))
}

// HasRecovery also works while the vault is locked.
func (v *Vault) HasRecovery() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body != nil {
		return v.body.Recovery != nil
	}
	f, err := v.read()
	return err == nil && f.Recovery != nil
}

// SetRecovery makes code the recovery key, in place of the one before. It also
// replaces the data key, so the one before opens nothing that is saved from now on.
func (v *Vault) SetRecovery(password, code string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.checkPassword(password); err != nil {
		return err
	}
	pair, err := recoveryPair(code)
	if err != nil {
		return err
	}
	nb := v.body.clone()
	nb.Recovery = pair.PublicKey().Bytes()
	return v.rekey(password, nb)
}

// Recover opens the vault with its recovery key and gives it a new master password.
// The recovery key stays the same.
func (v *Vault) Recover(code, next string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := checkNewPassword(next); err != nil {
		return err
	}
	pair, err := recoveryPair(code)
	if err != nil {
		return err
	}
	f, err := v.read()
	if err != nil {
		return err
	}
	if f.Recovery == nil {
		return ErrNoRecovery
	}
	dataKey, err := f.Recovery.open(pair, f.KDF)
	if err != nil {
		return ErrWrongRecovery
	}
	b, err := openBody(f, dataKey)
	if err != nil {
		wipe(dataKey)
		return ErrWrongRecovery
	}
	if err := v.unlockWith(f, dataKey, b); err != nil {
		return err
	}
	if err := v.rekey(next, b.clone()); err != nil {
		v.lock() // the old password is still the one that counts
		return err
	}
	return nil
}
