package main

import (
	"slices"
	"testing"

	"sql.garden/internal/appstate"
)

func TestChangesData(t *testing.T) {
	for sql, want := range map[string]bool{
		"SELECT * FROM t":                       false,
		"-- INSERT later\nSELECT 1":             false,
		"SELECT 'update' AS word":               true, // errs on the side of saving
		"INSERT INTO t VALUES (1)":              true,
		"update t set a = 1":                    true,
		"WITH x AS (SELECT 1) DELETE FROM t":    true,
		"ALTER TABLE t ADD COLUMN b INT":        true,
		"CREATE OR REPLACE TABLE t AS SELECT 1": true,
		"CREATE TABLE t2 AS SELECT 1":           false,
		"/* DELETE */ SELECT count(*) FROM t":   false,
	} {
		if got := changesData(sql); got != want {
			t.Errorf("changesData(%q) = %v, want %v", sql, got, want)
		}
	}
}

func TestTablesNamed(t *testing.T) {
	saved := []string{"orders", "order_items", "My Table"}
	for sql, want := range map[string][]string{
		"INSERT INTO orders VALUES (1)":                {"orders"},
		"UPDATE ORDER_ITEMS SET q = 2":                 {"order_items"},
		`DELETE FROM "My Table" WHERE x`:               {"My Table"},
		"UPDATE orders_archive SET a = 1":              nil,
		"INSERT INTO t SELECT * FROM orders -- orders": {"orders"},
		"UPDATE t SET a = 1 -- touches orders":         nil,
	} {
		if got := tablesNamed(sql, saved); !slices.Equal(got, want) {
			t.Errorf("tablesNamed(%q) = %v, want %v", sql, got, want)
		}
	}
}

// An edit to a saved table must be there after a restart.
func TestSavedTableEditsSurviveRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	pdb, err := appstate.OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pdb.Close)

	before := newTestApp(t)
	useAppStore(before, pdb)
	if err := before.Exec(bg, `CREATE TABLE orders AS SELECT range AS id FROM range(3)`); err != nil {
		t.Fatal(err)
	}
	if err := before.SaveTableData(bg, "orders"); err != nil {
		t.Fatal(err)
	}
	if err := before.Exec(bg, `INSERT INTO orders VALUES (10), (11)`); err != nil {
		t.Fatal(err)
	}
	if _, err := before.Query(bg, `DELETE FROM orders WHERE id = 0`); err != nil {
		t.Fatal(err)
	}
	if _, err := before.QueryPreview(bg, `ALTER TABLE orders ADD COLUMN note VARCHAR DEFAULT 'x'`, 10); err != nil {
		t.Fatal(err)
	}
	// A table that was never saved stays unsaved.
	if err := before.Exec(bg, `CREATE TABLE scratch AS SELECT 1 AS a; INSERT INTO scratch VALUES (2)`); err != nil {
		t.Fatal(err)
	}

	after := newTestApp(t)
	useAppStore(after, pdb)
	restored, err := after.RestoreSavedTables(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restored, []string{"orders"}) {
		t.Fatalf("restored %v, want [orders]", restored)
	}
	r, err := after.Query(bg, `SELECT list(id ORDER BY id)::VARCHAR AS ids, min(note) AS note FROM orders`)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Rows[0]["ids"]; got != "[1, 2, 10, 11]" {
		t.Errorf("ids after restart = %v, want [1, 2, 10, 11]", got)
	}
	if got := r.Rows[0]["note"]; got != "x" {
		t.Errorf("note after restart = %v, want x", got)
	}
}
