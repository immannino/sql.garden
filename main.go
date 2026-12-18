package main

import (
	"embed"
	"log"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	svc := NewApp()

	opts := application.Options{
		Name:        "sql.garden",
		Description: "SQL canvas backed by DuckDB",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Quitting closes every window; don't record those closes as the
		// user closing windows (see reopen.go).
		ShouldQuit: func() bool {
			svc.beginQuit()
			return true
		},
		OnShutdown: svc.beginQuit,
	}
	// On Windows and Linux a second launch (sql.garden <folder>, as
	// `sqlgarden open` does) hands its folder to the running app and exits.
	// macOS does this itself: `open` sends the folder to the running app.
	if runtime.GOOS != "darwin" {
		opts.SingleInstance = &application.SingleInstanceOptions{
			UniqueID:               "com.wails.sql-garden",
			OnSecondInstanceLaunch: svc.secondInstance,
		}
	}
	app := application.New(opts)

	app.Menu.Set(svc.buildMenu())
	// Rebuild once the app has started: by then the workspace is open, so
	// Open Recent and Close Workspace Folder can reflect it.
	// A workspace folder handed over by the OS: Finder or `open` on macOS,
	// a command-line argument anywhere.
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
		svc.openFromOS(e.Context().Filename())
	})
	if wd, err := os.Getwd(); err == nil {
		for _, dir := range folderArgs(os.Args[1:], wd) {
			svc.openFromOS(dir)
		}
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		svc.reopenWindows(app, svc.appStarted())
		app.Menu.Set(svc.buildMenu())
		go svc.watchAppState(nil)
	})

	// sqlgarden:// deep links. macOS delivers them as Apple Events; Windows
	// passes them as argv[1] on launch. Wails v3 surfaces both as this event.
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		svc.handleDeepLink(e.Context().URL())
	})

	svc.firstWindow = svc.newWindow(app, nil)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
