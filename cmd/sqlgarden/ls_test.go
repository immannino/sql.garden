package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", dir},
		{"new", "query", "-w", dir, "by region", "--sql", "-- param: min int = 1\nSELECT @min"},
		{"new", "test", "-w", dir, "none", "--sql", "SELECT 1 WHERE false"},
	} {
		if code, _, stderr := runCLI(args...); code != 0 {
			t.Fatalf("%v: %s", args, stderr)
		}
	}
	code, stdout, stderr := runCLI("ls", dir)
	if code != 0 || !strings.Contains(stdout, "by region") || !strings.Contains(stdout, "none") || !strings.Contains(stdout, "min") {
		t.Fatalf("ls: %d\n%s%s", code, stdout, stderr)
	}
	var cards []card
	code, stdout, _ = runCLI("list", "-w", dir, "--kind", "query", "--json")
	if code != 0 || json.Unmarshal([]byte(stdout), &cards) != nil || len(cards) != 1 ||
		cards[0].ID == "" || len(cards[0].Variables) != 1 || cards[0].Variables[0].Name != "min" {
		t.Fatalf("ls --json: %d %s", code, stdout)
	}
	if code, _, _ := runCLI("ls", dir, "--canvas", "nope"); code != exitUsage {
		t.Errorf("unknown canvas: exit %d", code)
	}
}

func TestQueryFiles(t *testing.T) {
	useTestState(t)
	dir := t.TempDir()
	if code, _, stderr := runCLI("init", dir); code != 0 {
		t.Fatal(stderr)
	}
	os.MkdirAll(filepath.Join(dir, "queries", "db"), 0o755)
	for name, text := range map[string]string{
		"queries/db/slow.sql": "-- name: Slow ones\n-- dialect: postgres\n-- canvas: main\nSELECT 1",
		"queries/local.sql":   "-- param: n int = 7\nSELECT @n AS n",
	} {
		os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644)
	}

	var cards []card
	code, stdout, stderr := runCLI("ls", dir, "--json")
	if code != 0 || json.Unmarshal([]byte(stdout), &cards) != nil || len(cards) != 2 {
		t.Fatalf("ls: %d %s %s", code, stdout, stderr)
	}
	for _, ref := range []string{"local", "queries/local.sql"} {
		if code, stdout, stderr := runCLI("run", "-w", dir, "-f", "csv", ref); code != 0 || stdout != "n\n7\n" {
			t.Errorf("run %s: %d %q %s", ref, code, stdout, stderr)
		}
	}
	// Postgres SQL never runs on local tables.
	for _, ref := range []string{"db/slow", "Slow ones"} {
		if code, _, stderr := runCLI("run", "-w", dir, ref); code != exitFailed || !strings.Contains(stderr, "--on") {
			t.Errorf("run %s: %d %s", ref, code, stderr)
		}
	}
	if code, stdout, _ := runCLI("lint", dir); code != 0 {
		t.Errorf("lint: %s", stdout)
	}
}
