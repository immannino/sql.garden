package main

import (
	"context"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fakeWindow uint

func (w fakeWindow) ID() uint { return uint(w) }

func fromWindow(id uint) context.Context {
	return context.WithValue(context.Background(), application.WindowKey, fakeWindow(id))
}

func TestSessionRouting(t *testing.T) {
	a := &App{}
	main := &session{}
	a.setActive(main)

	// Calls from any window, and calls from no window (MCP), share the active session.
	if a.sess(fromWindow(1)) != main || a.sess(fromWindow(2)) != main || a.sess(context.Background()) != main {
		t.Fatal("everything should use the one active session")
	}

	// A window bound to its own session keeps it; others are unaffected.
	other := &session{}
	a.sessions.mu.Lock()
	a.sessions.byWindow[2] = other
	a.sessions.mu.Unlock()
	if a.sess(fromWindow(2)) != other {
		t.Fatal("window 2 should use its own session")
	}
	if a.sess(fromWindow(1)) != main || a.sess(context.Background()) != main {
		t.Fatal("window 1 and MCP should still use the active session")
	}
	if got := len(a.allSessions()); got != 2 {
		t.Fatalf("allSessions = %d, want 2", got)
	}
}

func TestEachSessionHasItsOwnEngine(t *testing.T) {
	s1, err := newSession(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.close()
	s2, err := newSession(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.close()
	if _, err := s1.duck.Exec(`CREATE TABLE only_in_one AS SELECT 1 AS x`); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.duck.Exec(`SELECT * FROM only_in_one`); err == nil {
		t.Fatal("a table in one session is visible in another")
	}
}
