package main

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
	"sql.garden/internal/appstate"
)

func TestTemplateLockDownStopsExtensions(t *testing.T) {
	e, err := openDuckTemplateEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.LockDown(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"autoinstall_known_extensions", "autoload_known_extensions", "enable_external_access"} {
		rows, err := e.Query(`SELECT current_setting('` + name + `')`)
		if err != nil || fmt.Sprint(rows) != "[[false]]" {
			t.Fatalf("%s = %v, %v", name, rows, err)
		}
	}
}

// A database that fails is not a mistake in the command line.
func TestDatabaseErrorsAreNotUsageErrors(t *testing.T) {
	dir := t.TempDir()
	orig := openState
	openState = func(string) (*appstate.DB, error) { return appstate.Open(dir, appstate.NewMemSecrets()) }
	t.Cleanup(func() { openState = orig })
	if code, _, stderr := runCLI("env", "create", "dev"); code != exitOK {
		t.Fatalf("create: %d %s", code, stderr)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TRIGGER broken BEFORE INSERT ON environments BEGIN SELECT RAISE(ABORT, 'disk is broken'); END`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("env", "create", "prod"); code != exitFailed {
		t.Fatalf("create on a broken database: %d %s", code, stderr)
	}
}
