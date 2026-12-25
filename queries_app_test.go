package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"sql.garden/internal/workspace"
)

func TestSaveQueryFile(t *testing.T) {
	fs, err := openFolderStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{}
	a.sessions.active = &session{store: fs}
	file := filepath.Join(fs.dir, "queries", "db", "slow.sql")
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("-- name: Slow\n-- dialect: postgres\n-- connections: prod\nSELECT 1\n"), 0o644)
	if _, err := fs.LoadCanvasState(); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	got := a.ListQueryFiles(ctx)
	if len(got) != 1 || got[0].Catalog != "prod" || got[0].Schema != "" || got[0].SQL != "SELECT 1" {
		t.Fatalf("list: %+v", got)
	}
	if err := a.SaveQueryFile(ctx, got[0].Path, "SELECT 1", "SELECT 2"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "-- name: Slow\n-- dialect: postgres\n-- connections: prod\nSELECT 2\n" {
		t.Fatalf("saved: %q", b)
	}
	if changed := fs.outsideChanges(); len(changed) != 0 {
		t.Errorf("the app's own save looks like an outside edit: %v", changed)
	}
	// Changed elsewhere: not overwritten.
	os.WriteFile(file, []byte("SELECT 3\n"), 0o644)
	if err := a.SaveQueryFile(ctx, got[0].Path, "SELECT 2", "SELECT 4"); !errors.Is(err, workspace.ErrQueryChanged) {
		t.Errorf("stale save: %v", err)
	}
	for _, path := range []string{"queries/../garden.yml", "garden.yml", "queries/none.sql"} {
		if err := a.SaveQueryFile(ctx, path, "", "DROP TABLE x"); err == nil {
			t.Errorf("saved %s", path)
		}
	}
}
