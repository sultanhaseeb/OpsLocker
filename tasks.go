package main

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// reminders keeps the times of the tasks, and of the variables that expire, in
// memory, so that they still work while the vault is locked. It never holds what a
// task says or what a variable is called.
type reminders struct {
	mu    sync.Mutex
	plans map[string][]plan // by profile
	out   notifier
}

type plan struct {
	id      string
	expiry  bool                            // a variable, and not a task
	next    func(after time.Time) time.Time // zero when there are no more
	last    time.Time                       // reminders up to here are over
	ringing bool                            // shown in the window until the user answers
}

// plansOf makes the plans of an open vault, as they are when it has just been opened.
func plansOf(tasks []vault.Task, items []vault.Item, now time.Time) []plan {
	var plans []plan
	for _, t := range tasks {
		if !t.Done() {
			t.Title, t.Note = "", ""
			plans = append(plans, plan{t.ID, false, t.Next, now, t.Active(now)})
		}
	}
	for _, i := range items {
		if i.Expiry != nil {
			plans = append(plans, plan{i.ID, true, i.Expiry.Next, now, i.Expiry.Waiting(now)})
		}
	}
	return plans
}

func newReminders() *reminders { return &reminders{plans: map[string][]plan{}, out: silent{}} }

const (
	// macOS holds at most 64 messages for an app that is closed.
	maxWaiting    = 48
	maxWaitingFor = 12 // for one task, so that one that repeats leaves room
)

// waitingID names a message that macOS shows while the app is closed.
func waitingID(profile string, n int) string { return fmt.Sprintf("later-%s-%d", profile, n) }

func waitingIDs(profile string) []string {
	ids := make([]string, maxWaiting)
	for n := range ids {
		ids[n] = waitingID(profile, n)
	}
	return ids
}

// set takes over the plans of an open vault. One that is new here, or that the user
// has just changed, starts from now.
func (r *reminders) set(profile string, plans []plan, changed string, opening bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.plans[profile]
	for n := range plans {
		p := &plans[n]
		p.ringing = p.ringing && opening
		if i := slices.IndexFunc(old, func(o plan) bool { return o.id == p.id }); i >= 0 && p.id != changed {
			p.last, p.ringing = old[i].last, old[i].ringing
		}
	}
	r.plans[profile] = plans
}

func (r *reminders) drop(profile string) {
	r.mu.Lock()
	delete(r.plans, profile)
	r.mu.Unlock()
}

// fire returns the plans whose reminder has come, by profile. After a computer has
// slept, each one gets one reminder and not all that it missed.
func (r *reminders) fire(now time.Time) map[string][]plan {
	r.mu.Lock()
	defer r.mu.Unlock()
	fired := map[string][]plan{}
	for profile, plans := range r.plans {
		for i := range plans {
			p := &plans[i]
			if p.last.After(now) {
				p.last = now // the clock was set back
			}
			if next := p.next(p.last); !next.IsZero() && !next.After(now) {
				p.last, p.ringing = now, true
				fired[profile] = append(fired[profile], *p)
			}
		}
	}
	return fired
}

func (r *reminders) ringing(profile string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := []string{}
	for _, p := range r.plans[profile] {
		if p.ringing {
			ids = append(ids, p.id)
		}
	}
	return ids
}

func (r *reminders) quiet(profile, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.plans[profile] {
		if r.plans[profile][i].id == id {
			r.plans[profile][i].ringing = false
		}
	}
}

// later is a reminder that macOS shows while the app is closed.
type later struct {
	at    time.Time
	plans []plan // what it is about
}

// upcoming is what to remind about in a profile if the app is closed now.
func (r *reminders) upcoming(profile string, now time.Time) []later {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []later
	for _, p := range r.plans[profile] {
		at := now
		for range maxWaitingFor {
			if at = p.next(at); at.IsZero() {
				break
			}
			if i := slices.IndexFunc(all, func(l later) bool { return l.at.Equal(at) }); i >= 0 {
				all[i].plans = append(all[i].plans, p)
			} else {
				all = append(all, later{at, []plan{p}})
			}
		}
	}
	slices.SortFunc(all, func(a, b later) int { return a.at.Compare(b.at) })
	return all[:min(len(all), maxWaiting)]
}

func (r *reminders) profiles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for id := range r.plans {
		ids = append(ids, id)
	}
	return ids
}

// loadReminders reads the tasks and variables again after the vault was opened or one
// of them changed.
func (a *API) loadReminders(p *opened, changed string, opening bool) {
	tasks, err := p.vault.Tasks()
	if err != nil {
		return // it was locked in the meantime
	}
	items, err := p.vault.Items()
	if err != nil {
		return
	}
	a.reminders.set(p.id, plansOf(tasks, items, now()), changed, opening)
	if opening {
		a.reminders.out.Remove(waitingIDs(p.id)...) // the app takes over from macOS
		a.reminders.out.Remove(lockedID(p.id))
	}
	if changed != "" {
		a.reminders.out.Remove(changed)
	}
}

func lockedID(profile string) string { return "locked-" + profile }

// remind shows the reminders whose time has come. Only an open vault can say what
// they are about.
func (a *API) remind(now time.Time) {
	fired := a.reminders.fire(now)
	if len(fired) == 0 {
		return
	}
	cur := a.current.Load()
	for profile, plans := range fired {
		tasks, err := cur.vault.Tasks()
		items, err2 := cur.vault.Items()
		if profile != cur.id || err != nil || err2 != nil {
			title, body := a.lockedText(profile, plans)
			a.reminders.out.Show(lockedID(profile), title, body, time.Time{})
			continue
		}
		due := func(id string) bool { return slices.ContainsFunc(plans, func(p plan) bool { return p.id == id }) }
		for _, t := range tasks {
			if due(t.ID) {
				a.reminders.out.Show(t.ID, t.Title, dueText(t.Due, now), time.Time{})
			}
		}
		for _, i := range items {
			if due(i.ID) && i.Expiry != nil {
				title, body := expiryText(i, cur.vault.Envs(), now)
				a.reminders.out.Show(i.ID, title, body, time.Time{})
			}
		}
	}
	a.remindersChanged()
}

func (a *API) lockedText(profile string, plans []plan) (title, body string) {
	n, expiring := len(plans), 0
	for _, p := range plans {
		if p.expiry {
			expiring++
		}
	}
	switch {
	case expiring == 0 && n == 1:
		title = "You have a task to do"
	case expiring == 0:
		title = fmt.Sprintf("You have %d tasks to do", n)
	case expiring == n && n == 1:
		title = "You have a variable to renew"
	case expiring == n:
		title = fmt.Sprintf("You have %d variables to renew", n)
	default:
		title = fmt.Sprintf("You have %d reminders", n)
	}
	see := "it"
	if n > 1 {
		see = "them"
	}
	all := a.profiles.List()
	for _, p := range all {
		if p.ID == profile && len(all) > 1 {
			return title, fmt.Sprintf("Unlock %s in OpsLocker to see %s.", p.Name, see)
		}
	}
	return title, "Unlock OpsLocker to see " + see + "."
}

// clock is a time of day, with the date when that is not today.
func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("Mon 2 Jan") + " at " + t.Format("15:04")
}

func dueText(due, now time.Time) string {
	at := clock(due, now)
	if due.After(now) {
		return "Due " + at
	}
	return "Was due " + at
}

// expiryText names the variable, and where it belongs because the same name is often
// used in several places.
func expiryText(i vault.Item, envs []vault.Env, now time.Time) (title, body string) {
	body = "Expires "
	switch at := i.Expiry.At; {
	case !at.After(now):
		title, body = "has expired", "Expired "
	case daysTo(at, now) == 0:
		title = "expires today"
	case daysTo(at, now) == 1:
		title = "expires tomorrow"
	default:
		title = fmt.Sprintf("expires in %d days", daysTo(at, now))
	}
	body += clock(i.Expiry.At, now)
	place := i.Project
	if n := slices.IndexFunc(envs, func(e vault.Env) bool { return e.ID == i.Env }); n >= 0 {
		if place != "" {
			place += ", "
		}
		place += envs[n].Name
	}
	if place != "" {
		body = place + ". " + body
	}
	return i.Name + " " + title, body
}

// daysTo counts midnights, so tomorrow is 1 at any time today.
func daysTo(t, now time.Time) int {
	day := func(t time.Time) time.Time {
		y, m, d := t.Local().Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return int(day(t).Sub(day(now)) / (24 * time.Hour))
}

// hideReminders takes away the messages that say what they are about.
func (a *API) hideReminders(p *opened) { a.reminders.out.Remove(a.reminders.ringing(p.id)...) }

// handOver leaves the next reminders with macOS when the app closes.
func (a *API) handOver() {
	if !a.reminders.out.CanWait() || !a.reminders.out.Allowed() {
		return
	}
	for _, profile := range a.reminders.profiles() {
		a.reminders.out.Remove(waitingIDs(profile)...)
		for n, l := range a.reminders.upcoming(profile, now()) {
			title, body := a.lockedText(profile, l.plans)
			a.reminders.out.Show(waitingID(profile, n), title, body, l.at)
		}
	}
}

func (a *API) dropReminders(profile string) {
	a.reminders.drop(profile)
	a.reminders.out.Remove(append(waitingIDs(profile), lockedID(profile))...)
}

func (a *API) remindersChanged() {
	if a.app != nil {
		a.app.Event.Emit("tasks")
	}
}

// TaskView is a task and whether the window should show its reminder now.
type TaskView struct {
	vault.Task
	Ringing bool `json:"ringing"`
}

func (a *API) Tasks() ([]TaskView, error) {
	p := a.current.Load()
	tasks, err := p.vault.Tasks()
	ringing := a.reminders.ringing(p.id)
	out := make([]TaskView, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, TaskView{t, slices.Contains(ringing, t.ID)})
	}
	return out, err
}

func (a *API) SaveTask(t vault.Task) error {
	p := a.current.Load()
	saved, err := p.vault.SaveTask(t)
	if err == nil {
		a.loadReminders(p, saved.ID, false)
	}
	return err
}

func (a *API) FinishTask(id string, done bool) error {
	p := a.current.Load()
	err := p.vault.FinishTask(id, done)
	if err == nil {
		a.loadReminders(p, id, false)
	}
	return err
}

// SnoozeTask puts the reminders off for some minutes.
func (a *API) SnoozeTask(id string, minutes int) error {
	p := a.current.Load()
	err := p.vault.SnoozeTask(id, minutes)
	if err == nil {
		a.loadReminders(p, id, false)
	}
	return err
}

func (a *API) DeleteTask(id string) error {
	p := a.current.Load()
	err := p.vault.DeleteTask(id)
	if err == nil {
		a.loadReminders(p, id, false)
	}
	return err
}

// HideTask closes the reminder in the window until the next one.
func (a *API) HideTask(id string) error {
	p := a.current.Load()
	if !p.vault.Unlocked() {
		return vault.ErrLocked
	}
	a.reminders.quiet(p.id, id)
	a.reminders.out.Remove(id)
	return nil
}

// HideExpiry closes the reminder about a variable. The next one still comes.
func (a *API) HideExpiry(id string) error {
	p := a.current.Load()
	if err := p.vault.SeeExpiry(id); err != nil {
		return err
	}
	a.reminders.quiet(p.id, id)
	a.reminders.out.Remove(id)
	return nil
}

// Notifications says whether the system shows our messages.
func (a *API) Notifications() bool { return a.reminders.out.Allowed() }

// AskNotifications asks the user for permission. macOS asks only once, and after
// that this returns the answer from then.
func (a *API) AskNotifications() bool { return a.reminders.out.Ask() }
