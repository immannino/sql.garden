package main

import (
	"os"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
)

func TestServerTable(t *testing.T) {
	dsn := os.Getenv("SQG_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	a := newTestApp(t)
	alias, err := a.connect(bg, appstate.Connection{Name: "srv", Type: "postgres", DSN: dsn, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	query := `SELECT g::int AS id, (g * 1.5)::numeric(10,2) AS amount, g::numeric AS loose, g % 2 = 0 AS even,
		timestamptz '2024-03-01 12:30:00+02' AS at, date '2024-03-01' AS day, 'NaN'::float8 AS nan,
		ARRAY[g] AS list, '{"a":1}'::jsonb AS j, NULL::text AS nothing, 1 AS dup, 2 AS dup
		FROM generate_series(1, 3000) g`
	n, err := a.MaterializeServer(bg, alias, "recent orders", query, false)
	if err != nil || n != 3000 {
		t.Fatalf("%d %v", n, err)
	}
	r, err := a.Query(bg, `SELECT typeof(id), typeof(amount), typeof(loose), typeof(even), typeof(at) AS ta, typeof(day) AS td,
		amount + 0 AS a, CAST(at AS VARCHAR) AS e, nothing, dup, dup_2 FROM "recent orders" WHERE id = 2`)
	if err != nil {
		t.Fatal(err)
	}
	row := r.Rows[0]
	for col, want := range map[string]any{
		"typeof(id)": "INTEGER", "typeof(amount)": "DECIMAL(10,2)", "typeof(loose)": "DOUBLE",
		"typeof(even)": "BOOLEAN", "ta": "TIMESTAMP WITH TIME ZONE", "td": "DATE",
		"a": 3.0, "e": "2024-03-01 10:30:00+00", "nothing": nil,
	} {
		if row[col] != want {
			t.Errorf("%s = %#v, want %#v", col, row[col], want)
		}
	}

	// Kept unless asked, or the query changes.
	if _, err := a.Query(bg, `DELETE FROM "recent orders" WHERE id > 1`); err != nil {
		t.Fatal(err)
	}
	count := func() int64 {
		r, err := a.Query(bg, `SELECT count(*) AS c FROM "recent orders"`)
		if err != nil {
			t.Fatal(err)
		}
		return r.Rows[0]["c"].(int64)
	}
	if _, err := a.MaterializeServer(bg, alias, "recent orders", query, false); err != nil || count() != 1 {
		t.Fatalf("refilled without being asked: %v", err)
	}
	if _, err := a.MaterializeServer(bg, alias, "recent orders", query, true); err != nil || count() != 3000 {
		t.Fatalf("not refreshed: %v", err)
	}

	// Too many rows, or a failing query, leaves the table as it was.
	old := maxServerTableRows
	maxServerTableRows = 10
	defer func() { maxServerTableRows = old }()
	if _, err := a.MaterializeServer(bg, alias, "recent orders", query+" LIMIT 11", true); err == nil || !strings.Contains(err.Error(), "more than 10 rows") {
		t.Fatalf("cap: %v", err)
	}
	if count() != 3000 {
		t.Fatal("the old table was lost")
	}

	// Someone else's table is never replaced or dropped.
	if _, err := a.Query(bg, "CREATE TABLE mine AS SELECT 1 AS n"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.MaterializeServer(bg, alias, "Mine", "SELECT 2 AS n", true); err == nil {
		t.Fatal("replaced a table it didn't make")
	}
	if err := a.DropServerTable(bg, "mine"); err != nil || !a.tableExists(bg, "mine") {
		t.Fatalf("dropped: %v", err)
	}
	if err := a.DropServerTable(bg, "recent orders"); err != nil || a.tableExists(bg, "recent orders") {
		t.Fatalf("not dropped: %v", err)
	}
}
