package main

import (
	"encoding/json"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
)

func TestNewChartTakesEverySetting(t *testing.T) {
	ws := t.TempDir()
	for _, args := range [][]string{
		{"init", ws},
		{"new", "query", "-w", ws, "q", "--sql", "SELECT 1 AS v"},
		{"new", "chart", "-w", ws, "status", "--source", "q", "--type", "conditional", "-y", "v",
			"--settings", `{"conditions":[{"match":"> 0","label":"OK"}]}`},
		{"new", "chart", "-w", ws, "flow", "--type", "mermaid", "--mermaid", "graph TD; A-->B"},
		{"new", "chart", "-w", ws, "grid", "--source", "q", "--type", "scatter-matrix", "--matrix", "v", "--matrix", "w"},
	} {
		if code, _, stderr := runCLI(args...); code != exitOK {
			t.Fatalf("%v: %s", args, stderr)
		}
	}
	st, _, probs, err := workspace.Read(ws)
	if err != nil || len(probs) != 0 {
		t.Fatal(err, probs)
	}
	b, _ := json.Marshal(st)
	for _, want := range []string{`"label":"OK"`, `"color":"#6b7280"`, `"mermaidCode":"graph TD; A--\u003eB"`, `"matrixColumns":["v","w"]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s missing from %s", want, b)
		}
	}

	for want, args := range map[string][]string{
		"--type must be":  {"--source", "q", "--type", "radar"},
		"needs --mermaid": {"--type", "mermaid"},
		"--source is":     {"--type", "pie"},
		"unknown field":   {"--source", "q", "--settings", `{"conditons":[]}`},
		"colour like":     {"--source", "q", "--settings", `{"true_color":"red"}`},
		"two or more":     {"--source", "q", "--matrix", "v"},
	} {
		code, _, stderr := runCLI(append([]string{"new", "chart", "-w", ws, "bad"}, args...)...)
		if code != exitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
}
