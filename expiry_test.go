package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

func variable(t *testing.T, a *API, in ItemInput) ItemView {
	t.Helper()
	in.Kind = "variable"
	if in.ID == "" {
		value := "secret-value"
		in.Password = &value
	}
	if _, err := a.Save(in); err != nil {
		t.Fatal(err)
	}
	return look(t, a, in.Name)
}

func look(t *testing.T, a *API, name string) ItemView {
	t.Helper()
	all, err := a.List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(i ItemView) bool { return i.Name == name })
	if i < 0 {
		t.Fatalf("no item %q", name)
	}
	return all[i]
}

func TestVariableExpires(t *testing.T) {
	a, o := withTasks(t)
	at := now().AddDate(0, 0, 10).Truncate(time.Second)
	variable(t, a, ItemInput{Name: "FOREVER"})
	v := variable(t, a, ItemInput{Name: "API_KEY", Project: "Billing", Env: "prod", Expires: &at, WarnDays: 2})
	if !v.Expires.Equal(at) || v.WarnDays != 2 || v.Ringing {
		t.Fatalf("%+v", v)
	}

	a.remind(at.AddDate(0, 0, -2).Add(-time.Minute))
	if len(o.text) != 0 {
		t.Fatalf("too early: %v", o.text)
	}
	for n, want := range []string{"API_KEY expires in 2 days / Billing, Prod. Expires ", "API_KEY expires tomorrow / ", "API_KEY has expired / Billing, Prod. Expired "} {
		day := at.AddDate(0, 0, n-2)
		a.remind(day)
		a.remind(day.Add(time.Hour))
		if len(o.text) != n+1 || !strings.HasPrefix(o.text[n], want) {
			t.Fatalf("day %d: %q", n, o.text)
		}
		if !look(t, a, "API_KEY").Ringing || o.now[v.ID] == "" {
			t.Fatal("the window does not show it")
		}
		if err := a.HideExpiry(v.ID); err != nil || look(t, a, "API_KEY").Ringing || len(o.now) != 0 {
			t.Fatal("it did not go away", err)
		}
	}
	a.remind(at.AddDate(0, 0, 5))
	if len(o.text) != 3 {
		t.Errorf("it goes on after it expired: %q", o.text)
	}
}

func TestRenewedVariable(t *testing.T) {
	a, o := withTasks(t)
	at := now().AddDate(0, 0, 3)
	v := variable(t, a, ItemInput{Name: "API_KEY", Expires: &at, WarnDays: 1})
	a.remind(at.AddDate(0, 0, -1))
	v = variable(t, a, ItemInput{ID: v.ID, Name: "API_TOKEN", Expires: &at, WarnDays: 1})
	if !look(t, a, "API_TOKEN").Ringing {
		t.Error("a new name took the reminder away")
	}
	later := at.AddDate(0, 1, 0)
	v = variable(t, a, ItemInput{ID: v.ID, Name: "API_TOKEN", Expires: &later, WarnDays: 1})
	if v.Ringing || len(o.now) != 0 {
		t.Error("it still reminds after it was renewed")
	}
	a.remind(at)
	if len(o.text) != 1 {
		t.Errorf("the old date still counts: %q", o.text)
	}
	variable(t, a, ItemInput{ID: v.ID, Name: "API_TOKEN"})
	a.remind(later)
	if len(o.text) != 1 {
		t.Errorf("reminded without a date: %q", o.text)
	}
	v = variable(t, a, ItemInput{ID: v.ID, Name: "API_TOKEN", Expires: &later})
	if err := a.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	a.remind(later)
	if len(o.text) != 1 {
		t.Errorf("reminded about a deleted variable: %q", o.text)
	}
}

// The name of a variable must not show while the vault is locked.
func TestLockedExpirySaysNothing(t *testing.T) {
	a, o := withTasks(t)
	at := now().AddDate(0, 0, 3)
	v := variable(t, a, ItemInput{Name: "STRIPE_KEY", Project: "Billing", Expires: &at, WarnDays: 1})
	a.remind(at.AddDate(0, 0, -1))
	a.Lock()
	if len(o.now) != 0 {
		t.Fatal("the name stayed on the screen after locking")
	}
	o.text = nil
	a.remind(at)
	if err := a.HideExpiry(v.ID); err != vault.ErrLocked {
		t.Error("answered while locked", err)
	}
	if len(o.text) != 1 || o.text[0] != "You have a variable to renew / Unlock OpsLocker to see it." || a.State().Ringing != 1 {
		t.Fatalf("%q", o.text)
	}

	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	o.text = nil
	add(t, a, "Start the VM", at, 0, 0)
	a.handOver()
	if len(o.later) != 2 { // the day before, and one for both
		t.Fatalf("%v", o.later)
	}
	for _, s := range o.text {
		if strings.Contains(s, "STRIPE") || strings.Contains(s, "Billing") || strings.Contains(s, "VM") {
			t.Errorf("macOS was told what it is about: %s", s)
		}
	}
	if !slices.Contains(o.text, "You have 2 reminders / Unlock OpsLocker to see them.") {
		t.Errorf("%q", o.text)
	}
}

// A reminder that came while the app was closed shows until it is answered, also
// after more restarts.
func TestExpiryAfterRestart(t *testing.T) {
	a, _ := withTasks(t)
	at := now().Add(1500 * time.Millisecond)
	v := variable(t, a, ItemInput{Name: "API_KEY", Expires: &at})
	restart := func() {
		t.Helper()
		a.Lock()
		a = NewAPI(a.profiles.Dir)
		if err := a.Unlock(pw); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Until(at) + 50*time.Millisecond)
	for range 2 {
		if restart(); !look(t, a, "API_KEY").Ringing {
			t.Fatal("missed")
		}
	}
	if err := a.HideExpiry(v.ID); err != nil {
		t.Fatal(err)
	}
	if restart(); look(t, a, "API_KEY").Ringing {
		t.Error("it came back after it was answered")
	}
}

func TestOnlyVariablesExpire(t *testing.T) {
	a := open(t)
	at := now().AddDate(0, 0, 3)
	it, err := a.Save(ItemInput{Kind: "login", Name: "Grafana", URL: "grafana.example.com", Expires: &at})
	if err != nil || !it.Expires.IsZero() {
		t.Errorf("%+v %v", it, err)
	}
}
