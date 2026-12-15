package main

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/marcboeker/go-duckdb"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return &App{ctx: context.Background(), duck: db}
}

func TestQueryReturnsAllRows(t *testing.T) {
	a := newTestApp(t)
	r, err := a.Query("SELECT range AS n FROM range(10)")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 10 || r.RowCount != 10 || r.Truncated {
		t.Fatalf("got %d rows, rowCount %d, truncated %v", len(r.Rows), r.RowCount, r.Truncated)
	}
}

func TestQueryPreviewTruncatesButCountsAll(t *testing.T) {
	a := newTestApp(t)
	r, err := a.QueryPreview("SELECT range AS n, 'x' AS s FROM range(10)", 3)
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
	r, err := a.QueryPreview("SELECT range AS n FROM range(3)", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 3 || r.RowCount != 3 || r.Truncated {
		t.Fatalf("got %d rows, rowCount %d, truncated %v", len(r.Rows), r.RowCount, r.Truncated)
	}
}

func TestQueryPreviewRejectsNonPositiveLimit(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.QueryPreview("SELECT 1", 0); err == nil {
		t.Fatal("expected error for maxRows = 0")
	}
}

func TestQueryReturnsColumnTypes(t *testing.T) {
	a := newTestApp(t)
	r, err := a.Query("SELECT 1::INTEGER AS i, 'a'::VARCHAR AS s")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ColumnTypes) != 2 || r.ColumnTypes[0] != "INTEGER" || r.ColumnTypes[1] != "VARCHAR" {
		t.Fatalf("columnTypes = %v", r.ColumnTypes)
	}
}
