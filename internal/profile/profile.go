// Package profile keeps several vaults side by side, such as Work and Personal.
// Each one has its own folder, master password and backups.
//
// The names are not encrypted, because the lock screen shows them.
package profile

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

const (
	// main is the profile whose vault is directly in the data folder, where
	// OpsLocker kept its only vault before there were profiles.
	main     = "main"
	folder   = "profiles"
	infoFile = "profile.json"
	maxName  = 40
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

type Profile struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	openedAt time.Time
}

type info struct {
	Name     string    `json:"name"`
	OpenedAt time.Time `json:"openedAt,omitzero"`
}

// Store is the data folder.
type Store struct{ Dir string }

func (s Store) path(id string) string {
	if id == main || id == "" {
		return s.Dir
	}
	return filepath.Join(s.Dir, folder, id)
}

// Vault returns the vault of a profile. The ID has to come from List.
func (s Store) Vault(id string) *vault.Vault { return vault.New(s.path(id)) }

// List returns the profiles that have a vault, by name.
func (s Store) List() []Profile {
	ids := []string{main}
	dirs, _ := os.ReadDir(filepath.Join(s.Dir, folder))
	for _, d := range dirs {
		if d.IsDir() && idPattern.MatchString(d.Name()) {
			ids = append(ids, d.Name())
		}
	}
	out := []Profile{}
	for _, id := range ids {
		if !s.Vault(id).Exists() {
			continue
		}
		in := s.read(id)
		if in.Name == "" {
			in.Name = "Personal"
			if id != main {
				in.Name = "Profile " + id[:4]
			}
		}
		out = append(out, Profile{id, in.Name, in.OpenedAt})
	}
	slices.SortFunc(out, func(a, b Profile) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// Last returns the ID of the profile that was opened last, or "" without any.
func (s Store) Last() string {
	all := s.List()
	if len(all) == 0 {
		return ""
	}
	return slices.MaxFunc(all, func(a, b Profile) int { return a.openedAt.Compare(b.openedAt) }).ID
}

func (s Store) read(id string) (in info) {
	if raw, err := os.ReadFile(filepath.Join(s.path(id), infoFile)); err == nil {
		_ = json.Unmarshal(raw, &in) // without a name, List makes one up
	}
	return in
}

func (s Store) write(id string, in info) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return vault.WriteAtomic(filepath.Join(s.path(id), infoFile), raw)
}

// Opened remembers that this profile was opened now.
func (s Store) Opened(id string) error {
	in := s.read(id)
	in.OpenedAt = time.Now().UTC()
	return s.write(id, in)
}

func (s Store) checkName(id, name string) (string, error) {
	name, err := vault.CleanName(name, maxName)
	if err != nil {
		return "", err
	}
	for _, p := range s.List() {
		if p.ID != id && strings.EqualFold(p.Name, name) {
			return "", errors.New("there is already a profile with that name")
		}
	}
	return name, nil
}

func (s Store) Rename(id, name string) error {
	name, err := s.checkName(id, name)
	if err != nil {
		return err
	}
	in := s.read(id)
	in.Name = name
	return s.write(id, in)
}

// Add makes a profile. fill has to put a vault in it.
func (s Store) Add(name string, fill func(*vault.Vault) error) (string, *vault.Vault, error) {
	name, err := s.checkName("", name)
	if err != nil {
		return "", nil, err
	}
	id := main
	if s.Vault(main).Exists() {
		b := make([]byte, 8)
		_, _ = rand.Read(b) // never fails
		id = hex.EncodeToString(b)
	}
	v := s.Vault(id)
	if err := fill(v); err != nil {
		return "", nil, err
	}
	return id, v, s.write(id, info{Name: name})
}

// Delete removes a profile with its vault and the backups beside it.
func (s Store) Delete(id string) error {
	if err := s.Vault(id).Destroy(); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.path(id), infoFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if id != main {
		_ = os.Remove(s.path(id)) // only when it is empty, so nothing else is lost
	}
	return nil
}
