package vault

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Env is a label that the user gives to items, such as Prod. Items keep its ID,
// so it can be renamed.
type Env struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"` // one of envColors
	Ask   bool   `json:"ask"`   // before connecting, when Prefs.Confirm is on
}

const (
	maxEnvs    = 30
	maxEnvName = 24
)

var (
	envColors = []string{"red", "amber", "green", "blue", "purple", "grey"}

	// A new vault starts with one, and the user adds the others.
	firstEnvs = []Env{{"prod", "Prod", "red", true}}
	// Vaults from before environments could be changed had these three.
	oldEnvs = []Env{{"prod", "Prod", "red", true}, {"staging", "Staging", "amber", false}, {"dev", "Dev", "blue", false}}
)

// CleanName trims a name that the user typed and checks that it can be shown.
func CleanName(name string, longest int) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", errors.New("give it a name")
	case utf8.RuneCountInString(name) > longest:
		return "", errors.New("use a shorter name")
	case !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "", errors.New("use only letters, numbers and symbols in the name")
	}
	return name, nil
}

func (b *body) env(id string) int {
	return slices.IndexFunc(b.Envs, func(e Env) bool { return e.ID == id })
}

func (v *Vault) Envs() []Env {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return []Env{}
	}
	return slices.Clone(v.body.Envs)
}

// SaveEnv adds the environment, or changes it when it has an ID.
func (v *Vault) SaveEnv(e Env) (Env, error) {
	var err error
	if e.Name, err = CleanName(e.Name, maxEnvName); err != nil {
		return Env{}, err
	}
	if !slices.Contains(envColors, e.Color) {
		return Env{}, errors.New("choose a colour from the list")
	}
	err = v.change(func(b *body) error {
		for _, x := range b.Envs {
			if x.ID != e.ID && strings.EqualFold(x.Name, e.Name) {
				return errors.New("there is already an environment with that name")
			}
		}
		if e.ID == "" {
			if len(b.Envs) >= maxEnvs {
				return errors.New("that is the most environments a profile can have")
			}
			e.ID = hex.EncodeToString(randomBytes(8))
			b.Envs = append(b.Envs, e)
			return nil
		}
		i := b.env(e.ID)
		if i < 0 {
			return errNoEnv
		}
		b.Envs[i] = e
		return nil
	})
	return e, err
}

var errNoEnv = errors.New("that environment no longer exists")

// DeleteEnv removes the environment. Its items stay, without one.
func (v *Vault) DeleteEnv(id string) error {
	return v.change(func(b *body) error {
		i := b.env(id)
		if i < 0 {
			return errNoEnv
		}
		b.Envs = slices.Delete(b.Envs, i, i+1)
		for i := range b.Items {
			if b.Items[i].Env == id {
				b.Items[i].Env = ""
			}
		}
		return nil
	})
}
