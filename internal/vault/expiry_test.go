package vault

import (
	"testing"
	"time"
)

func TestExpiryReminders(t *testing.T) {
	at := time.Date(2027, 3, 30, 9, 0, 0, 0, time.Local) // clocks change near here in some places
	e := &Expiry{At: at.UTC(), Days: 3}
	var got []time.Time
	for next := e.Next(at.AddDate(0, 0, -30)); !next.IsZero(); next = e.Next(next) {
		got = append(got, next)
	}
	if len(got) != 4 {
		t.Fatalf("%d reminders: %v", len(got), got)
	}
	for n, g := range got {
		if want := at.AddDate(0, 0, n-3); !g.Equal(want) || g.Local().Hour() != 9 {
			t.Errorf("reminder %d is at %v, not %v", n, g, want)
		}
	}
	e.Seen = at.AddDate(0, 0, -2)
	if e.Waiting(at.AddDate(0, 0, -2).Add(time.Hour)) || !e.Waiting(at.AddDate(0, 0, -1)) {
		t.Error("the wrong reminders wait for an answer")
	}
}

func TestExpirySaved(t *testing.T) {
	v := New(t.TempDir())
	if err := v.Create(pw); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(10 * 24 * time.Hour)
	save := func(it Item, e *Expiry) Item {
		t.Helper()
		it.Expiry = e
		out, err := v.Save(it, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	it := save(Item{Kind: "variable", Name: "API_KEY"}, &Expiry{At: at, Days: 2})
	seen := it.Expiry.Seen
	if seen.IsZero() {
		t.Fatal("reminders from before it was saved would show")
	}
	if it = save(it, &Expiry{At: at, Days: 2}); !it.Expiry.Seen.Equal(seen) {
		t.Error("the reminders started again though nothing about them changed")
	}
	if err := v.SeeExpiry(it.ID); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.SeeExpiry(it.ID); err != ErrLocked {
		t.Error("changed while locked", err)
	}
	if err := v.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if it, _ = v.Item(it.ID); it.Expiry == nil || !it.Expiry.At.Equal(at) || it.Expiry.Days != 2 || !it.Expiry.Seen.After(seen) {
		t.Fatalf("%+v", it.Expiry)
	}
	if it = save(it, nil); it.Expiry != nil || v.SeeExpiry(it.ID) != ErrNotFound {
		t.Error("the date was not removed")
	}
	for _, e := range []Expiry{{}, {At: at, Days: -1}, {At: at, Days: 91}} {
		if _, err := v.Save(Item{Kind: "variable", Name: "X", Expiry: &e}, nil); err == nil {
			t.Errorf("saved %+v", e)
		}
	}
}
