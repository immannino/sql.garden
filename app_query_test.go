package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/marcboeker/go-duckdb"
)

// bg is a call that doesn't come from a window (like MCP): it uses the active session.
var bg = context.Background()

func newTestApp(t *testing.T) *App {
	t.Helper()
	s, err := newSession(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.close() })
	a := &App{ctx: context.Background()}
	a.setActive(s)
	return a
}

func TestQueryReturnsAllRows(t *testing.T) {
	a := newTestApp(t)
	r, err := a.Query(bg, "SELECT range AS n FROM range(10)")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 10 || r.RowCount != 10 || r.Truncated {
		t.Fatalf("got %d rows, rowCount %d, truncated %v", len(r.Rows), r.RowCount, r.Truncated)
	}
}

func TestQueryPreviewTruncatesButCountsAll(t *testing.T) {
	a := newTestApp(t)
	r, err := a.QueryPreview(bg, "SELECT range AS n, 'x' AS s FROM range(10)", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 3 || r.RowCount != 10 || !r.Truncated {
		t.Fatalf("got %d rows, rowCount %d, truncated %v", len(r.Rows), r.RowCount, r.Truncated)
	}
	if got := r.Rows[2]["n"]; got != int64(2) && got != 2 && got != float64(2) {
		t.Fatalf("third row n = %v (%T)", got, got)
	}
	if len(r.Columns) != 2 || len(r.ColumnTypes) != 2 {
		t.Fatalf("columns %v types %v", r.Columns, r.ColumnTypes)
	}
}

func TestQueryPreviewUnderLimitIsNotTruncated(t *testing.T) {
	a := newTestApp(t)
	r, err := a.QueryPreview(bg, "SELECT range AS n FROM range(3)", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 3 || r.RowCount != 3 || r.Truncated {
		t.Fatalf("got %d rows, rowCount %d, truncated %v", len(r.Rows), r.RowCount, r.Truncated)
	}
}

func TestQueryPreviewRejectsNonPositiveLimit(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.QueryPreview(bg, "SELECT 1", 0); err == nil {
		t.Fatal("expected error for maxRows = 0")
	}
}

func TestQueryReturnsColumnTypes(t *testing.T) {
	a := newTestApp(t)
	r, err := a.Query(bg, "SELECT 1::INTEGER AS i, 'a'::VARCHAR AS s")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ColumnTypes) != 2 || r.ColumnTypes[0] != "INTEGER" || r.ColumnTypes[1] != "VARCHAR" {
		t.Fatalf("columnTypes = %v", r.ColumnTypes)
	}
}

func TestQuerySendsDecimalsAsNumbers(t *testing.T) {
	a := newTestApp(t)
	r, err := a.Query(bg, "SELECT ROUND(12.345, 2) AS d, 1.5::DECIMAL(10,2) AS e")
	if err != nil {
		t.Fatal(err)
	}
	if d, e := r.Rows[0]["d"], r.Rows[0]["e"]; d != 12.35 || e != 1.5 {
		t.Fatalf("got d=%#v e=%#v", d, e)
	}
}

// A query can be pointed at an attached database, and only that query is.
func TestQueryPreviewIn(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	other := filepath.Join(t.TempDir(), "other.duckdb")
	for _, q := range []string{
		"ATTACH '" + other + "' AS \"my db\"",
		`CREATE SCHEMA "my db".sales`,
		`CREATE TABLE "my db".sales.orders AS SELECT 7 AS id`,
		`CREATE TABLE local_only AS SELECT 7 AS id`,
	} {
		if _, err := a.Query(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	join := "SELECT count(*) AS n FROM orders JOIN local_only USING (id)"
	r, err := a.QueryPreviewIn(ctx, "my db", "sales", join, 10)
	if err != nil || r.RowCount != 1 {
		t.Fatalf("targeted query: %+v %v", r, err)
	}
	if _, err := a.Query(ctx, "SELECT * FROM orders"); err == nil {
		t.Fatal("the search path stayed changed")
	}
	if _, err := a.QueryPreviewIn(ctx, "my db", "sales", "SELECT * FROM nope", 10); err == nil {
		t.Fatal("want an error for a missing table")
	}
	if _, err := a.Query(ctx, "SELECT * FROM orders"); err == nil {
		t.Fatal("the search path stayed changed after a failed query")
	}
	if _, err := a.QueryPreviewIn(ctx, "gone", "main", "SELECT 1", 10); err == nil || !strings.Contains(err.Error(), "isn't connected") {
		t.Fatalf("missing connection: %v", err)
	}
}

// Cancelling a call stops its query and leaves the session usable.
func TestQueryCancel(t *testing.T) {
	a := newTestApp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := a.QueryPreview(ctx, "SELECT count(*) FROM range(1000000000000) t(i) WHERE i % 7 = 3", 10)
	if err == nil {
		t.Fatal("want an error from a cancelled query")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("cancelling took %s: %v", took, err)
	}
	if r, err := a.QueryPreview(bg, "SELECT 1 AS n", 10); err != nil || r.RowCount != 1 {
		t.Fatalf("after cancelling: %+v %v", r, err)
	}
}

// Column profile SELECTs run cleanly against local tables even when the engine is locked (template session).
func TestColumnProfileQueriesInLockedSession(t *testing.T) {
	a := newTestApp(t)
	if err := a.Exec(bg, `CREATE TABLE "my ""tbl""" AS SELECT * FROM (VALUES
		(10.0::DOUBLE, DATE '2024-01-01', TIMESTAMP '2024-01-01 08:00:00', 'alpha'),
		(20.0::DOUBLE, DATE '2024-01-05', TIMESTAMP '2024-01-01 12:00:00', 'beta'),
		(30.0::DOUBLE, DATE '2024-01-10', TIMESTAMP '2024-01-02 18:00:00', 'alpha'),
		('NaN'::DOUBLE, NULL, NULL, NULL),
		('Infinity'::DOUBLE, DATE '2024-01-10', TIMESTAMP '2024-01-02 18:00:00', '')
	) t("price ""usd""", "day", "ts", "label")`); err != nil {
		t.Fatal(err)
	}
	if err := lockEngine(bg, a.sess(bg).duck); err != nil {
		t.Fatal(err)
	}

	// Numeric summary + top values + histogram (must filter NaN/Infinity cleanly)
	sumRes, err := a.Query(bg, `SELECT COUNT(*) AS total_rows, COUNT(*) - COUNT("price ""usd""") AS null_count, COUNT(DISTINCT "price ""usd""") AS distinct_count, CAST(MIN("price ""usd""") AS VARCHAR) AS min_val, CAST(MAX("price ""usd""") AS VARCHAR) AS max_val, AVG(CAST("price ""usd""" AS DOUBLE)) AS mean_val FROM "my ""tbl"""`)
	if err != nil || sumRes.RowCount != 1 {
		t.Fatalf("numeric summary: %+v %v", sumRes, err)
	}
	topRes, err := a.Query(bg, `SELECT CAST("label" AS VARCHAR) AS value, COUNT(*) AS count FROM "my ""tbl""" WHERE "label" IS NOT NULL GROUP BY "label" ORDER BY count DESC, value ASC LIMIT 10`)
	if err != nil || topRes.RowCount != 3 || topRes.Rows[0]["value"] != "alpha" {
		t.Fatalf("top values: %+v %v", topRes, err)
	}
	numHist, err := a.Query(bg, `WITH vals AS (SELECT CAST("price ""usd""" AS DOUBLE) AS v FROM "my ""tbl""" WHERE "price ""usd""" IS NOT NULL AND isfinite(CAST("price ""usd""" AS DOUBLE))), bounds AS (SELECT MIN(v) AS lo, MAX(v) AS hi FROM vals) SELECT CASE WHEN b.hi = b.lo THEN 0 ELSE LEAST(GREATEST(CAST(FLOOR(((vals.v - b.lo) / (b.hi - b.lo)) * 12) AS INTEGER), 0), 11) END AS bucket, COUNT(*) AS count, b.lo AS range_min, b.hi AS range_max FROM vals, bounds b WHERE b.lo IS NOT NULL GROUP BY bucket, b.lo, b.hi ORDER BY bucket`)
	if err != nil || numHist.RowCount == 0 {
		t.Fatalf("numeric histogram: %+v %v", numHist, err)
	}

	// Date and timestamp histograms via EPOCH
	for _, col := range []string{`"day"`, `"ts"`} {
		q := `WITH vals AS (SELECT CAST(EPOCH(` + col + `) AS DOUBLE) AS v FROM "my ""tbl""" WHERE ` + col + ` IS NOT NULL AND isfinite(CAST(EPOCH(` + col + `) AS DOUBLE))), bounds AS (SELECT MIN(v) AS lo, MAX(v) AS hi FROM vals) SELECT CASE WHEN b.hi = b.lo THEN 0 ELSE LEAST(GREATEST(CAST(FLOOR(((vals.v - b.lo) / (b.hi - b.lo)) * 12) AS INTEGER), 0), 11) END AS bucket, COUNT(*) AS count, b.lo AS range_min, b.hi AS range_max FROM vals, bounds b WHERE b.lo IS NOT NULL GROUP BY bucket, b.lo, b.hi ORDER BY bucket`
		r, err := a.Query(bg, q)
		if err != nil || r.RowCount == 0 {
			t.Fatalf("date histogram %s: %+v %v", col, r, err)
		}
	}
}
