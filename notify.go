package main

import "time"

// notifier shows messages outside the window. All of it is best effort: the
// window shows the same reminders.
type notifier interface {
	// Show replaces the message with the same ID. A time shows it then, even when
	// the app is closed. Only macOS can do that.
	Show(id, title, body string, at time.Time)
	Remove(ids ...string)
	Allowed() bool
	Ask() bool // shows the system's question the first time
	CanWait() bool
}

type silent struct{}

func (silent) Show(string, string, string, time.Time) {}
func (silent) Remove(...string)                       {}
func (silent) Allowed() bool                          { return false }
func (silent) Ask() bool                              { return false }
func (silent) CanWait() bool                          { return false }
