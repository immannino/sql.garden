package main

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A session is one open workspace: its own DuckDB engine (tables, views,
// attached databases, secrets) and its store (the app's own storage, or a
// workspace folder). Each window will get its own session; for now windows
// and MCP calls share the active one.
//
// DuckDB connections aren't goroutine-safe: each session's engine is a
// single connection (SetMaxOpenConns(1)), so its calls are serialized.
type session struct {
	duck  *sql.DB
	store store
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
	if s == nil || s.duck == nil {
		return nil
	}
	return s.duck.Close()
}

// sessions tracks which session each window uses, and which one is active
// (used by calls that don't come from a window: MCP, startup work).
type sessions struct {
	mu       sync.Mutex
	byWindow map[uint]*session
	active   *session
}

// sess returns the session for the window that made this call, or the active
// session when the call didn't come from a window.
func (a *App) sess(ctx context.Context) *session {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	if ctx != nil {
		// Any window value with an ID (application.Window has one).
		if w, ok := ctx.Value(application.WindowKey).(interface{ ID() uint }); ok && w != nil {
			if s, ok := a.sessions.byWindow[w.ID()]; ok {
				return s
			}
			// A window we haven't seen: it shares the active session (one
			// workspace for the whole app, as before).
			if a.sessions.byWindow == nil {
				a.sessions.byWindow = map[uint]*session{}
			}
			a.sessions.byWindow[w.ID()] = a.sessions.active
			return a.sessions.active
		}
	}
	return a.sessions.active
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
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	old := a.sessions.active
	if ctx != nil {
		if w, ok := ctx.Value(application.WindowKey).(interface{ ID() uint }); ok && w != nil {
			if a.sessions.byWindow == nil {
				a.sessions.byWindow = map[uint]*session{}
			}
			if prev, ok := a.sessions.byWindow[w.ID()]; ok {
				old = prev
			}
			a.sessions.byWindow[w.ID()] = s
		}
	}
	a.sessions.active = s
	return old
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
