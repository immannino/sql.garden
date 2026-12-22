package main

import (
	"fmt"
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Windows: each shows one workspace (a session), and a workspace is open in
// at most one window. Wails sends every custom event to every window, so
// window-specific events are sent with Window.EmitEvent (which records the
// sender) and each window ignores events whose sender is another window.

var windowSeq atomic.Uint32

// newWindow opens a window. With s, the window shows that session; with nil
// (the first window, created before startup opens a workspace) it shows the
// active session when it first calls in.
func (a *App) newWindow(app *application.App, s *session) *application.WebviewWindow {
	name := fmt.Sprintf("window-%d", windowSeq.Add(1))
	opts := application.WebviewWindowOptions{
		Name:             name,
		Title:            "sql.garden",
		Width:            1400,
		Height:           900,
		URL:              "/",
		BackgroundColour: application.NewRGB(13, 17, 23),
		EnableFileDrop:   true,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarHiddenInset,
		},
	}
	maximise := false
	if s != nil {
		maximise = a.applyBoundsOptions(&opts, storeKey(s.store), screens())
	} else {
		// The first window is made before the app runs and before it knows its
		// workspace; reopenWindows places it and shows it.
		opts.Hidden = true
	}
	win := app.Window.NewWithOptions(opts)
	if maximise {
		a.maximiseWhenReady(win, storeKey(s.store))
	}
	a.trackBounds(win)
	if s != nil {
		a.bindWindow(win.ID(), name, s)
		win.SetTitle(windowTitle(s.store))
	}

	// Forward native file drops to this window, with drop coordinates.
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		x, y := 0, 0
		if d := e.Context().DropTargetDetails(); d != nil {
			x, y = d.X, d.Y
		}
		win.EmitEvent("files-dropped", map[string]any{
			"paths": e.Context().DroppedFiles(),
			"x":     x,
			"y":     y,
		})
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		a.windowFocused(win.ID())
		a.refreshMenu() // Close Workspace Folder follows the focused window
	})
	win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		a.windowClosed(win.ID())
	})
	return win
}

// openInNewWindow opens st in a new window, or focuses the window that
// already shows it.
func (a *App) openInNewWindow(st store) error {
	if focusWindowShowing(a, storeKey(st)) {
		return nil
	}
	s, err := newSession(st)
	if err != nil {
		return err
	}
	a.newWindow(application.Get(), s)
	a.watchSession(s)
	a.rememberWorkspace(st.Folder())
	a.refreshMenu()
	return nil
}

// focusWindowShowing focuses the window showing the workspace, if there is one.
func focusWindowShowing(a *App, key string) bool {
	id, ok := a.windowShowing(key)
	if !ok {
		return false
	}
	if app := application.Get(); app != nil {
		if w, ok := app.Window.GetByID(id); ok {
			w.Focus()
		}
	}
	return true
}

// menuNewWindow (File → New Window): the app's own canvases if no window
// shows them, otherwise a workspace folder of the user's choosing.
func (a *App) menuNewWindow() {
	if _, open := a.windowShowing("app"); !open {
		a.reportErr(a.openInNewWindow(appStore{a.persist}))
		return
	}
	a.menuOpenFolderInNewWindow()
}

// menuOpenFolderInNewWindow (File → Open Workspace Folder in New Window).
func (a *App) menuOpenFolderInNewWindow() {
	dir, err := pickWorkspaceFolder("Open Workspace Folder in New Window")
	if err != nil || dir == "" {
		a.reportErr(err)
		return
	}
	if !confirmMakeWorkspace(dir) {
		return
	}
	fs, err := openFolderStore(dir)
	if err != nil {
		a.reportErr(err)
		return
	}
	if focusWindowShowing(a, storeKey(fs)) {
		return
	}
	if ok, err := a.admit(a.ctx, fs, true); !ok {
		a.reportErr(err)
		return
	}
	a.reportErr(a.openInNewWindow(fs))
}

func (a *App) reportErr(err error) {
	if err == nil {
		return
	}
	log.Printf("sql.garden: %v", err)
	if app := application.Get(); app != nil {
		app.Dialog.Error().SetTitle("sql.garden").SetMessage(err.Error()).Show()
	}
}

// RunMenuItem runs a menu item that Go handles itself, for the menu bar drawn
// in the window on Windows and Linux.
func (a *App) RunMenuItem(id string) {
	switch id {
	case "new-window", "workspace-open-new-window", "template-open":
		a.menuAction(menuItemDef{ID: id})(nil)
	}
}

// refreshMenu rebuilds the application menu (Open Recent, and Close
// Workspace Folder's enabled state for the focused window).
func (a *App) refreshMenu() {
	if app := application.Get(); app != nil {
		app.Menu.Set(a.buildMenu())
	}
}

// emitToCurrent sends an event to the focused window only.
func emitToCurrent(name string, data ...any) {
	app := application.Get()
	if app == nil {
		return
	}
	if w := app.Window.Current(); w != nil {
		w.EmitEvent(name, data...)
		return
	}
	app.Event.Emit(name, data...)
}
