package main

import (
	"encoding/json"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Reopening windows: sql.garden remembers which workspaces have a window
// open, and opens them all again at the next launch.
//
// The list ("app" or a folder path per window, the most recently focused
// last) is saved whenever a window opens, switches workspace or gains focus.
// Quitting closes every window, so a closed window is dropped from the list
// only after a short delay, and only if the app isn't quitting by then; the
// last window's close (which quits the app) never drops it. When quitting
// starts, the windows still open are saved at once (beginQuit).

const settingOpenWindows = "workspace_windows"

// closeSettleDelay is how long a window close waits before it's saved, so the
// closes that come with quitting are never saved.
var closeSettleDelay = 750 * time.Millisecond

// openWindowKeys is the workspace (storeKey) of each open window, in the
// order the windows were last focused: the most recent last.
func (a *App) openWindowKeys() []string {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	var keys []string
	for _, id := range a.sessions.focusOrder {
		if s := a.sessions.byWindow[id]; s != nil {
			// Templates aren't reopened at launch.
			if k := storeKey(s.store); !strings.HasPrefix(k, templateKeyPrefix) && !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// saveOpenWindows records the open windows' workspaces for the next launch.
func (a *App) saveOpenWindows() {
	if a.persist == nil || a.quitting.Load() {
		return
	}
	keys := a.openWindowKeys()
	if len(keys) == 0 {
		return // the last window closed: keep what it showed
	}
	b, _ := json.Marshal(keys)
	a.windowsMu.Lock()
	defer a.windowsMu.Unlock()
	if a.persist == nil || a.quitting.Load() {
		return
	}
	if string(b) == a.savedWindows {
		return
	}
	if err := a.persist.SetSetting(settingOpenWindows, string(b)); err != nil {
		log.Printf("sql.garden: saving open windows: %v", err)
		return
	}
	a.savedWindows = string(b)
}

// beginQuit records the windows open as quitting starts (on macOS, before
// any of them closes), so a window closed just before quitting stays closed,
// then ignores the closes that quitting brings.
func (a *App) beginQuit() {
	if !a.quitting.Load() {
		a.saveOpenWindows()
		a.quitting.Store(true)
	}
}

// saveOpenWindowsLater saves after closeSettleDelay, unless the app starts
// quitting first.
func (a *App) saveOpenWindowsLater() {
	a.windowsMu.Lock()
	defer a.windowsMu.Unlock()
	if a.quitting.Load() {
		return
	}
	if a.closeTimer != nil {
		a.closeTimer.Stop()
	}
	a.closeTimer = time.AfterFunc(closeSettleDelay, a.saveOpenWindows)
}

// startupStores is what to open at launch, one store per window, the one to
// put in front last. Workspaces that are gone are skipped; with nothing
// left it's the app's own storage.
func (a *App) startupStores() []store {
	var keys []string
	if a.persist != nil {
		raw, _ := a.persist.Setting(settingOpenWindows)
		_ = json.Unmarshal([]byte(raw), &keys)
		if len(keys) == 0 { // saved by a version from before several windows
			if dir, _ := a.persist.Setting(settingLastWorkspace); dir != "" {
				keys = []string{dir}
			}
		}
	}
	var out []store
	seen := map[string]bool{}
	for _, k := range keys {
		var st store
		if k == "app" || k == "" {
			st = appStore{a.persist}
		} else if !isWorkspace(k) {
			log.Printf("sql.garden: workspace %s is gone; not reopening it", k)
			continue
		} else {
			fs, err := openFolderStore(k)
			if err != nil {
				log.Printf("sql.garden: reopening workspace %s: %v", k, err)
				continue
			}
			st = fs
		}
		if key := storeKey(st); !seen[key] {
			seen[key] = true
			out = append(out, st)
		}
	}
	if len(out) == 0 {
		out = []store{appStore{a.persist}}
	}
	return out
}

// reopenWindows opens a window for each workspace startup set aside (all
// but the one the first window shows), then brings the first window back
// to the front. It runs once the app has started.
//
// launch are folders handed over by the OS before the app started (see
// osopen.go): each opens too, and the last one goes in front instead.
func (a *App) reopenWindows(app *application.App, launch []string) {
	pending := a.pendingWindows
	a.pendingWindows = nil
	if a.firstWindow != nil {
		if s := a.sessionOfWindow(a.firstWindow.ID()); s != nil {
			a.placeWindow(a.firstWindow, storeKey(s.store), screens())
		}
		a.firstWindow.Show()
	}
	var wins []*application.WebviewWindow
	byKey := map[string]*application.WebviewWindow{}
	if a.firstWindow != nil {
		if s := a.sessionOfWindow(a.firstWindow.ID()); s != nil {
			byKey[storeKey(s.store)] = a.firstWindow
		}
	}
	open := func(st store) *application.WebviewWindow {
		s, err := newSession(st)
		if err != nil {
			log.Printf("sql.garden: opening %s: %v", storeKey(st), err)
			return nil
		}
		w := a.newWindow(app, s)
		a.watchSession(s)
		wins = append(wins, w)
		byKey[storeKey(st)] = w
		return w
	}
	for _, st := range pending {
		open(st)
	}
	front := a.firstWindow
	for _, dir := range launch {
		fs, ok := osFolderStore(dir)
		if !ok {
			continue
		}
		if w, shown := byKey[storeKey(fs)]; shown {
			front = w
		} else if ok, err := a.admit(a.ctx, fs, true); !ok {
			a.reportErr(err) // nil when it's waiting for review
		} else if w := open(fs); w != nil {
			a.rememberWorkspace(fs.Folder())
			front = w
		}
	}
	// Windows appear asynchronously, each in front of the last: bring the
	// front one forward once every new one has loaded.
	if front != nil && len(wins) > 0 {
		var left atomic.Int32
		left.Store(int32(len(wins)))
		for _, w := range wins {
			var once sync.Once
			w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
				once.Do(func() {
					if left.Add(-1) == 0 {
						front.Focus()
					}
				})
			})
		}
	}
	a.saveOpenWindows()
}
