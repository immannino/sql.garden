package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"sql.garden/internal/appstate"
)

func reopenApp(t *testing.T) *App {
	t.Helper()
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	old := closeSettleDelay
	closeSettleDelay = 20 * time.Millisecond
	t.Cleanup(func() { closeSettleDelay = old })
	return &App{persist: p}
}

func savedWindows(t *testing.T, a *App) []string {
	t.Helper()
	raw, _ := a.persist.Setting(settingOpenWindows)
	var keys []string
	_ = json.Unmarshal([]byte(raw), &keys)
	return keys
}

func TestOpenWindowsAreSavedInFocusOrder(t *testing.T) {
	a := reopenApp(t)
	a.bindWindow(1, "window-1", &session{store: appStore{}})
	a.bindWindow(2, "window-2", folderSession("sales"))
	a.bindWindow(3, "window-3", folderSession("ops"))
	if got := savedWindows(t, a); !slices.Equal(got, []string{"app", "/ws/sales", "/ws/ops"}) {
		t.Fatalf("after opening: %v", got)
	}

	a.windowFocused(2) // the most recently focused goes last
	if got := savedWindows(t, a); !slices.Equal(got, []string{"app", "/ws/ops", "/ws/sales"}) {
		t.Fatalf("after focusing sales: %v", got)
	}

	// Closing a window is saved after the settle delay.
	a.windowClosed(3)
	if got := savedWindows(t, a); !slices.Contains(got, "/ws/ops") {
		t.Fatalf("close saved before the delay: %v", got)
	}
	time.Sleep(100 * time.Millisecond)
	if got := savedWindows(t, a); !slices.Equal(got, []string{"app", "/ws/sales"}) {
		t.Fatalf("after closing ops: %v", got)
	}
}

func TestQuittingKeepsEveryWindow(t *testing.T) {
	a := reopenApp(t)
	a.bindWindow(1, "window-1", &session{store: appStore{}})
	a.bindWindow(2, "window-2", folderSession("sales"))
	a.quitting.Store(true) // ShouldQuit, before the windows close
	a.windowClosed(1)
	a.windowClosed(2)
	time.Sleep(100 * time.Millisecond)
	if got := savedWindows(t, a); !slices.Equal(got, []string{"app", "/ws/sales"}) {
		t.Fatalf("quitting dropped windows: %v", got)
	}
}

func TestAWindowClosedJustBeforeQuittingStaysClosed(t *testing.T) {
	a := reopenApp(t)
	a.bindWindow(1, "window-1", &session{store: appStore{}})
	a.bindWindow(2, "window-2", folderSession("sales"))
	a.windowClosed(2) // ⌘W …
	a.beginQuit()     // … then ⌘Q, within the settle delay
	a.windowClosed(1)
	time.Sleep(100 * time.Millisecond)
	if got := savedWindows(t, a); !slices.Equal(got, []string{"app"}) {
		t.Fatalf("got %v", got)
	}
}

func TestClosingTheLastWindowKeepsIt(t *testing.T) {
	a := reopenApp(t)
	a.bindWindow(1, "window-1", &session{store: appStore{}})
	a.bindWindow(2, "window-2", folderSession("sales"))
	a.windowClosed(1)
	time.Sleep(100 * time.Millisecond)
	a.windowClosed(2) // closing the last window quits the app
	time.Sleep(100 * time.Millisecond)
	if got := savedWindows(t, a); !slices.Equal(got, []string{"/ws/sales"}) {
		t.Fatalf("got %v", got)
	}
}

func TestStartupStores(t *testing.T) {
	a := reopenApp(t)
	root := t.TempDir()
	sales, ops := filepath.Join(root, "sales"), filepath.Join(root, "ops")
	for _, d := range []string{sales, ops} {
		if _, err := openFolderStore(d); err != nil { // creates the workspace
			t.Fatal(err)
		}
	}
	keys := func(ss []store) (out []string) {
		for _, s := range ss {
			out = append(out, storeKey(s))
		}
		return out
	}
	// Resolve symlinks the way storeKey does (macOS temp dirs are symlinked).
	real := func(p string) string { r, _ := filepath.EvalSymlinks(p); return r }

	// No setting at all: app storage.
	if got := keys(a.startupStores()); !slices.Equal(got, []string{"app"}) {
		t.Fatalf("fresh: %v", got)
	}
	// Before several windows: the last workspace.
	_ = a.persist.SetSetting(settingLastWorkspace, sales)
	if got := keys(a.startupStores()); !slices.Equal(got, []string{real(sales)}) {
		t.Fatalf("last workspace: %v", got)
	}
	// Every window, in order; gone folders and duplicates skipped.
	b, _ := json.Marshal([]string{"app", filepath.Join(root, "gone"), ops, sales, ops})
	_ = a.persist.SetSetting(settingOpenWindows, string(b))
	if got := keys(a.startupStores()); !slices.Equal(got, []string{"app", real(ops), real(sales)}) {
		t.Fatalf("windows: %v", got)
	}
	// Everything gone: app storage.
	os.RemoveAll(sales)
	os.RemoveAll(ops)
	b, _ = json.Marshal([]string{sales, ops})
	_ = a.persist.SetSetting(settingOpenWindows, string(b))
	if got := keys(a.startupStores()); !slices.Equal(got, []string{"app"}) {
		t.Fatalf("all gone: %v", got)
	}
}
