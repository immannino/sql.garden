package main

import (
	"slices"
	"testing"
)

// A table saved without any canvas node (as samples and MCP materialize do)
// must come back after a restart, and a snapshot whose file has gone missing
// must be skipped without blocking the others.
func TestRestoreSavedTablesReloadsEverySnapshot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	pdb, err := newPersistenceDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pdb.close)

	before := newTestApp(t)
	useAppStore(before, pdb)
	if _, err := before.sess(bg).duck.Exec(`CREATE TABLE wx_daily AS SELECT range AS d FROM range(5)`); err != nil {
		t.Fatal(err)
	}
	if err := before.SaveTableData(bg, "wx_daily"); err != nil {
		t.Fatal(err)
	}
	if _, err := pdb.db.Exec(
		`INSERT INTO table_data (table_name, parquet_path, updated_at) VALUES ('gone', '/nonexistent/gone.parquet', 0)`,
	); err != nil {
		t.Fatal(err)
	}

	// Restart: a fresh in-memory DuckDB with the same persistence store.
	after := newTestApp(t)
	useAppStore(after, pdb)
	restored, err := after.RestoreSavedTables(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restored, []string{"wx_daily"}) {
		t.Fatalf("restored %v, want [wx_daily]", restored)
	}
	var n int
	if err := after.sess(bg).duck.QueryRow(`SELECT COUNT(*) FROM wx_daily`).Scan(&n); err != nil || n != 5 {
		t.Fatalf("wx_daily count = %d, err %v; want 5", n, err)
	}

	// Restoring again (e.g. a second load) replaces rather than failing.
	if _, err := after.RestoreSavedTables(bg); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreSavedTablesWithoutPersistence(t *testing.T) {
	a := newTestApp(t)
	restored, err := a.RestoreSavedTables(bg)
	if err != nil || len(restored) != 0 {
		t.Fatalf("got %v, %v; want empty, nil", restored, err)
	}
}

// useAppStore points a test app at persistence, as ServiceStartup does.
func useAppStore(a *App, pdb *PersistenceDB) {
	a.persist = pdb
	a.sess(bg).store = appStore{pdb}
}
