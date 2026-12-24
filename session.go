package main

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A session is one open workspace: its own DuckDB engine (tables, views,
// attached databases, secrets) and its store (the app's own storage, or a
// workspace folder). Each window shows one session, and a workspace is open
// in at most one window.
//
// DuckDB connections aren't goroutine-safe: each session's engine is a
// single connection (SetMaxOpenConns(1)), so its calls are serialized.
type session struct {
	duck   *sql.DB
	store  store
	pg     pgServers    // Postgres connections queries can be sent to
	tables serverTables // tables filled from those servers

	// The window showing this session (0 and "" until it's shown). Guarded
	// by sessions.mu.
	winID   uint
	winName string

	stopWatch chan struct{} // stops the folder watcher (nil: not watching)
}

func newSession(st store) (*session, error) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("opening DuckDB: %w", err)
	}
	db.SetMaxOpenConns(1) // DuckDB is single-writer
	if st == nil {
		st = appStore{}
	}
	return &session{duck: db, store: st}, nil
}

func (s *session) close() error {
	if s == nil {
		return nil
	}
	if s.stopWatch != nil {
		close(s.stopWatch)
		s.stopWatch = nil
	}
	s.pg.closeAll()
	if s.duck == nil {
		return nil
	}
	return s.duck.Close()
}

const templateKeyPrefix = "template:"

// storeKey identifies a workspace: its folder, "app" for app storage, or a
// template.
func storeKey(st store) string {
	if ts, ok := st.(*templateStore); ok {
		return templateKeyPrefix + ts.dir
	}
	if st == nil || st.Folder() == "" {
		return "app"
	}
	return st.Folder()
}

// sessions tracks which session each window shows, and which one is active:
// the last-focused window's. Calls that don't come from a window (MCP,
// startup work) use the active session.
type sessions struct {
	mu       sync.Mutex
	byWindow map[uint]*session
	active   *session
	// closed remembers the session of each closed window: a closing window
	// can still make a last call (its final save), which must reach its own
	// workspace, never another window's.
	closed map[uint]*session
	// focusOrder lists open windows by when they were last focused, the most
	// recent last (reopen.go saves it).
	focusOrder []uint
}

// sessionCtxKey carries a session chosen explicitly (MCP's workspace argument).
type sessionCtxKey struct{}

func withSession(ctx context.Context, s *session) context.Context {
	return context.WithValue(ctx, sessionCtxKey{}, s)
}

// callerWindow returns the ID and name of the window that made the call.
func callerWindow(ctx context.Context) (id uint, name string, ok bool) {
	if ctx == nil {
		return 0, "", false
	}
	w, ok := ctx.Value(application.WindowKey).(interface{ ID() uint })
	if !ok || w == nil {
		return 0, "", false
	}
	if n, ok := w.(interface{ Name() string }); ok {
		name = n.Name()
	}
	return w.ID(), name, true
}

// windowOf returns the window that made the call, or nil.
func windowOf(ctx context.Context) application.Window {
	if ctx == nil {
		return nil
	}
	w, _ := ctx.Value(application.WindowKey).(application.Window)
	return w
}

// sess returns the session for this call: one chosen explicitly, else the
// calling window's, else the active session.
func (a *App) sess(ctx context.Context) *session {
	if ctx != nil {
		if s, ok := ctx.Value(sessionCtxKey{}).(*session); ok && s != nil {
			return s
		}
	}
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	id, name, ok := callerWindow(ctx)
	if !ok {
		return a.sessions.active
	}
	if s, ok := a.sessions.byWindow[id]; ok {
		return s
	}
	if s, ok := a.sessions.closed[id]; ok {
		return s
	}
	// A window we haven't seen: the first window, created before startup
	// opened its workspace. It shows the active session.
	s := a.sessions.active
	a.bindLocked(id, name, s)
	return s
}

func (a *App) bindLocked(id uint, name string, s *session) {
	if a.sessions.byWindow == nil {
		a.sessions.byWindow = map[uint]*session{}
	}
	a.sessions.byWindow[id] = s
	if !slices.Contains(a.sessions.focusOrder, id) {
		a.sessions.focusOrder = append(a.sessions.focusOrder, id)
	}
	if s != nil && s.winID == 0 {
		s.winID, s.winName = id, name
	}
}

// setActive makes s the session used by calls that don't come from a window.
func (a *App) setActive(s *session) {
	a.sessions.mu.Lock()
	a.sessions.active = s
	a.sessions.mu.Unlock()
}

// bindSession makes s the session for the calling window (if any) and the
// active session, and returns the one it replaces.
func (a *App) bindSession(ctx context.Context, s *session) *session {
	defer a.saveOpenWindows() // runs after the unlock below
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	old := a.sessions.active
	if id, name, ok := callerWindow(ctx); ok {
		if prev, ok := a.sessions.byWindow[id]; ok {
			old = prev
		}
		s.winID, s.winName = id, name
		a.bindLocked(id, name, s)
	}
	a.sessions.active = s
	return old
}

// bindWindow shows s in a new window and makes it active.
func (a *App) bindWindow(id uint, name string, s *session) {
	defer a.saveOpenWindows() // runs after the unlock below
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	s.winID, s.winName = id, name
	a.bindLocked(id, name, s)
	a.sessions.active = s
}

// sessionOfWindow is the session a window shows, or nil.
func (a *App) sessionOfWindow(id uint) *session {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	return a.sessions.byWindow[id]
}

// windowFocused makes the window's session the active one, so MCP follows
// the window the user last worked in.
func (a *App) windowFocused(id uint) {
	a.sessions.mu.Lock()
	s, ok := a.sessions.byWindow[id]
	if ok && s != nil {
		a.sessions.active = s
		a.sessions.focusOrder = append(slices.DeleteFunc(a.sessions.focusOrder, func(x uint) bool { return x == id }), id)
	}
	a.sessions.mu.Unlock()
	if ok && s != nil {
		a.saveOpenWindows()
	}
}

// windowClosed forgets the window and closes its session's engine, unless
// it's the last one (the app is quitting; shutdown closes it).
func (a *App) windowClosed(id uint) {
	a.sessions.mu.Lock()
	s := a.sessions.byWindow[id]
	delete(a.sessions.byWindow, id)
	a.sessions.focusOrder = slices.DeleteFunc(a.sessions.focusOrder, func(x uint) bool { return x == id })
	if a.sessions.closed == nil {
		a.sessions.closed = map[uint]*session{}
	}
	a.sessions.closed[id] = s
	if a.sessions.active == s {
		for _, other := range a.sessions.byWindow {
			if other != nil {
				a.sessions.active = other
				break
			}
		}
	}
	inUse := a.sessions.active == s
	for _, x := range a.sessions.byWindow {
		inUse = inUse || x == s
	}
	a.sessions.mu.Unlock()
	if s != nil && !inUse {
		s.close()
	}
	a.saveOpenWindowsLater() // unless the app is quitting by then
}

// sessionInUse reports whether any window, or the active slot, still uses s.
func (a *App) sessionInUse(s *session) bool {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	if a.sessions.active == s {
		return true
	}
	for _, x := range a.sessions.byWindow {
		if x == s {
			return true
		}
	}
	return false
}

// windowShowing returns the ID of the window showing the workspace with
// this store key, if any.
func (a *App) windowShowing(key string) (uint, bool) {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	for id, s := range a.sessions.byWindow {
		if s != nil && storeKey(s.store) == key {
			return id, true
		}
	}
	return 0, false
}

// allSessions returns every distinct open session.
func (a *App) allSessions() []*session {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	seen := map[*session]bool{}
	var out []*session
	add := func(s *session) {
		if s != nil && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(a.sessions.active)
	for _, s := range a.sessions.byWindow {
		add(s)
	}
	return out
}

// openWorkspace describes a session for list_workspaces.
type openWorkspace struct {
	WorkspaceInfo
	Active bool
	s      *session
}

// openWorkspaces lists the open workspaces, the active one first.
func (a *App) openWorkspaces() []openWorkspace {
	a.sessions.mu.Lock()
	active := a.sessions.active
	a.sessions.mu.Unlock()
	var out []openWorkspace
	for _, s := range a.allSessions() {
		out = append(out, openWorkspace{WorkspaceInfo: infoOf(s.store), Active: s == active, s: s})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// sessionByWorkspace finds an open workspace by name, folder path or "app".
func (a *App) sessionByWorkspace(ref string) (*session, error) {
	ref = strings.TrimSpace(ref)
	var matches []*session
	for _, w := range a.openWorkspaces() {
		switch {
		case w.Kind == "app" && strings.EqualFold(ref, "app"),
			w.Kind == "template" && (ref == w.Path || strings.EqualFold(ref, w.Name)),
			w.Kind == "folder" && (ref == w.Path || strings.EqualFold(ref, w.Name)):
			matches = append(matches, w.s)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, fmt.Errorf("no open workspace %q; call list_workspaces to see the open ones", ref)
	default:
		return nil, fmt.Errorf("more than one open workspace is called %q; pass its path instead", ref)
	}
}
