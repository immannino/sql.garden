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
	})

	app.Menu.Set(svc.buildMenu())
	// Rebuild once the app has started: by then the workspace is open, so
	// Open Recent and Close Workspace Folder can reflect it.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		app.Menu.Set(svc.buildMenu())
	})

	// sqlgarden:// deep links. macOS delivers them as Apple Events; Windows
	// passes them as argv[1] on launch. Wails v3 surfaces both as this event.
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		svc.handleDeepLink(e.Context().URL())
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "sql.garden",
		Width:            1400,
		Height:           900,
		URL:              "/",
		BackgroundColour: application.NewRGB(13, 17, 23),
		EnableFileDrop:   true,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
	})

	// Forward native file drops to the frontend with drop coordinates.
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		x, y := 0, 0
		if d := e.Context().DropTargetDetails(); d != nil {
			x, y = d.X, d.Y
		}
		app.Event.Emit("files-dropped", map[string]any{
			"paths": e.Context().DroppedFiles(),
			"x":     x,
			"y":     y,
		})
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
