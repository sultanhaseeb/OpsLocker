// OpsLocker keeps server keys and logins in one encrypted file on this
// computer, and connects with one click.
package main

import (
	"embed"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

// version is set by the release build.
var version = "dev"

func dataDir() (string, error) {
	if d := os.Getenv("OPSLOCKER_DIR"); d != "" { // for development and tests
		return filepath.Abs(d)
	}
	base, err := os.UserConfigDir()
	return filepath.Join(base, "OpsLocker"), err
}

func main() {
	harden()
	dir, err := dataDir()
	if err != nil {
		log.Fatal(err)
	}
	api := NewAPI(dir)

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "OpsLocker",
		Description: "Your servers, keys and logins, encrypted on this computer",
		Icon:        icon,
		// Wails logs method arguments when it logs calls, and ours include
		// passwords. Keep its logger off in every build.
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Services: []application.Service{application.NewService(api)},
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(assets),
			DisableLogging: true,
		},
		// Two copies would overwrite each other's changes.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.sultanhaseeb.opslocker",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux:      application.LinuxOptions{ApplicationID: "io.github.sultanhaseeb.opslocker"},
		OnShutdown: api.shutdown,
	})
	show := func() {
		if window != nil {
			window.Show()
			window.Restore()
			window.Focus()
		}
	}
	api.reminders.out = newNotifier(show, func() { window.Flash(true) })
	api.start(app)

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "OpsLocker", URL: "/",
		Width: 1120, Height: 740, MinWidth: 760, MinHeight: 520,
		BackgroundColour: application.NewRGB(0xf6, 0xf7, 0xf9),
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset, // the page has its own drag areas
		},
	})
	api.window = window.NativeWindow
	for _, e := range []events.ApplicationEventType{events.Common.SystemWillSleep, events.Common.ScreenLocked} {
		app.Event.OnApplicationEvent(e, func(*application.ApplicationEvent) { api.Lock() })
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
