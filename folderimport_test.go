package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/marcboeker/go-duckdb"
)

func TestFolderImport(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	// Brackets and a quote in the path: DuckDB must not read them as a pattern.
	dir := filepath.Join(t.TempDir(), "it's [1] data")
	write := func(rel, query string) {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		tmp := filepath.Join(t.TempDir(), "f.parquet")
		if _, err := db.ExecContext(ctx, fmt.Sprintf("COPY (%s) TO '%s' (FORMAT parquet)", query, tmp)); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	write("year=2024/part-0.parquet", "SELECT 1 AS id")
	write("year=2025/part-0.parquet", "SELECT 2 AS id, 'x' AS extra")
	for _, skipped := range []string{"_SUCCESS", ".DS_Store", "_temporary/0/part.parquet", "notes.md"} {
		path := filepath.Join(dir, skipped)
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	files, format, err := scanDataFolder(dir)
	if err != nil || len(files) != 2 || format != "parquet" {
		t.Fatalf("scan = %v, %q, %v; want 2 parquet files", files, format, err)
	}
	var rows, years, extras int
	q := "SELECT count(*), sum(year), count(extra) FROM " + folderReadFn(files, format)
	if err := db.QueryRowContext(ctx, q).Scan(&rows, &years, &extras); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || years != 4049 || extras != 1 {
		t.Fatalf("rows=%d years=%d extras=%d", rows, years, extras)
	}

	if err := os.WriteFile(filepath.Join(dir, "other.csv"), []byte("id\n3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, format, _ := scanDataFolder(dir); format != "" {
		t.Fatalf("mixed folder has format %q", format)
	}
}

func TestFolderViewSQLReadsFilesAddedLater(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "events [2026]")
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.csv", "n\n1\n")
	a := newTestApp(t)
	query, err := a.FolderViewSQL(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE VIEW v AS " + query); err != nil {
		t.Fatal(err, query)
	}
	write("year=2026/b.csv", "n\n2\n")
	var total int
	if err := db.QueryRow("SELECT sum(n) FROM v").Scan(&total); err != nil || total != 3 {
		t.Fatalf("total %d, err %v (%s)", total, err, query)
	}
}
