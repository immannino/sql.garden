package main

import (
	"encoding/json"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Window size and position are remembered per workspace (storeKey), so a
// workspace's window comes back where it was. They're saved shortly after a
// window moves, resizes or is maximised.

const settingWindowBounds = "window_bounds"

type windowBounds struct {
	X, Y, Width, Height int
	Maximised           bool `json:",omitempty"`
}

// minVisible is how much of a saved window must be on some screen for its
// position to be used; otherwise (a display was unplugged) the OS places it.
const minVisibleW, minVisibleH = 120, 40

var boundsSaveDelay = 500 * time.Millisecond

type boundsState struct {
	mu     sync.Mutex
	loaded bool
	byKey  map[string]windowBounds
	timer  *time.Timer
}

func (a *App) allBounds() map[string]windowBounds {
	// caller holds a.bounds.mu
	if !a.bounds.loaded {
		a.bounds.loaded = true
		a.bounds.byKey = map[string]windowBounds{}
		if a.persist != nil {
			raw, _ := a.persist.Setting(settingWindowBounds)
			_ = json.Unmarshal([]byte(raw), &a.bounds.byKey)
		}
	}
	return a.bounds.byKey
}

// savedBounds returns the bounds remembered for a workspace.
func (a *App) savedBounds(key string) (windowBounds, bool) {
	a.bounds.mu.Lock()
	defer a.bounds.mu.Unlock()
	b, ok := a.allBounds()[key]
	return b, ok && b.Width > 0 && b.Height > 0
}

// applyBoundsOptions sets a new window's size and position from what was
// saved for its workspace, and reports whether it should then be maximised.
// (Maximising has to wait until the window exists: Wails applies a maximised
// start state before the position, and macOS would then unzoom it to the
// wrong size.)
func (a *App) applyBoundsOptions(opts *application.WebviewWindowOptions, key string, screens []*application.Screen) (maximise bool) {
	b, ok := a.savedBounds(key)
	if !ok {
		return false
	}
	opts.Width, opts.Height = b.Width, b.Height
	if onScreen(b, screens) {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = b.X, b.Y
	}
	return b.Maximised
}

// maximiseWhenReady maximises a restored window once it exists. macOS
// doesn't know the size it had before, so the first unmaximise puts it back
// to the saved bounds.
func (a *App) maximiseWhenReady(w *application.WebviewWindow, key string) {
	var ready sync.Once
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		ready.Do(func() { w.Maximise() })
	})
	b, _ := a.savedBounds(key)
	restoreOnUnmaximise(w, b)
}

// applyWindowBounds places a window at b when enough of b is on a connected
// screen, and otherwise keeps its size and centers it so a disconnected
// display never sends the window off-screen.
func applyWindowBounds(b windowBounds, sc []*application.Screen, setBounds func(application.Rect), setSize func(int, int), center func()) {
	if onScreen(b, sc) {
		setBounds(application.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height})
	} else {
		setSize(b.Width, b.Height)
		center()
	}
}

// restoreOnUnmaximise puts a window that was restored maximised back to its
// saved bounds the first time it stops being maximised. macOS has no
// unmaximise event in Wails (zoom both ways is WindowMaximise), so it watches
// resizes and zooms.
func restoreOnUnmaximise(w *application.WebviewWindow, b windowBounds) {
	var wasMax, done atomic.Bool
	check := func(*application.WindowEvent) {
		if done.Load() {
			return
		}
		if w.IsMaximised() {
			wasMax.Store(true)
			return
		}
		if wasMax.Load() && done.CompareAndSwap(false, true) {
			applyWindowBounds(b, screens(), w.SetBounds, func(width, height int) { w.SetSize(width, height) }, w.Center)
		}
	}
	for _, ev := range []events.WindowEventType{
		events.Common.WindowMaximise, events.Common.WindowUnMaximise, events.Common.WindowDidResize,
	} {
		w.OnWindowEvent(ev, check)
	}
}

// placeWindow moves an existing window to its workspace's saved bounds.
func (a *App) placeWindow(w *application.WebviewWindow, key string, sc []*application.Screen) {
	b, ok := a.savedBounds(key)
	if !ok {
		return
	}
	applyWindowBounds(b, sc, w.SetBounds, func(width, height int) { w.SetSize(width, height) }, w.Center)
	if b.Maximised {
		w.Maximise()
		restoreOnUnmaximise(w, b)
	}
}

// onScreen reports whether enough of b is on one of the screens. With no
// screen information it trusts the saved position.
func onScreen(b windowBounds, screens []*application.Screen) bool {
	if len(screens) == 0 {
		return true
	}
	for _, s := range screens {
		r := s.Bounds
		w := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		h := min(b.Y+b.Height, r.Y+r.Height) - max(b.Y, r.Y)
		if w >= minVisibleW && h >= minVisibleH {
			return true
		}
	}
	return false
}

func screens() []*application.Screen {
	if app := application.Get(); app != nil {
		return app.Screen.GetAll()
	}
	return nil
}

// trackBounds remembers the window's bounds for its workspace whenever it
// moves, resizes or (un)maximises.
func (a *App) trackBounds(w *application.WebviewWindow) {
	record := func(*application.WindowEvent) { a.recordBounds(w) }
	for _, ev := range []events.WindowEventType{
		events.Common.WindowDidMove, events.Common.WindowDidResize,
		events.Common.WindowMaximise, events.Common.WindowUnMaximise,
	} {
		w.OnWindowEvent(ev, record)
	}
}

func (a *App) recordBounds(w *application.WebviewWindow) {
	if a.quitting.Load() || w.IsFullscreen() || w.IsMinimised() {
		return
	}
	s := a.sessionOfWindow(w.ID())
	if s == nil {
		return
	}
	key := storeKey(s.store)
	maximised := w.IsMaximised()
	r := w.Bounds()

	a.bounds.mu.Lock()
	defer a.bounds.mu.Unlock()
	all := a.allBounds()
	b := all[key]
	if maximised {
		// Keep the size it had before, to come back to when unmaximised.
		b.Maximised = true
		if b.Width == 0 {
			b = windowBounds{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height, Maximised: true}
		}
	} else {
		b = windowBounds{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
	}
	if b.Width <= 0 || b.Height <= 0 || nearlySame(all[key], b) {
		return
	}
	all[key] = b
	if a.bounds.timer != nil {
		a.bounds.timer.Stop()
	}
	a.bounds.timer = time.AfterFunc(boundsSaveDelay, a.saveBounds)
}

func (a *App) saveBounds() {
	a.bounds.mu.Lock()
	defer a.bounds.mu.Unlock()
	if a.persist == nil {
		return
	}
	a.writeBounds()
}

// writeBounds saves the positions; the caller holds a.bounds.mu.
func (a *App) writeBounds() {
	raw, _ := json.Marshal(a.allBounds())
	if err := a.persist.SetSetting(settingWindowBounds, string(raw)); err != nil {
		log.Printf("sql.garden: saving window positions: %v", err)
	}
}

// stopPersistTimers stops debounced persistence timers and waits for any
// in-flight callback to finish before ServiceShutdown closes a.persist.
func (a *App) stopPersistTimers() {
	a.bounds.mu.Lock()
	if a.bounds.timer != nil {
		// A save still waiting is made now: a window moved just before quitting.
		if a.bounds.timer.Stop() && a.persist != nil {
			a.writeBounds()
		}
		a.bounds.timer = nil
	}
	a.bounds.mu.Unlock()
	a.windowsMu.Lock()
	if a.closeTimer != nil {
		a.closeTimer.Stop()
		a.closeTimer = nil
	}
	a.windowsMu.Unlock()
}

// nearlySame treats 1px differences as no change: Wails can report a window
// 1px smaller than it was set to, and saving that would shrink the window a
// little every launch.
func nearlySame(a, b windowBounds) bool {
	near := func(x, y int) bool { return x-y <= 1 && y-x <= 1 }
	return a.Maximised == b.Maximised && near(a.X, b.X) && near(a.Y, b.Y) && near(a.Width, b.Width) && near(a.Height, b.Height)
}
