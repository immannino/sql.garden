package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/template"
	"sql.garden/sampledata"
)

// makeFinanceTemplate copies sampledata/finance into a temp directory and adds
// a valid template.json (plus optional README.md).
func makeFinanceTemplate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"canvas.json", "transactions.csv", "rules.csv"} {
		b, err := sampledata.FS.ReadFile("finance/" + name)
		if err != nil {
			t.Fatalf("reading sampledata/finance/%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTemplateJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       "Personal Finance",
		"description": "A year of bank and credit card transactions categorized with pattern rules.",
		"author":      "sql.garden",
		"license":     "CC-BY-4.0",
		"tags":        []string{"finance", "budgeting"},
	})
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Personal Finance\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeTemplateJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTemplateCheckFinanceValid(t *testing.T) {
	dir := makeFinanceTemplate(t)

	code, stdout, stderr := runCLI("template", "check", dir)
	if code != exitOK {
		t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, ": valid") {
		t.Errorf("unexpected stdout: %q", stdout)
	}

	// JSON output mode
	code, stdout, stderr = runCLI("template", "check", "--json", dir)
	if code != exitOK {
		t.Fatalf("--json exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var payload struct {
		Valid    bool               `json:"valid"`
		Path     string             `json:"path"`
		Summary  template.Summary   `json:"summary"`
		Problems []template.Problem `json:"problems"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("decoding JSON: %v\n%s", err, stdout)
	}
	if !payload.Valid || len(payload.Problems) != 0 {
		t.Errorf("payload = %+v", payload)
	}
	if payload.Summary.Tables != 2 || payload.Summary.Tests != 1 || payload.Summary.Queries < 5 {
		t.Errorf("unexpected summary: %+v", payload.Summary)
	}
}

func TestTemplateCheckAllAllowedNodeKindsAndWebData(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "local.csv"), []byte("id,val\n1,10\n2,20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "remote_sample.csv"), []byte("id,label\n1,alpha\n2,beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTemplateJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       "All Node Kinds & Web Data",
		"description": "Covers every allowed node kind and webData sample loading.",
		"author":      "Tester",
		"license":     "MIT",
		"tags":        []string{"demo"},
		"webData": []map[string]any{
			{
				"table":  "remote_labels",
				"url":    "https://data.example.org/datasets/labels.parquet",
				"format": "parquet",
				"sample": "remote_sample.csv",
			},
		},
	})
	exp := 2.0
	writeTemplateJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
		"tables": []map[string]any{
			{"file": "local.csv", "name": "local_vals", "nodeId": "tbl_1", "x": 0, "y": 0},
		},
		"nodes": []map[string]any{
			{"type": "section", "nodeId": "sec_1", "name": "Overview", "width": 800, "height": 400, "hasPosition": true, "x": 0, "y": 0},
			{"type": "markdown", "nodeId": "md_1", "name": "Intro", "content": "# Hello", "hasPosition": true, "x": 20, "y": 40},
			{"type": "query", "nodeId": "q_1", "name": "Joined", "sql": "SELECT l.id, l.val, r.label FROM local_vals l JOIN remote_labels r USING (id)", "hasPosition": true, "x": 20, "y": 200},
			{"type": "chart", "nodeId": "c_linked", "name": "Linked", "sourceId": "q_1", "chartType": "barY", "xColumn": "label", "yColumn": "val", "hasPosition": true, "x": 360, "y": 200},
			{"type": "chart", "nodeId": "c_inline", "name": "Inline", "sql": "SELECT label, sum(val) AS total FROM local_vals JOIN remote_labels USING (id) GROUP BY label", "chartType": "barY", "xColumn": "label", "yColumn": "total", "hasPosition": true, "x": 700, "y": 200},
			{"type": "data", "nodeId": "d_1", "name": "Snapshot", "sourceId": "q_1", "columns": []map[string]any{{"name": "id", "type": "BIGINT"}}, "rowCount": 2, "hasPosition": true, "x": 20, "y": 500},
			{"type": "exercise", "nodeId": "ex_1", "name": "Lesson 1", "content": "Select all rows", "sql": "SELECT ??? FROM local_vals", "checks": []map[string]any{
				{"id": "chk_1", "kind": "set_match", "label": "All rows", "referenceSql": "SELECT id, label FROM remote_labels ORDER BY id"},
			}, "hasPosition": true, "x": 360, "y": 500},
			{"type": "test", "nodeId": "t_1", "name": "No nulls", "sql": "SELECT * FROM local_vals WHERE val IS NULL", "assertionMode": "no_rows", "hasPosition": true, "x": 700, "y": 500},
			{"type": "test", "nodeId": "t_2", "name": "Two rows", "sql": "SELECT * FROM remote_labels", "assertionMode": "row_count", "operator": "==", "expectedValue": exp, "hasPosition": true, "x": 700, "y": 650},
		},
	})

	code, stdout, stderr := runCLI("template", "check", dir)
	if code != exitOK {
		t.Fatalf("exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

func TestTemplateCheckUsageErrors(t *testing.T) {
	// Missing folder argument -> exit 2
	if code, _, _ := runCLI("template", "check"); code != exitUsage {
		t.Errorf("no args: exit %d, want %d", code, exitUsage)
	}
	// Too many arguments -> exit 2
	if code, _, _ := runCLI("template", "check", "a", "b"); code != exitUsage {
		t.Errorf("two args: exit %d, want %d", code, exitUsage)
	}
	// Non-existent folder -> exit 2
	if code, _, _ := runCLI("template", "check", filepath.Join(t.TempDir(), "missing")); code != exitUsage {
		t.Errorf("missing dir: exit %d, want %d", code, exitUsage)
	}
	// Regular file instead of directory -> exit 2
	f := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI("template", "check", f); code != exitUsage {
		t.Errorf("regular file: exit %d, want %d", code, exitUsage)
	}
}

func TestTemplateCheckFailingRules(t *testing.T) {
	// Helper to mutate a copy of the valid finance template's canvas.json.
	withFinanceNode := func(t *testing.T, extra map[string]any) string {
		t.Helper()
		dir := makeFinanceTemplate(t)
		raw, err := os.ReadFile(filepath.Join(dir, "canvas.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		nodes := doc["nodes"].([]any)
		doc["nodes"] = append(nodes, extra)
		writeTemplateJSON(t, filepath.Join(dir, "canvas.json"), doc)
		return dir
	}

	// Helper to mutate template.json on a fresh finance template.
	withManifestEdit := func(t *testing.T, mutate func(m map[string]any, dir string)) string {
		t.Helper()
		dir := makeFinanceTemplate(t)
		raw, err := os.ReadFile(filepath.Join(dir, "template.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		mutate(m, dir)
		writeTemplateJSON(t, filepath.Join(dir, "template.json"), m)
		return dir
	}

	outDir := t.TempDir()
	copyTarget := filepath.Join(outDir, "exfil.csv")
	attachTarget := filepath.Join(outDir, "evil.duckdb")

	cases := []struct {
		name  string
		setup func(t *testing.T) string
		want  string
	}{
		{
			name: "missing template.json",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				_ = os.Remove(filepath.Join(dir, "template.json"))
				return dir
			},
			want: "template.json: required file is missing",
		},
		{
			name: "missing canvas.json",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				_ = os.Remove(filepath.Join(dir, "canvas.json"))
				return dir
			},
			want: "canvas.json: required file is missing",
		},
		{
			name: "wrong version",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["version"] = 2 })
			},
			want: "version must be 1",
		},
		{
			name: "title too long",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["title"] = strings.Repeat("x", 81) })
			},
			want: "title is 81 characters (max 80)",
		},
		{
			name: "description too long",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["description"] = strings.Repeat("d", 301) })
			},
			want: "description is 301 characters (max 300)",
		},
		{
			name: "empty author",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["author"] = "   " })
			},
			want: "author must not be empty",
		},
		{
			name: "missing license",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { delete(m, "license") })
			},
			want: "license is required",
		},
		{
			name: "too many tags",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) {
					m["tags"] = []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
				})
			},
			want: "tags has 9 items (max 8)",
		},
		{
			name: "uppercase tag",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["tags"] = []string{"Finance"} })
			},
			want: "must be lowercase",
		},
		{
			name: "unknown field in template.json",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) { m["titel"] = "typo" })
			},
			want: `unknown field "titel"`,
		},
		{
			name: "unknown field in canvas.json node",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "markdown", "nodeId": "md_typo", "name": "Typo", "content": "hi", "typoField": true,
				})
			},
			want: `unknown field "typoField"`,
		},
		{
			name: "webData bad format",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "web.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "web_t", "url": "https://example.com/a.xlsx", "format": "xlsx", "sample": "web.csv"},
					}
				})
			},
			want: `format must be csv, json, or parquet`,
		},
		{
			name: "webData missing sample",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, _ string) {
					m["webData"] = []map[string]any{
						{"table": "web_t", "url": "https://example.com/a.csv", "format": "csv"},
					}
				})
			},
			want: `webData[0].sample: CSV file name is required`,
		},
		{
			name: "webData table also in canvas.json tables",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "dup.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "fin_transactions", "url": "https://example.com/tx.csv", "format": "csv", "sample": "dup.csv"},
					}
				})
			},
			want: `listed in both webData and canvas.json tables`,
		},
		// Bad URL of each kind
		{
			name: "bad URL non-https",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "http://example.com/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `must use https`,
		},
		{
			name: "bad URL IPv4",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "https://127.0.0.1/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `not an IP address`,
		},
		{
			name: "bad URL IPv6",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "https://[::1]/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `not an IP address`,
		},
		{
			name: "bad URL localhost",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "https://localhost/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `must not use localhost`,
		},
		{
			name: "bad URL credentials",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "https://user:secret@example.com/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `must not include credentials`,
		},
		{
			name: "bad URL port",
			setup: func(t *testing.T) string {
				return withManifestEdit(t, func(m map[string]any, dir string) {
					_ = os.WriteFile(filepath.Join(dir, "s.csv"), []byte("a\n1\n"), 0o644)
					m["webData"] = []map[string]any{
						{"table": "w", "url": "https://example.com:8443/a.csv", "format": "csv", "sample": "s.csv"},
					}
				})
			},
			want: `must not include a port`,
		},
		// Folder / file rules
		{
			name: "unexpected extra file",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				_ = os.WriteFile(filepath.Join(dir, "extra.csv"), []byte("x\n1\n"), 0o644)
				return dir
			},
			want: `extra.csv: unexpected file`,
		},
		{
			name: "subfolder not allowed",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				_ = os.Mkdir(filepath.Join(dir, "nested"), 0o755)
				return dir
			},
			want: `nested: subfolders are not allowed`,
		},
		{
			name: "symlink not allowed",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				target := filepath.Join(t.TempDir(), "linked.csv")
				_ = os.WriteFile(target, []byte("a\n1\n"), 0o644)
				_ = os.Symlink(target, filepath.Join(dir, "link.csv"))
				return dir
			},
			want: `link.csv: symlinks are not allowed`,
		},
		{
			name: "dot-dot path in canvas tables",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				writeTemplateJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
					"tables": []map[string]any{{"file": "../escape.csv", "name": "esc", "nodeId": "t_esc"}},
					"nodes":  []any{},
				})
				return dir
			},
			want: `must not contain ".."`,
		},
		{
			name: "absolute path in canvas tables",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				writeTemplateJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
					"tables": []map[string]any{{"file": "/tmp/escape.csv", "name": "esc", "nodeId": "t_esc"}},
					"nodes":  []any{},
				})
				return dir
			},
			want: `not an absolute path`,
		},
		{
			name: "total size over 5 MB",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				big := make([]byte, template.MaxTotalBytes+1)
				for i := range big {
					big[i] = 'a'
				}
				_ = os.WriteFile(filepath.Join(dir, "README.md"), big, 0o644)
				return dir
			},
			want: `max 5 MB`,
		},
		// Node kinds
		{
			name: "ingest node disallowed",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "ingest", "nodeId": "ing_1", "name": "Live feed",
					"mode": "url", "url": "https://example.com/a.csv", "targetTable": "fin_transactions",
				})
			},
			want: `node kind "ingest" is not allowed`,
		},
		{
			name: "unknown node kind disallowed",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "widget", "nodeId": "w_1", "name": "Bad",
				})
			},
			want: `unsupported node kind "widget"`,
		},
		// DuckDB security lockdown: read_text, COPY TO, ATTACH, lock_configuration, network
		{
			name: "SQL calling read_text blocked",
			setup: func(t *testing.T) string {
				dir := makeFinanceTemplate(t)
				target := filepath.Join(dir, "README.md")
				raw, _ := os.ReadFile(filepath.Join(dir, "canvas.json"))
				var doc map[string]any
				_ = json.Unmarshal(raw, &doc)
				doc["nodes"] = append(doc["nodes"].([]any), map[string]any{
					"type": "query", "nodeId": "q_read", "name": "Read file",
					"sql": "SELECT * FROM read_text(" + literal(target) + ")",
				})
				writeTemplateJSON(t, filepath.Join(dir, "canvas.json"), doc)
				return dir
			},
			want: `Permission Error`,
		},
		{
			name: "SQL calling COPY TO blocked",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "query", "nodeId": "q_copy", "name": "Exfil",
					"sql": "COPY (SELECT 1 AS a) TO " + literal(copyTarget) + " (FORMAT CSV)",
				})
			},
			want: `Permission Error: COPY TO is disabled`,
		},
		{
			name: "SQL calling ATTACH blocked",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "query", "nodeId": "q_attach", "name": "Attach DB",
					"sql": "ATTACH " + literal(attachTarget) + " AS evil",
				})
			},
			want: `Permission Error: Attaching on-disk databases is disabled`,
		},
		{
			name: "SQL unlocking external access blocked",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "query", "nodeId": "q_unlock", "name": "Unlock",
					"sql": "SET enable_external_access=true",
				})
			},
			want: `configuration has been locked`,
		},
		{
			name: "SQL reading remote URL blocked",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "query", "nodeId": "q_net", "name": "Remote read",
					"sql": "SELECT * FROM read_csv('https://example.com/data.csv')",
				})
			},
			want: `disabled`,
		},
		{
			name: "symlinked template folder rejected",
			setup: func(t *testing.T) string {
				realDir := makeFinanceTemplate(t)
				linkDir := filepath.Join(t.TempDir(), "tmpl-link")
				_ = os.Symlink(realDir, linkDir)
				return linkDir
			},
			want: `template folder must not be a symlink`,
		},
		{
			name: "broken chart sourceId",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "chart", "nodeId": "c_orphan", "name": "Orphan Chart",
					"sourceId": "no_such_node", "chartType": "barY",
				})
			},
			want: `does not match any node`,
		},
		{
			name: "duplicate nodeId",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "markdown", "nodeId": "demo_fin_intro", "name": "Dup", "content": "hi",
				})
			},
			want: `duplicate nodeId "demo_fin_intro"`,
		},
		// SQL execution and test checks
		{
			name: "broken query SQL",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "query", "nodeId": "q_bad", "name": "Broken Query",
					"sql": "SELECT * FROM nonexistent_table",
				})
			},
			want: `Broken Query`,
		},
		{
			name: "broken inline chart SQL",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "chart", "nodeId": "c_bad", "name": "Broken Chart",
					"sql": "SELECT * FROM missing_tbl", "chartType": "barY",
				})
			},
			want: `Broken Chart`,
		},
		{
			name: "broken exercise referenceSql",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "exercise", "nodeId": "ex_bad", "name": "Broken Exercise",
					"content": "Solve it", "sql": "SELECT ??? FROM fin_transactions",
					"checks": []map[string]any{
						{"id": "c1", "kind": "set_match", "referenceSql": "SELECT bad_col FROM fin_transactions"},
					},
				})
			},
			want: `Broken Exercise`,
		},
		{
			name: "failing test node",
			setup: func(t *testing.T) string {
				return withFinanceNode(t, map[string]any{
					"type": "test", "nodeId": "t_fail", "name": "Expect no transactions",
					"sql": "SELECT * FROM fin_transactions LIMIT 3", "assertionMode": "no_rows",
				})
			},
			want: `Expect no transactions`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := tc.setup(t)
			code, stdout, stderr := runCLI("template", "check", dir)
			if code != exitFailed {
				t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", code, exitFailed, stdout, stderr)
			}
			if !strings.Contains(stdout, tc.want) {
				t.Errorf("stdout missing %q:\n%s", tc.want, stdout)
			}
		})
	}

	// Verify COPY TO and ATTACH never created files on disk.
	if _, err := os.Stat(copyTarget); !os.IsNotExist(err) {
		t.Errorf("COPY TO created file %s despite lockdown", copyTarget)
	}
	if _, err := os.Stat(attachTarget); !os.IsNotExist(err) {
		t.Errorf("ATTACH created file %s despite lockdown", attachTarget)
	}
}
