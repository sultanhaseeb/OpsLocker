package main

import (
	"testing"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

func TestVariables(t *testing.T) {
	a := open(t)
	value := "line one\nline two "
	it, err := a.Save(ItemInput{Kind: "variable", Name: "TLS_CERT", Username: "x", Password: &value})
	if err != nil || it.Username != "" || !it.HasPassword {
		t.Fatalf("%+v %v", it, err)
	}
	if got, err := a.Reveal(it.ID); err != nil || got != value {
		t.Fatalf("%q %v", got, err)
	}
	in := ItemInput{ID: it.ID, Kind: "variable", Name: "TLS_CERTIFICATE"}
	if _, err := a.Save(in); err != nil {
		t.Fatal(err) // the value stays
	}
	empty := ""
	in.Password = &empty
	if _, err := a.Save(in); err == nil {
		t.Error("removed the value of a variable")
	}
	for _, p := range []*string{nil, &empty} {
		if _, err := a.Save(ItemInput{Kind: "variable", Name: "X", Password: p}); err == nil {
			t.Error("saved a variable without a value")
		}
	}
	if got, err := a.Reveal(it.ID); err != nil || got != value {
		t.Fatalf("the value changed to %q %v", got, err)
	}

	// Its value asks like a password does.
	p := a.vault().Prefs()
	p.Confirm = vault.ConfirmOn
	if err := a.SetPrefs(p); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Reveal(it.ID); err != errConfirm {
		t.Errorf("shown without asking: %v", err)
	}
	if err := a.CopyPassword(it.ID); err != errConfirm {
		t.Errorf("copied without asking: %v", err)
	}
}
