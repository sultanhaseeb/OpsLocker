package main

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// reminders keeps the times of the tasks in memory, so that they still work while
// the vault is locked. It never holds what a task says.
type reminders struct {
	mu    sync.Mutex
	plans map[string][]plan // by profile
	out   notifier
}

type plan struct {
	task    vault.Task // without its title and note
	last    time.Time  // reminders up to here are over
	ringing bool       // shown in the window until the user answers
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

// set takes over the tasks of an open vault. A task that is new here, or that the
// user has just changed, starts from now.
func (r *reminders) set(profile string, tasks []vault.Task, changed string, opening bool, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.plans[profile]
	var next []plan
	for _, t := range tasks {
		if t.Done() {
			continue
		}
		p := plan{last: now, ringing: opening && t.Active(now)}
		if i := slices.IndexFunc(old, func(p plan) bool { return p.task.ID == t.ID }); i >= 0 && t.ID != changed {
			p = old[i]
		}
		t.Title, t.Note = "", ""
		p.task = t
		next = append(next, p)
	}
	r.plans[profile] = next
}

func (r *reminders) drop(profile string) {
	r.mu.Lock()
	delete(r.plans, profile)
	r.mu.Unlock()
}

// fire returns the tasks whose reminder has come, by profile. After a computer
// has slept, each task gets one reminder and not all that it missed.
func (r *reminders) fire(now time.Time) map[string][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	fired := map[string][]string{}
	for profile, plans := range r.plans {
		for i := range plans {
			p := &plans[i]
			if p.last.After(now) {
				p.last = now // the clock was set back
			}
			if next := p.task.Next(p.last); !next.IsZero() && !next.After(now) {
				p.last, p.ringing = now, true
				fired[profile] = append(fired[profile], p.task.ID)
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
			ids = append(ids, p.task.ID)
		}
	}
	return ids
}

func (r *reminders) quiet(profile, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.plans[profile] {
		if r.plans[profile][i].task.ID == id {
			r.plans[profile][i].ringing = false
		}
	}
}

// upcoming is when to remind about a profile's tasks if the app is closed now.
func (r *reminders) upcoming(profile string, now time.Time) []time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	var times []time.Time
	for _, p := range r.plans[profile] {
		at := now
		for range maxWaitingFor {
			if at = p.task.Next(at); at.IsZero() {
				break
			}
			times = append(times, at)
		}
	}
	slices.SortFunc(times, time.Time.Compare)
	times = slices.CompactFunc(times, time.Time.Equal)
	return times[:min(len(times), maxWaiting)]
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

// loadTasks reads the tasks again after the vault was opened or a task changed.
func (a *API) loadTasks(p *opened, changed string, opening bool) {
	tasks, err := p.vault.Tasks()
	if err != nil {
		return // it was locked in the meantime
	}
	a.reminders.set(p.id, tasks, changed, opening, now())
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
// a task is.
func (a *API) remind(now time.Time) {
	fired := a.reminders.fire(now)
	if len(fired) == 0 {
		return
	}
	cur := a.current.Load()
	for profile, ids := range fired {
		var tasks []vault.Task
		if profile == cur.id {
			tasks, _ = cur.vault.Tasks()
		}
		if tasks == nil {
			title, body := a.lockedText(profile, len(ids))
			a.reminders.out.Show(lockedID(profile), title, body, time.Time{})
			continue
		}
		for _, t := range tasks {
			if slices.Contains(ids, t.ID) {
				a.reminders.out.Show(t.ID, t.Title, dueText(t.Due, now), time.Time{})
			}
		}
	}
	a.tasksChanged()
}

func (a *API) lockedText(profile string, n int) (title, body string) {
	title = "You have a task to do"
	if n > 1 {
		title = fmt.Sprintf("You have %d tasks to do", n)
	}
	all := a.profiles.List()
	for _, p := range all {
		if p.ID == profile && len(all) > 1 {
			return title, fmt.Sprintf("Unlock %s in OpsLocker to see it.", p.Name)
		}
	}
	return title, "Unlock OpsLocker to see it."
}

func dueText(due, now time.Time) string {
	due, now = due.Local(), now.Local()
	at := due.Format("15:04")
	if due.Format(time.DateOnly) != now.Format(time.DateOnly) {
		at = due.Format("Mon 2 Jan") + " at " + at
	}
	if due.After(now) {
		return "Due " + at
	}
	return "Was due " + at
}

// hideTasks takes away the messages that say what a task is.
func (a *API) hideTasks(p *opened) { a.reminders.out.Remove(a.reminders.ringing(p.id)...) }

// handOver leaves the next reminders with macOS when the app closes.
func (a *API) handOver() {
	if !a.reminders.out.CanWait() || !a.reminders.out.Allowed() {
		return
	}
	for _, profile := range a.reminders.profiles() {
		a.reminders.out.Remove(waitingIDs(profile)...)
		title, body := a.lockedText(profile, 1)
		for n, at := range a.reminders.upcoming(profile, now()) {
			a.reminders.out.Show(waitingID(profile, n), title, body, at)
		}
	}
}

func (a *API) dropTasks(profile string) {
	a.reminders.drop(profile)
	a.reminders.out.Remove(append(waitingIDs(profile), lockedID(profile))...)
}

func (a *API) tasksChanged() {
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
		a.loadTasks(p, saved.ID, false)
	}
	return err
}

func (a *API) FinishTask(id string, done bool) error {
	p := a.current.Load()
	err := p.vault.FinishTask(id, done)
	if err == nil {
		a.loadTasks(p, id, false)
	}
	return err
}

// SnoozeTask puts the reminders off for some minutes.
func (a *API) SnoozeTask(id string, minutes int) error {
	p := a.current.Load()
	err := p.vault.SnoozeTask(id, minutes)
	if err == nil {
		a.loadTasks(p, id, false)
	}
	return err
}

func (a *API) DeleteTask(id string) error {
	p := a.current.Load()
	err := p.vault.DeleteTask(id)
	if err == nil {
		a.loadTasks(p, id, false)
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

// Notifications says whether the system shows our messages.
func (a *API) Notifications() bool { return a.reminders.out.Allowed() }

// AskNotifications asks the user for permission. macOS asks only once, and after
// that this returns the answer from then.
func (a *API) AskNotifications() bool { return a.reminders.out.Ask() }
