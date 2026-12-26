package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewChartReadsAQueryOnItsCanvas(t *testing.T) {
	ws := filepath.Join(t.TempDir(), "ws")
	for _, args := range [][]string{
		{"init", ws},
		{"new", "canvas", "-w", ws, "Other"},
		{"new", "query", "q1", "-w", ws},
	} {
		if code, _, errOut := runCLI(args...); code != exitOK {
			t.Fatalf("%v: %d %s", args, code, errOut)
		}
	}
	code, _, errOut := runCLI("new", "chart", "c1", "-w", ws, "--source", "q1", "--canvas", "other")
	if code == exitOK || !strings.Contains(errOut, "another canvas") {
		t.Fatalf("cross-canvas chart: %d %q", code, errOut)
	}
	if code, _, errOut := runCLI("new", "chart", "c1", "-w", ws, "--source", "q1"); code != exitOK {
		t.Fatalf("chart: %d %s", code, errOut)
	}
}

func TestNewCanvasIntoAnEmptyList(t *testing.T) {
	ws := t.TempDir()
	manifest := filepath.Join(ws, "garden.yml")
	if err := os.WriteFile(manifest, []byte("version: 1\nname: x\ncanvases:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI("new", "canvas", "-w", ws, "Two"); code != exitOK {
		t.Fatalf("new canvas: %d %s", code, errOut)
	}
	got, _ := os.ReadFile(manifest)
	if !strings.Contains(string(got), "two") {
		t.Fatalf("canvas dropped from garden.yml: %s", got)
	}
}
