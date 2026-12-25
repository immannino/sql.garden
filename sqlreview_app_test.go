package main

import (
	"errors"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
)

// A trusted folder whose files bring new SQL (as a git pull would) is held
// until it's approved.
func TestChangedSQLWaitsForReview(t *testing.T) {
	a := trustTestApp(t)
	db, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a.persist = db

	dir := someoneElses(t, "SELECT 1")
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.trustWorkspace(fs.dir) // trusted before SQL was recorded
	if info, err := a.OpenWorkspacePath(bg, dir); err != nil || info.Kind != "folder" {
		t.Fatalf("open: %+v, %v", info, err)
	}
	load := func() (string, string) {
		t.Helper()
		state, err := a.LoadCanvasState(bg)
		if err != nil {
			t.Fatal(err)
		}
		return state, a.UnapprovedSQL(bg, state)
	}

	state, changed := load()
	if changed != "" {
		t.Fatalf("what's there at first is the baseline, got %s", changed)
	}

	// What the user saves from the app isn't asked about.
	mine := strings.Replace(state, "SELECT 1", "SELECT 2", 1)
	if err := a.SaveCanvasState(bg, mine); err != nil {
		t.Fatal(err)
	}
	if _, changed := load(); changed != "" {
		t.Fatalf("own edit: %s", changed)
	}

	writeQuery(t, dir, "SELECT * FROM read_text('/etc/hosts')")
	pulled, changed := load()
	if !strings.Contains(changed, "read_text") {
		t.Fatalf("changed = %q", changed)
	}
	if err := a.SaveCanvasState(bg, mine); !errors.Is(err, errSQLUnderReview) {
		t.Fatalf("an old canvas was saved over the pulled one: %v", err)
	}

	a.ApproveSQL(bg, pulled, false)
	if _, changed := load(); changed != "" {
		t.Fatalf("after approving: %s", changed)
	}
	// Going back to SQL already seen doesn't ask again.
	writeQuery(t, dir, "SELECT 2")
	if _, changed := load(); changed != "" {
		t.Fatalf("seen before: %s", changed)
	}

	writeQuery(t, dir, "SELECT 3")
	three, changed := load()
	if changed == "" {
		t.Fatal("want a review")
	}
	a.ApproveSQL(bg, three, true)
	writeQuery(t, dir, "SELECT 4")
	if _, changed := load(); changed != "" {
		t.Fatalf("asked after 'don't ask again': %s", changed)
	}
}

func TestCodeKeys(t *testing.T) {
	base := map[string]any{"kind": "query", "sql": "SELECT 1", "name": "a", "x": 1.0}
	with := func(k string, v any) map[string]any {
		n := map[string]any{}
		for key, val := range base {
			n[key] = val
		}
		n[k] = v
		return n
	}
	same := func(a, b map[string]any) bool {
		return strings.Join(codeKeys(a), ",") == strings.Join(codeKeys(b), ",")
	}
	if !same(base, with("x", 50.0)) || !same(base, with("name", "b")) {
		t.Error("moving or renaming a card changed its code")
	}
	if same(base, with("connection", map[string]any{"catalog": "prod"})) {
		t.Error("pointing a query at another database went unnoticed")
	}
	if same(base, with("refreshInterval", 5.0)) {
		t.Error("putting a query on a timer went unnoticed")
	}
	if same(base, with("interval", 5.0)) {
		t.Error("putting code on a timer went unnoticed")
	}
}
