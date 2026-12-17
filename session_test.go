package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fakeWindow uint

func (w fakeWindow) ID() uint     { return uint(w) }
func (w fakeWindow) Name() string { return fmt.Sprintf("window-%d", uint(w)) }

func fromWindow(id uint) context.Context {
	return context.WithValue(context.Background(), application.WindowKey, fakeWindow(id))
}

// folderSession is a session on a fake workspace folder (no engine).
func folderSession(name string) *session {
	return &session{store: &folderStore{dir: "/ws/" + name, name: name}}
}

func TestSessionRouting(t *testing.T) {
	a := &App{}
	first := &session{store: appStore{}}
	a.setActive(first)

	// The first window, created before startup, shows the active session.
	if a.sess(fromWindow(1)) != first || a.sess(context.Background()) != first {
		t.Fatal("window 1 and MCP should use the startup session")
	}
	if first.winID != 1 || first.winName != "window-1" {
		t.Fatalf("first session bound to %d %q", first.winID, first.winName)
	}

	// A new window shows its own workspace and becomes active.
	second := folderSession("sales")
	a.bindWindow(2, "window-2", second)
	if a.sess(fromWindow(2)) != second || a.sess(fromWindow(1)) != first {
		t.Fatal("each window should use its own session")
	}
	if a.sess(context.Background()) != second {
		t.Fatal("MCP should follow the newest window")
	}

	// Focus decides what MCP uses.
	a.windowFocused(1)
	if a.sess(context.Background()) != first {
		t.Fatal("MCP should follow the focused window")
	}

	// An explicit session (MCP's workspace argument) wins over everything.
	if a.sess(withSession(fromWindow(1), second)) != second {
		t.Fatal("an explicit session should win")
	}

	if id, ok := a.windowShowing("/ws/sales"); !ok || id != 2 {
		t.Fatalf("windowShowing = %d %v", id, ok)
	}
	if id, ok := a.windowShowing("app"); !ok || id != 1 {
		t.Fatalf("windowShowing(app) = %d %v", id, ok)
	}
	if got := len(a.allSessions()); got != 2 {
		t.Fatalf("allSessions = %d, want 2", got)
	}
}

func TestClosingAWindow(t *testing.T) {
	a := &App{}
	one, two := folderSession("one"), folderSession("two")
	a.bindWindow(1, "window-1", one)
	a.bindWindow(2, "window-2", two) // active

	a.windowClosed(2)
	if a.sess(context.Background()) != one {
		t.Fatal("closing the active window should make another window active")
	}
	if _, ok := a.windowShowing("/ws/two"); ok {
		t.Fatal("a closed window still shows its workspace")
	}
	// The closing window's last save must reach its own workspace.
	if a.sess(fromWindow(2)) != two {
		t.Fatal("a closed window's late call went to another workspace")
	}

	// Closing the last window keeps its session active (the app quits).
	a.windowClosed(1)
	if a.sess(context.Background()) != one {
		t.Fatal("the last window's session should stay active")
	}
}

func TestSessionByWorkspace(t *testing.T) {
	a := &App{}
	app, sales := &session{store: appStore{}}, folderSession("Sales")
	a.bindWindow(1, "window-1", app)
	a.bindWindow(2, "window-2", sales)

	for ref, want := range map[string]*session{"app": app, "APP": app, "sales": sales, "/ws/Sales": sales} {
		if got, err := a.sessionByWorkspace(ref); err != nil || got != want {
			t.Errorf("%q: got %v, %v", ref, got, err)
		}
	}
	if _, err := a.sessionByWorkspace("nope"); err == nil || !strings.Contains(err.Error(), "list_workspaces") {
		t.Errorf("unknown workspace: %v", err)
	}

	// Two folders with the same name: the name is ambiguous, the path isn't.
	a.bindWindow(3, "window-3", &session{store: &folderStore{dir: "/other/Sales", name: "Sales"}})
	if _, err := a.sessionByWorkspace("Sales"); err == nil {
		t.Error("an ambiguous name should be an error")
	}
	if got, err := a.sessionByWorkspace("/other/Sales"); err != nil || got.store.Folder() != "/other/Sales" {
		t.Errorf("by path: %v %v", got, err)
	}

	out := a.toolListWorkspaces()
	if !strings.HasPrefix(out, "- Sales (folder: /other/Sales) [active]") || !strings.Contains(out, "- app (") {
		t.Errorf("list_workspaces:\n%s", out)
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
