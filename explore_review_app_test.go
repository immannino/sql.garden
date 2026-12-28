package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

func writeExploreTab(t *testing.T, dir, query string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "explore"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"id": "t1", "name": "Sales",
		"tree":  map[string]any{"kind": "pane", "id": "p1", "view": "query"},
		"panes": map[string]any{"p1": map[string]any{"sql": query}}})
	// JSON is YAML, so this is a tab file as a teammate might commit it.
	if err := os.WriteFile(filepath.Join(dir, "explore", "sales.yml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExploreSQLWaitsForReview(t *testing.T) {
	a := trustTestApp(t)
	db, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a.persist = db

	// A folder whose only SQL is in a tab isn't opened unseen.
	dir := filepath.Join(t.TempDir(), "theirs")
	if err := workspace.Init(dir, "theirs"); err != nil {
		t.Fatal(err)
	}
	writeExploreTab(t, dir, "SELECT * FROM read_text('/etc/hosts')")
	if info, err := a.OpenWorkspacePath(bg, dir); err != nil || info.Kind != "" {
		t.Fatalf("opened without review: %+v, %v", info, err)
	}
	r := a.TakeWorkspaceReview()
	if r == nil || !strings.Contains(r.State, "read_text") {
		t.Fatalf("review = %+v", r)
	}
	if info, err := a.ApproveWorkspaceReview(bg, r.ID); err != nil || info.Kind != "folder" {
		t.Fatalf("approve: %+v, %v", info, err)
	}

	// SQL pulled into a tab later is shown before it can run.
	writeExploreTab(t, dir, "COPY (SELECT 1) TO '/tmp/x'")
	state, err := a.LoadCanvasState(bg)
	if err != nil {
		t.Fatal(err)
	}
	if changed := a.UnapprovedSQL(bg, state); !strings.Contains(changed, "COPY") {
		t.Fatalf("changed = %q", changed)
	}
}
