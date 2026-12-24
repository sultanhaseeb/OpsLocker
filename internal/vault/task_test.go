package vault

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTaskReminders(t *testing.T) {
	due := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	at := func(clock string) time.Time {
		c, err := time.Parse("15:04", clock)
		if err != nil {
			t.Fatal(err)
		}
		return time.Date(2026, 12, 28, c.Hour(), c.Minute(), 0, 0, time.UTC)
	}
	for _, c := range []struct {
		name    string
		task    Task
		want    string // the reminders from midnight, at most 8
		snoozed string
	}{
		{"before, then until it is done", Task{Before: 30, Every: 15}, "08:30 08:45 09:00 09:15 09:30 09:45 10:00 10:15", ""},
		{"also when it is due", Task{Before: 30, Every: 20}, "08:30 08:50 09:00 09:10 09:30 09:50 10:10 10:30", ""},
		{"no repeat", Task{Before: 30}, "08:30 09:00", ""},
		{"at the time", Task{}, "09:00", ""},
		{"at the time, repeated", Task{Every: 5}, "09:00 09:05 09:10 09:15 09:20 09:25 09:30 09:35", ""},
		{"put off past the time", Task{Before: 30, Every: 5}, "10:00 10:05 10:10 10:15 10:20 10:25 10:30 10:35", "10:00"},
		{"put off before the time", Task{Before: 30}, "08:40 09:00", "08:40"},
		{"put off, no repeat", Task{Before: 30}, "09:20", "09:20"},
	} {
		c.task.Due = due
		if c.snoozed != "" {
			c.task.Snoozed = at(c.snoozed)
		}
		var got []string
		for now := at("00:00"); len(got) < 8; {
			if now = c.task.Next(now); now.IsZero() {
				break
			}
			got = append(got, now.Format("15:04"))
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, g, c.want)
		}
	}
	done := Task{Due: due, Every: 5, DoneAt: at("08:00")}
	if !done.Next(at("00:00")).IsZero() || done.Active(at("12:00")) {
		t.Error("a done task still reminds")
	}
	task := Task{Due: due, Before: 30}
	if task.Active(at("08:29")) || !task.Active(at("08:30")) {
		t.Error("the reminders begin at the wrong time")
	}
}

func TestTasks(t *testing.T) {
	v := fresh(t)
	due := time.Now().Add(time.Hour)
	for _, bad := range []Task{{Due: due}, {Title: "x"}, {Title: "a\nb", Due: due}, {Title: strings.Repeat("x", 121), Due: due},
		{Title: "x", Due: due, Before: -1}, {Title: "x", Due: due, Before: maxBefore + 1}, {Title: "x", Due: due, Every: -5},
		{Title: "x", Due: due, Every: maxEvery + 1}, {Title: "x", Due: due, Note: "\xff"}, {ID: "nope", Title: "x", Due: due}} {
		if _, err := v.SaveTask(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	task, err := v.SaveTask(Task{Title: " Start the build VM ", Note: "It is in Zurich.\nAsk Sam.", Due: due, Before: 30, Every: 5})
	if err != nil || task.ID == "" || task.Title != "Start the build VM" {
		t.Fatalf("%+v %v", task, err)
	}
	if raw, err := os.ReadFile(v.Path()); err != nil || bytes.Contains(raw, []byte("build VM")) {
		t.Fatal("the vault file shows the task", err)
	}
	if err := v.SnoozeTask(task.ID, 0); err == nil {
		t.Error("put off for no time")
	}
	if err := v.SnoozeTask(task.ID, 15); err != nil {
		t.Fatal(err)
	}

	// Tasks survive a lock and a new password.
	if err := v.ChangePassword(pw, pw+" 2"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if _, err := v.Tasks(); err != ErrLocked {
		t.Fatal("read tasks while locked", err)
	}
	if err := v.Unlock(pw + " 2"); err != nil {
		t.Fatal(err)
	}
	got, _ := v.Tasks()
	if len(got) != 1 || got[0].Note != task.Note || got[0].Snoozed.IsZero() || !got[0].Due.Equal(due) {
		t.Fatalf("%+v", got)
	}

	if err := v.FinishTask(task.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, _ = v.Tasks(); !got[0].Done() {
		t.Error("not done")
	}
	if err := v.FinishTask(task.ID, false); err != nil {
		t.Fatal(err)
	}
	if got, _ = v.Tasks(); got[0].Done() || !got[0].Snoozed.IsZero() {
		t.Error("still done, or still put off")
	}
	if err := v.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := v.DeleteTask(task.ID); err == nil {
		t.Error("deleted it twice")
	}
}

func TestOldDoneTasksGoAway(t *testing.T) {
	v := fresh(t)
	open, _ := v.SaveTask(Task{Title: "open", Due: time.Now()})
	var first string
	for i := range maxDoneTasks + 1 {
		task, err := v.SaveTask(Task{Title: "x", Due: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = task.ID
		}
		if err := v.FinishTask(task.ID, true); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	got, _ := v.Tasks()
	if len(got) != maxDoneTasks+1 || got[0].ID != open.ID {
		t.Fatalf("kept %d tasks", len(got))
	}
	for _, task := range got {
		if task.ID == first {
			t.Error("kept the oldest done task")
		}
	}
}
