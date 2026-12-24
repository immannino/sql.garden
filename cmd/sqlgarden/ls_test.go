package main

import (
	"encoding/json"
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
