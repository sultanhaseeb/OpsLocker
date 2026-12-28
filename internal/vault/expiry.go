package vault

import (
	"errors"
	"time"
)

// Expiry is when the value of a variable stops working, with a reminder on each of
// the last days.
type Expiry struct {
	At   time.Time `json:"at"`
	Days int       `json:"days"` // from the first reminder to At
	Seen time.Time `json:"seen"` // the user has answered the reminders up to here
}

const maxExpiryDays = 90

func (e *Expiry) check() error {
	switch {
	case e.At.Year() < 2000 || e.At.Year() > 9999:
		return errors.New("choose the date and time when it expires")
	case e.Days < 0 || e.Days > maxExpiryDays:
		return errors.New("the first reminder can be up to 90 days before")
	}
	return nil
}

// Same says whether both have the same date and reminders. Either can be nil.
func (e *Expiry) Same(o *Expiry) bool {
	if e == nil || o == nil {
		return e == o
	}
	return e.At.Equal(o.At) && e.Days == o.Days
}

// Next is the first reminder after a moment, or zero when there are no more. They
// come once a day, at the time of day when the value expires, and the last one is
// when it does.
func (e *Expiry) Next(after time.Time) time.Time {
	for day := e.Days; day >= 0; day-- {
		if at := e.At.Local().AddDate(0, 0, -day); at.After(after) {
			return at
		}
	}
	return time.Time{}
}

// Waiting says whether a reminder has come that the user has not answered.
func (e *Expiry) Waiting(now time.Time) bool {
	next := e.Next(e.Seen)
	return !next.IsZero() && !next.After(now)
}

// SeeExpiry answers the reminders of an item that have come so far.
func (v *Vault) SeeExpiry(id string) error {
	return v.change(func(b *body) error {
		for i := range b.Items {
			if b.Items[i].ID == id && b.Items[i].Expiry != nil {
				e := *b.Items[i].Expiry // the copy that is open now stays as it is
				e.Seen = time.Now().UTC()
				b.Items[i].Expiry = &e
				return nil
			}
		}
		return ErrNotFound
	})
}
