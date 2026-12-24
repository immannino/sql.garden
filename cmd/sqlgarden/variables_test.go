package main

import (
	"strings"
	"testing"
)

func TestQueryVariables(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := runCLI("init", dir); code != 0 {
		t.Fatalf("init: %s", stderr)
	}
	code, stdout, stderr := runCLI("run", "-w", dir, "-f", "csv", "-e", "-- param: n int = 2\nSELECT @n AS n, $who AS who, $1 AS one", "-p", "who=a,b", "--param", "1=x")
	if code != 0 || !strings.Contains(stdout, `2,"a,b",x`) {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	for args, want := range map[string]string{"nope=1": `no variable "nope"`, "who": "name=value"} {
		if code, _, stderr := runCLI("run", "-w", dir, "-e", "SELECT @who", "-p", args); code != exitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", args, code, stderr)
		}
	}
	if code, _, stderr := runCLI("run", "-w", dir, "-e", "SELECT @who"); code != exitUsage || !strings.Contains(stderr, "set a value for who") {
		t.Errorf("missing: exit %d %s", code, stderr)
	}
	// A test runs with its defaults.
	if code, _, stderr := runCLI("new", "test", "-w", dir, "defaults", "--sql", "-- param: max int = 10\nSELECT 1 WHERE 1 > @max"); code != 0 {
		t.Fatalf("new test: %s", stderr)
	}
	if code, stdout, stderr := runCLI("test", "-w", dir); code != 0 {
		t.Fatalf("test: %d\n%s%s", code, stdout, stderr)
	}
}
