package vault

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Task is something to do at a certain time, with reminders until it is done.
type Task struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Note      string    `json:"note"`
	Due       time.Time `json:"due"`
	Before    int       `json:"before"` // minutes from the first reminder to Due
	Every     int       `json:"every"`  // minutes between reminders, or 0 for no repeat
	Snoozed   time.Time `json:"snoozed,omitzero"`
	DoneAt    time.Time `json:"doneAt,omitzero"`
	CreatedAt time.Time `json:"createdAt"`
}

const (
	maxTasks     = 500
	maxDoneTasks = 50
	maxTaskTitle = 120
	maxTaskNote  = 2000
	maxBefore    = 7 * 24 * 60
	maxEvery     = 24 * 60
	maxSnooze    = 7 * 24 * 60
)

var errNoTask = errors.New("that task no longer exists")

func (t Task) Done() bool { return !t.DoneAt.IsZero() }

// start is when the reminders begin. Putting them off moves it.
func (t Task) start() time.Time {
	s := t.Due.Add(-time.Duration(t.Before) * time.Minute)
	if t.Snoozed.After(s) {
		return t.Snoozed
	}
	return s
}

// Active says whether the reminders have begun and the task is not done.
func (t Task) Active(now time.Time) bool { return !t.Done() && !now.Before(t.start()) }

// Next is the first reminder after a moment, or zero when there are no more. The
// reminders are at the start, when the task is due, and at each repeat.
func (t Task) Next(after time.Time) time.Time {
	if t.Done() {
		return time.Time{}
	}
	start := t.start()
	if start.After(after) {
		return start
	}
	var next time.Time
	if t.Every > 0 {
		every := time.Duration(t.Every) * time.Minute
		next = start.Add((after.Sub(start)/every + 1) * every)
	}
	if t.Due.After(after) && (next.IsZero() || t.Due.Before(next)) {
		next = t.Due
	}
	return next
}

func (t *Task) check() error {
	t.Title, t.Note = strings.TrimSpace(t.Title), strings.TrimSpace(t.Note)
	switch {
	case t.Title == "":
		return errors.New("say what the task is")
	case utf8.RuneCountInString(t.Title) > maxTaskTitle:
		return errors.New("use a shorter title, and put the rest in the note")
	case utf8.RuneCountInString(t.Note) > maxTaskNote:
		return errors.New("use a shorter note")
	case !utf8.ValidString(t.Note):
		return errors.New("the note has characters that can't be saved")
	case t.Due.Year() < 2000 || t.Due.Year() > 9999:
		return errors.New("choose a date and time")
	case t.Before < 0 || t.Before > maxBefore:
		return errors.New("the first reminder can be up to 7 days before")
	case t.Every < 0 || t.Every > maxEvery:
		return errors.New("reminders can repeat every 1 minute to 24 hours")
	}
	var err error
	t.Title, err = CleanName(t.Title, maxTaskTitle)
	return err
}

func (v *Vault) Tasks() ([]Task, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.body == nil {
		return nil, ErrLocked
	}
	return slices.Clone(v.body.Tasks), nil
}

// SaveTask adds the task, or changes it when it has an ID. Either way its
// reminders start again.
func (v *Vault) SaveTask(t Task) (Task, error) {
	if err := t.check(); err != nil {
		return Task{}, err
	}
	t.Due, t.Snoozed, t.DoneAt = t.Due.UTC(), time.Time{}, time.Time{}
	err := v.change(func(b *body) error {
		if t.ID == "" {
			if len(b.Tasks) >= maxTasks {
				return errors.New("that is the most tasks a profile can have; delete some first")
			}
			t.ID, t.CreatedAt = hex.EncodeToString(randomBytes(8)), time.Now().UTC()
			b.Tasks = append(b.Tasks, t)
			return nil
		}
		i := b.task(t.ID)
		if i < 0 {
			return errNoTask
		}
		t.CreatedAt = b.Tasks[i].CreatedAt
		b.Tasks[i] = t
		return nil
	})
	return t, err
}

func (b *body) task(id string) int {
	return slices.IndexFunc(b.Tasks, func(t Task) bool { return t.ID == id })
}

func (v *Vault) changeTask(id string, fn func(b *body, i int)) error {
	return v.change(func(b *body) error {
		i := b.task(id)
		if i < 0 {
			return errNoTask
		}
		fn(b, i)
		return nil
	})
}

// FinishTask marks a task as done, or as not done again. Only the latest done
// tasks are kept.
func (v *Vault) FinishTask(id string, done bool) error {
	return v.changeTask(id, func(b *body, i int) {
		b.Tasks[i].Snoozed, b.Tasks[i].DoneAt = time.Time{}, time.Time{}
		if !done {
			return
		}
		b.Tasks[i].DoneAt = time.Now().UTC()
		var finished []Task
		for _, t := range b.Tasks {
			if t.Done() {
				finished = append(finished, t)
			}
		}
		if len(finished) > maxDoneTasks {
			oldest := slices.MinFunc(finished, func(a, b Task) int { return a.DoneAt.Compare(b.DoneAt) })
			b.Tasks = slices.DeleteFunc(b.Tasks, func(t Task) bool { return t.ID == oldest.ID })
		}
	})
}

// SnoozeTask puts the reminders off for some minutes.
func (v *Vault) SnoozeTask(id string, minutes int) error {
	if minutes < 1 || minutes > maxSnooze {
		return errors.New("choose 1 minute to 7 days")
	}
	return v.changeTask(id, func(b *body, i int) {
		b.Tasks[i].Snoozed = time.Now().UTC().Add(time.Duration(minutes) * time.Minute)
	})
}

func (v *Vault) DeleteTask(id string) error {
	return v.changeTask(id, func(b *body, i int) { b.Tasks = slices.Delete(b.Tasks, i, i+1) })
}
