//go:build !windows

package main

import (
	"context"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

const mac = runtime.GOOS == "darwin"

type desktop struct {
	*notifications.NotificationService
}

// newNotifier does not register the framework's service, because the page could
// then call it, and a computer without notifications could not start the app.
func newNotifier(clicked, _ func()) notifier {
	s := notifications.New()
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		return silent{}
	}
	s.OnNotificationResponse(func(notifications.NotificationResult) { clicked() })
	return desktop{s}
}

func (d desktop) Show(id, title, body string, at time.Time) {
	o := notifications.NotificationOptions{ID: id, Title: title, Body: body, ThreadID: "tasks"}
	if !at.IsZero() {
		o.Schedule = &notifications.NotificationSchedule{At: at.Unix()}
	} else if !mac {
		d.Remove(id) // Linux would keep the old one beside it
	}
	_ = d.SendNotification(o)
}

func (d desktop) Remove(ids ...string) {
	for _, id := range ids {
		_ = d.RemovePendingNotification(id)
		_ = d.RemoveDeliveredNotification(id)
	}
}

func (d desktop) Allowed() bool {
	ok, err := d.CheckNotificationAuthorization()
	return ok && err == nil
}
func (d desktop) Ask() bool     { ok, err := d.RequestNotificationAuthorization(); return ok && err == nil }
func (d desktop) CanWait() bool { return mac }
