package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sultanhaseeb/OpsLocker/internal/vault"
)

// outside stands in for the system's notifications.
type outside struct {
	now   map[string]string // shown, by ID
	later map[string]time.Time
	text  []string // everything that was ever shown
}

func (o *outside) Show(id, title, body string, at time.Time) {
	o.text = append(o.text, title+" / "+body)
	if at.IsZero() {
		o.now[id] = title
	} else {
		o.later[id] = at
	}
}

func (o *outside) Remove(ids ...string) {
	for _, id := range ids {
		delete(o.now, id)
		delete(o.later, id)
	}
}
func (o *outside) Allowed() bool { return true }
func (o *outside) Ask() bool     { return true }
func (o *outside) CanWait() bool { return true }

func withTasks(t *testing.T) (*API, *outside) {
	a, o := open(t), &outside{now: map[string]string{}, later: map[string]time.Time{}}
	a.reminders.out = o
	return a, o
}

func add(t *testing.T, a *API, title string, due time.Time, before, every int) TaskView {
	t.Helper()
	if err := a.SaveTask(vault.Task{Title: title, Due: due, Before: before, Every: every}); err != nil {
		t.Fatal(err)
	}
	return find(t, a, title)
}

func find(t *testing.T, a *API, title string) TaskView {
	t.Helper()
	all, err := a.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(v TaskView) bool { return v.Title == title })
	if i < 0 {
		t.Fatalf("no task %q", title)
	}
	return all[i]
}

func TestRemindsUntilDone(t *testing.T) {
	a, o := withTasks(t)
	start := now()
	task := add(t, a, "Start the VM", start.Add(time.Hour), 30, 5)

	a.remind(start.Add(29 * time.Minute))
	if len(o.text) != 0 || find(t, a, "Start the VM").Ringing {
		t.Fatal("reminded too early")
	}
	a.remind(start.Add(30 * time.Minute))
	a.remind(start.Add(30*time.Minute + time.Second))
	if len(o.text) != 1 || o.now[task.ID] != "Start the VM" || !find(t, a, "Start the VM").Ringing {
		t.Fatalf("%v", o.text)
	}
	if err := a.HideTask(task.ID); err != nil || find(t, a, "Start the VM").Ringing || len(o.now) != 0 {
		t.Fatal("it did not go away", err)
	}
	a.remind(start.Add(35 * time.Minute))
	if len(o.text) != 2 || !find(t, a, "Start the VM").Ringing {
		t.Fatal("did not remind again")
	}
	// The laptop slept: one reminder, not one for each 5 minutes.
	a.remind(start.Add(8 * time.Hour))
	if len(o.text) != 3 {
		t.Fatalf("%d reminders after a sleep", len(o.text)-2)
	}
	if err := a.FinishTask(task.ID, true); err != nil || len(o.now) != 0 {
		t.Fatal("the message stayed", err)
	}
	a.remind(start.Add(24 * time.Hour))
	if len(o.text) != 3 || a.State().Ringing != 0 {
		t.Fatal("reminded about a done task")
	}
}

func TestSnooze(t *testing.T) {
	a, o := withTasks(t)
	start := now()
	task := add(t, a, "Start the VM", start.Add(time.Minute), 0, 5)
	a.remind(start.Add(2 * time.Minute))
	if err := a.SnoozeTask(task.ID, 60); err != nil {
		t.Fatal(err)
	}
	a.remind(start.Add(50 * time.Minute))
	if len(o.text) != 1 || find(t, a, "Start the VM").Ringing {
		t.Fatal("reminded while it was put off")
	}
	a.remind(start.Add(61 * time.Minute))
	if len(o.text) != 2 {
		t.Fatal("did not come back")
	}
}

func TestLockedReminderSaysNothing(t *testing.T) {
	a, o := withTasks(t)
	start := now()
	task := add(t, a, "Rotate the root key", start.Add(time.Hour), 0, 5)
	a.remind(start.Add(time.Hour))
	if len(o.now) != 1 {
		t.Fatal("no reminder")
	}
	a.Lock()
	if len(o.now) != 0 {
		t.Fatal("what the task says stayed on the screen after locking")
	}
	o.text = nil
	a.remind(start.Add(65 * time.Minute))
	if len(o.text) != 1 || strings.Contains(o.text[0], "root") || a.State().Ringing != 1 {
		t.Fatalf("%v", o.text)
	}
	for _, err := range []error{a.HideTask(task.ID), a.FinishTask(task.ID, true), a.SnoozeTask(task.ID, 5), a.DeleteTask(task.ID)} {
		if err != vault.ErrLocked {
			t.Errorf("changed a task while locked: %v", err)
		}
	}
	if _, err := a.Tasks(); err != vault.ErrLocked {
		t.Error("listed tasks while locked")
	}
	if err := a.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if !find(t, a, "Rotate the root key").Ringing || len(o.now) != 0 {
		t.Error("the window does not show it after unlocking")
	}
}

func TestOverdueWhenOpened(t *testing.T) {
	a, _ := withTasks(t)
	add(t, a, "Late", now().Add(-time.Hour), 0, 0)
	add(t, a, "Tomorrow", now().Add(24*time.Hour), 30, 5)
	if find(t, a, "Late").Ringing {
		t.Error("it rang as soon as it was saved")
	}
	a.Lock()
	b := NewAPI(a.profiles.Dir) // the app was closed and started again
	if err := b.Unlock(pw); err != nil {
		t.Fatal(err)
	}
	if !find(t, b, "Late").Ringing || find(t, b, "Tomorrow").Ringing {
		t.Error("the wrong tasks show after opening")
	}
}

func TestClosedAppLeavesReminders(t *testing.T) {
	a, o := withTasks(t)
	due := now().Add(48 * time.Hour)
	add(t, a, "Start the VM", due, 30, 5)
	add(t, a, "Once", due, 0, 0)
	done := add(t, a, "Done", due, 0, 5)
	if err := a.FinishTask(done.ID, true); err != nil {
		t.Fatal(err)
	}
	id := a.State().Profile
	a.handOver()
	if len(o.later) != maxWaitingFor {
		t.Fatalf("left %d reminders", len(o.later))
	}
	if first := o.later[waitingID(id, 0)]; !first.Equal(due.Add(-30 * time.Minute)) {
		t.Errorf("the first one is at %v", first)
	}
	for _, s := range o.text {
		if strings.Contains(s, "VM") {
			t.Errorf("macOS was told what the task is: %s", s)
		}
	}
	// When the vault is opened, the app reminds by itself.
	a.Lock()
	if err := a.Unlock(pw); err != nil || len(o.later) != 0 {
		t.Errorf("%d reminders would come twice (%v)", len(o.later), err)
	}

	for i := range 10 {
		add(t, a, fmt.Sprint("Many ", i), due.Add(time.Duration(i)*time.Second), 30, 5)
	}
	a.handOver()
	if len(o.later) != maxWaiting {
		t.Errorf("left %d reminders", len(o.later))
	}
	if err := a.DeleteProfile(pw); err != nil || len(o.later) != 0 {
		t.Errorf("a deleted profile left %d reminders (%v)", len(o.later), err)
	}
}

func TestOtherProfileStillReminds(t *testing.T) {
	a, o := withTasks(t)
	start := now()
	add(t, a, "Start the VM", start.Add(time.Hour), 0, 5)
	a.Lock()
	if err := a.CreateProfile("Home", pw); err != nil {
		t.Fatal(err)
	}
	a.remind(start.Add(time.Hour))
	if len(o.text) != 1 || !strings.Contains(o.text[0], "Unlock Test") || strings.Contains(o.text[0], "VM") {
		t.Fatalf("%v", o.text)
	}
	if n := a.State().Ringing; n != 0 {
		t.Errorf("this profile shows %d reminders of the other one", n)
	}
}
