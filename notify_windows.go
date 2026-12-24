package main

import "time"

// taskbar flashes the button in the taskbar. Messages from Windows itself would
// need one more library, and the window shows the reminders anyway.
type taskbar struct {
	silent
	flash func()
}

func newNotifier(_, flash func()) notifier { return taskbar{flash: flash} }

func (t taskbar) Show(string, string, string, time.Time) { t.flash() }
