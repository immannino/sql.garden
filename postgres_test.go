package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"sql.garden/internal/appstate"
)

// These need a throwaway Postgres: SQG_TEST_POSTGRES=postgres://… go test.
func pgTestServer(t *testing.T, readOnly bool) *pgServer {
	t.Helper()
	dsn := os.Getenv("SQG_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	s := &pgServer{dsn: dsn, readOnly: readOnly}
	t.Cleanup(s.close)
	return s
}

func TestPostgresQueryStopsAtTheLimit(t *testing.T) {
	s := pgTestServer(t, true)
	r, err := s.query(bg, "SELECT g FROM generate_series(1, 100000000) g", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Rows) != 3 || r.RowCount != 3 || !r.More || !r.Truncated {
		t.Fatalf("%+v", r)
	}
	// The pool still works after a query was cut short.
	r, err = s.query(bg, "SELECT 1 AS n", 3)
	if err != nil || r.More || r.RowCount != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestPostgresValues(t *testing.T) {
	s := pgTestServer(t, true)
	r, err := s.query(bg, `SELECT 1.5::numeric AS n, 'NaN'::float8 AS nan, '6f9619ff-8b86-d011-b42d-00c04fc964ff'::uuid AS u,
		interval '1 day' AS i, ARRAY[1,2] AS a, '{"k":1}'::jsonb AS j, NULL::text AS z`, 10)
	if err != nil {
		t.Fatal(err)
	}
	row := r.Rows[0]
	if row["n"] != 1.5 || row["nan"] != "NaN" || row["u"] != "6f9619ff-8b86-d011-b42d-00c04fc964ff" || row["z"] != nil {
		t.Fatalf("%#v", row)
	}
	if r.ColumnTypes[0] != "DECIMAL" || r.ColumnTypes[5] != "JSON" {
		t.Fatalf("%v", r.ColumnTypes)
	}
}

func TestPostgresReadOnlyHolds(t *testing.T) {
	writable := pgTestServer(t, false)
	if _, err := writable.query(bg, "CREATE TABLE IF NOT EXISTS sqg_ro (n int)", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = writable.query(context.Background(), "DROP TABLE sqg_ro", 0) })
	s := pgTestServer(t, true)
	for _, q := range []string{
		"INSERT INTO sqg_ro VALUES (1)",
		"SELECT 1; INSERT INTO sqg_ro VALUES (1)",
		"COMMIT; INSERT INTO sqg_ro VALUES (1)",
		"WITH x AS (INSERT INTO sqg_ro VALUES (1) RETURNING n) SELECT * FROM x",
	} {
		if _, err := s.query(bg, q, 10); err == nil {
			t.Errorf("%q ran on a read-only connection", q)
		}
	}
	// Changing the default for the session doesn't carry over either.
	_, _ = s.query(bg, "SET default_transaction_read_only = off", 0)
	_, _ = s.query(bg, "INSERT INTO sqg_ro VALUES (1)", 0)
	r, err := writable.query(bg, "SELECT * FROM sqg_ro", 0)
	if err != nil || r.RowCount != 0 {
		t.Fatalf("rows written: %d %v", r.RowCount, err)
	}
}

func TestPostgresWritesCommitAndCancelStops(t *testing.T) {
	s := pgTestServer(t, false)
	_, _ = s.query(bg, "DROP TABLE IF EXISTS sqg_w", 0)
	t.Cleanup(func() { _, _ = s.query(context.Background(), "DROP TABLE sqg_w", 0) })
	if _, err := s.query(bg, "CREATE TABLE sqg_w AS SELECT 1 AS n WHERE false", 0); err != nil {
		t.Fatal(err)
	}
	// More rows returned than shown: the write must still happen in full.
	r, err := s.query(bg, "INSERT INTO sqg_w SELECT generate_series(1, 20) RETURNING n", 5)
	if err != nil || r.RowCount != 20 || len(r.Rows) != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ = s.query(bg, "SELECT count(*) AS c FROM sqg_w", 0); r.Rows[0]["c"] != int64(20) {
		t.Fatalf("committed %v", r.Rows[0]["c"])
	}
	ctx, cancel := context.WithTimeout(bg, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := s.query(ctx, "SELECT pg_sleep(20)", 0); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("not cancelled: %v after %v", err, time.Since(start))
	}
	r, _ = s.query(bg, "SELECT count(*) AS c FROM pg_stat_activity WHERE query = 'SELECT pg_sleep(20)' AND state = 'active'", 0)
	if r.Rows[0]["c"] != int64(0) {
		t.Fatal("still running on the server")
	}
}

func TestConnectRegistersAPostgresServer(t *testing.T) {
	dsn := os.Getenv("SQG_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	a := newTestApp(t)
	alias, err := a.connect(bg, appstate.Connection{Name: "live db", Type: "postgres", DSN: dsn, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.QueryPreviewIn(bg, alias, "", "SELECT current_setting('transaction_read_only') AS ro", 1)
	if err != nil || r.Rows[0]["ro"] != "on" {
		t.Fatalf("%+v %v", r, err)
	}
	if err := a.DisconnectNamed(bg, "live db", "postgres"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.QueryPreviewIn(bg, alias, "", "SELECT 1", 1); err == nil || !strings.Contains(err.Error(), "isn't connected") {
		t.Fatalf("after disconnect: %v", err)
	}
}
