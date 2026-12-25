package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
)

func TestRunOnChecksItsTarget(t *testing.T) {
	useTestState(t)
	t.Setenv("PG_DSN", pgDSN)
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", dir},
		{"new", "query", "-w", dir, "local", "--sql", "SELECT 1"},
		{"connection", "add", "Prod DB", "--type", "postgres", "--from-env", "PG_DSN"},
	} {
		if code, _, stderr := runCLI(args...); code != 0 {
			t.Fatalf("%v: %s", args, stderr)
		}
	}
	for want, args := range map[string][]string{
		`no saved Postgres connection "nope" (have: Prod DB)`: {"run", "-e", "SELECT 1", "--on", "nope"},
		"leave out --on": {"run", "-w", dir, "local", "--on", "prod_db"},
	} {
		if code, _, stderr := runCLI(args...); code != exitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
}

// Set SQG_TEST_POSTGRES to a throwaway database to run this.
func TestRunOnPostgres(t *testing.T) {
	dsn := os.Getenv("SQG_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	useTestState(t)
	// Read-write, to check that the CLI reads only all the same.
	if code, _, stderr := runCLI("connection", "add", "Test", "--type", "postgres", "--read-write", "--from-env", "SQG_TEST_POSTGRES"); code != 0 {
		t.Fatal(stderr)
	}
	run := func(args ...string) (int, string, string) {
		return runCLI(append([]string{"run", "--on", "test"}, args...)...)
	}

	code, stdout, stderr := run("-f", "csv", "-p", "who=o'brien", "-e",
		`SELECT @who AS who, 1.50::numeric AS n, DATE '2026-01-02' AS d, '{"a":[1]}'::jsonb AS j, NULL::int AS z`)
	if code != 0 || !strings.Contains(stdout, `o'brien,1.5,2026-01-02,"{""a"":[1]}",`) {
		t.Fatalf("values: %d\n%s%s", code, stdout, stderr)
	}
	code, stdout, stderr = run("--limit", "2", "-e", "SELECT generate_series(1, 1000000) AS i")
	if code != 0 || strings.Count(stdout, "\n") != 4 || !strings.Contains(stderr, "first 2 rows") {
		t.Fatalf("limit: %d\n%s%s", code, stdout, stderr)
	}
	for _, sql := range []string{"CREATE TABLE sqg_cli_no (i int)", "COMMIT; CREATE TABLE sqg_cli_no (i int)"} {
		if code, _, stderr := run("-e", sql); code != exitFailed {
			t.Errorf("%s: exit %d %s", sql, code, stderr)
		}
	}
	if _, stdout, _ := run("-f", "csv", "-e", "SELECT to_regclass('sqg_cli_no') IS NULL AS absent"); !strings.Contains(stdout, "true") {
		t.Errorf("a write got through: %s", stdout)
	}
	// The password isn't echoed when connecting fails.
	t.Setenv("BAD_DSN", "postgres://u:hunter2-secret@127.0.0.1:1/x?connect_timeout=2")
	runCLI("connection", "add", "Down", "--type", "postgres", "--from-env", "BAD_DSN")
	if code, _, stderr := runCLI("run", "--on", "down", "-e", "SELECT 1"); code != exitFailed || strings.Contains(stderr, "hunter2") {
		t.Errorf("down: %d %s", code, stderr)
	}
}

// A card whose SQL the app sends to the server runs there with --on, and never
// without it.
func TestRunServerCard(t *testing.T) {
	useTestState(t)
	dir := filepath.Join(t.TempDir(), "w")
	nodes := workspace.NodesFromActions([]workspace.CanvasAction{{
		Type: "query", NodeID: "q", Name: "live", SQL: "SELECT current_setting('transaction_read_only') AS ro",
		Connection: &workspace.Connection{Catalog: "prod"},
	}})
	st := workspace.State{Version: 2, ActiveCanvasID: "a", Canvases: []workspace.Canvas{{ID: "a", Name: "A", Nodes: nodes}}}
	if err := workspace.Write(dir, st, workspace.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("run", "-w", dir, "live"); code != exitFailed || !strings.Contains(stderr, "--on") {
		t.Fatalf("without --on: %d %s", code, stderr)
	}
	if os.Getenv("SQG_TEST_POSTGRES") == "" {
		return
	}
	runCLI("connection", "add", "Test", "--type", "postgres", "--read-write", "--from-env", "SQG_TEST_POSTGRES")
	if code, stdout, stderr := runCLI("run", "-w", dir, "live", "--on", "Test", "-f", "csv"); code != 0 || stdout != "ro\non\n" {
		t.Fatalf("with --on: %d %q %s", code, stdout, stderr)
	}
}
