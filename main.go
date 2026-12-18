package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	svc := NewApp()

	app := application.New(application.Options{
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
	})

	app.Menu.Set(svc.buildMenu())
	// Rebuild once the app has started: by then the workspace is open, so
	// Open Recent and Close Workspace Folder can reflect it.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		svc.reopenWindows(app)
		app.Menu.Set(svc.buildMenu())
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
