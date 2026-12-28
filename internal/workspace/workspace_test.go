package workspace

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// fixture covers every node kind the app persists, with awkward values.
const fixture = `{
  "version": 2,
  "activeCanvasId": "tab_2",
  "canvases": [
    {
      "id": "tab_1",
      "name": "Main",
      "nodes": [
        {"kind": "section", "id": "s_1", "name": "Weather: data", "x": 0, "y": 0, "color": "#334155", "w": 1200, "h": 520},
        {"kind": "table", "id": "t_1", "name": "wx_daily", "x": 20, "y": 52, "color": "#6366f1",
         "columns": [{"name": "date", "type": "DATE"}, {"name": "temp_high_c", "type": "DOUBLE"}],
         "columnCasts": {"temp_high_c": {"type": "DOUBLE", "expr": "CAST(\"temp_high_c\" AS DOUBLE)"}},
         "w": 260.5, "autoSize": true},
        {"kind": "query", "id": "q_1", "name": "Daily Temperature", "x": 320, "y": 52, "color": "#f59e0b",
         "sql": "SELECT date, city,   \n  temp_high_c -- trailing spaces above\nFROM wx_daily\nWHERE note = 'a: b';", "isView": false, "refreshInterval": 0,
         "w": 720, "h": 284, "viewMode": "normal", "autoSize": true, "hideOnCanvas": true, "hideInDocument": true, "docDisplay": "result"},
        {"kind": "query", "id": "q_2", "name": "Header-looking SQL", "x": 320, "y": 400, "color": "#f59e0b",
         "sql": "-- name: not a header\nSELECT 1\n", "isView": true},
        {"kind": "query", "id": "q_3", "name": "Bare dashes", "x": 320, "y": 700, "color": "#f59e0b", "sql": "--\nSELECT 2"},
        {"kind": "query", "id": "q_4", "name": "Empty", "x": 0, "y": 900, "color": "#f59e0b", "sql": ""},
        {"kind": "markdown", "id": "m_1", "name": "f1_intro", "x": 0, "y": 600, "color": "#ec4899",
         "content": "# Welcome — ünïcödé\n\n---\n\nA rule above, and trailing newline below\n", "w": 300, "h": 160, "autoSize": true},
        {"kind": "markdown", "id": "m_2", "name": "empty note", "x": 0, "y": 800, "color": "#ec4899", "content": ""},
        {"kind": "chart", "id": "c_1", "name": "High Temp by City", "x": 1100, "y": 52, "color": "#22c55e",
         "sourceId": "q_1", "sql": "", "chartType": "lineY", "xColumn": "date", "yColumn": "temp_high_c", "colorColumn": "city",
         "tableColumnConfigs": [{"column": "city", "label": "City", "visible": true}], "w": 440, "h": 240},
        {"kind": "chart", "id": "c_2", "name": "Inline", "x": 1100, "y": 400, "color": "#22c55e",
         "sourceId": null, "sql": "SELECT 'x' AS a, 1 AS b", "chartType": "conditional", "xColumn": "a", "yColumn": "b",
         "conditions": [{"op": ">", "value": 0, "color": "#0f0", "label": "ok"}], "trueText": "Yes", "falseText": "No",
         "mermaidCode": "graph TD\n  A-->B"},
        {"kind": "data", "id": "d_1", "name": "derived", "x": 20, "y": 900, "color": "#0ea5e9",
         "columns": [{"name": "a", "type": "INTEGER"}], "rowCount": 12345, "sourceId": "q_1", "sourceSql": "SELECT 1 AS a"},
        {"kind": "test", "id": "t_ok", "name": "No unmatched trades", "x": 600, "y": 900, "color": "#6366f1",
         "sql": "SELECT * FROM trades WHERE false", "assertionMode": "no_rows", "interval": 300},
        {"kind": "test", "id": "t_cnt", "name": "Count", "x": 600, "y": 1100, "color": "#6366f1",
         "sql": "SELECT COUNT(*) FROM t", "assertionMode": "scalar_equals", "expectedValue": 3.5, "operator": ">=", "interval": 0, "autoSize": true},
        {"kind": "ingest", "id": "i_1", "name": "Ticker", "x": 900, "y": 900, "color": "#6366f1",
         "mode": "generator", "sql": "SELECT now()", "url": "", "targetTable": "ticks", "conflictMode": "append", "interval": 5},
        {"kind": "exercise", "id": "e_1", "name": "Lesson 1", "x": 900, "y": 1200, "color": "#f59e0b",
         "sql": "", "prompt": "Select all \"movies\"", "successText": "Nice!", "checks": [{"kind": "row_count", "value": 3}],
         "revealHintsAfter": 2, "nextId": "e_2"}
      ]
    },
    {"id": "tab_2", "name": "Main", "nodes": []}
  ]
}`

func loadFixture(t *testing.T) State {
	t.Helper()
	var st State
	if err := json.Unmarshal([]byte(fixture), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

// canonical renders state as JSON with numbers normalised (YAML reads 120 as
// an int, JSON as a float; both mean the same thing).
func canonical(t *testing.T, st State) any {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRoundTrip(t *testing.T) {
	st := loadFixture(t)
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	got, m, probs, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) != 0 {
		t.Fatalf("problems: %v", probs)
	}
	if m.Name != "Test" || m.Format != FormatVersion {
		t.Fatalf("manifest = %+v", m)
	}
	want, have := canonical(t, st), canonical(t, got)
	if !reflect.DeepEqual(want, have) {
		t.Fatalf("round trip differs:\n%s", strings.Join(deepDiff("", want, have), "\n"))
	}
}

func TestWriteIsStable(t *testing.T) {
	st := loadFixture(t)
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	again, _, _, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, again, WriteOptions{Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatal("writing what was just read changed files")
	}
}

func TestLayout(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, loadFixture(t), WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	files := snapshot(t, dir)

	// Expected file names.
	for _, want := range []string{
		"garden.yml", "AGENTS.md", ".gitignore", ".garden/runtime.json",
		"canvases/main/canvas.yml", "canvases/main-2/canvas.yml",
		"canvases/main/nodes/daily-temperature.query.sql",
		"canvases/main/nodes/f1_intro.note.md",
		"canvases/main/nodes/high-temp-by-city.chart.yml",
		"canvases/main/nodes/wx_daily.table.yml",
		"canvases/main/nodes/no-unmatched-trades.test.yml",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("missing %s; have %v", want, keys(files))
		}
	}

	// Query file: plain SQL with a comment header, as in the RFC.
	q := files["canvases/main/nodes/daily-temperature.query.sql"]
	if !strings.HasPrefix(q, "-- id: q_1\n-- name: Daily Temperature\n-- view: false\n-- refresh: 0\nSELECT date") {
		t.Errorf("query file:\n%s", q)
	}
	// Layout: one line per node, and runtime values kept out of shared files.
	c := files["canvases/main/canvas.yml"]
	if !strings.Contains(c, "\n  q_1: {x: 320, y: 52, w: 720, h: 284, color: '#f59e0b', view: normal, auto_size: true, hide_on_canvas: true, hide_in_document: true, doc_view: result}\n") {
		t.Errorf("canvas.yml:\n%s", c)
	}
	if !strings.Contains(c, "s_1: {x: 0, y: 0, w: 1200, h: 520, color: '#334155', section: 'Weather: data'}") {
		t.Errorf("section line missing:\n%s", c)
	}
	for name, body := range files {
		if strings.HasPrefix(name, "canvases/") && strings.Contains(body, "12345") {
			t.Errorf("runtime rowCount leaked into %s", name)
		}
	}
	if g := files["garden.yml"]; !strings.Contains(g, "format: 1\n") || !strings.Contains(g, "canvases: [main, main-2]\nactive: main-2\n") {
		t.Errorf("garden.yml:\n%s", g)
	}
	// RFC field names in the chart and test files.
	if ch := files["canvases/main/nodes/high-temp-by-city.chart.yml"]; !strings.HasPrefix(ch, "id: c_1\nname: High Temp by City\nsource: q_1\nsql: \"\"\ntype: lineY\nx: date\ny: temp_high_c\ncolor: city\n") {
		t.Errorf("chart file:\n%s", ch)
	}
	if ts := files["canvases/main/nodes/count.test.yml"]; !strings.Contains(ts, "assert: scalar_equals\noperator: '>='\nexpected: 3.5\nschedule: 0\n") {
		t.Errorf("test file:\n%s", ts)
	}
}

func TestMovingANodeIsAOneLineDiff(t *testing.T) {
	st := loadFixture(t)
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	st.Canvases[0].Nodes[2]["x"] = 999.0 // q_1
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	var changed []string
	for k := range after {
		if before[k] != after[k] {
			changed = append(changed, k)
		}
	}
	if len(changed) != 1 || changed[0] != "canvases/main/canvas.yml" {
		t.Fatalf("changed files = %v", changed)
	}
	if d := diffLines(before[changed[0]], after[changed[0]]); d != 1 {
		t.Fatalf("%d lines changed in canvas.yml", d)
	}
}

func TestRenameAndDelete(t *testing.T) {
	st := loadFixture(t)
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	// An agent drops in a new note that the app doesn't know about yet.
	dropped := "---\nid: m_new\nname: from an agent\n---\nhello\n"
	nodes := filepath.Join(dir, "canvases", "main", "nodes")
	if err := os.WriteFile(filepath.Join(nodes, "from-an-agent.note.md"), []byte(dropped), 0o644); err != nil {
		t.Fatal(err)
	}
	st.Canvases[0].Nodes[2]["name"] = "Daily Temps"                                      // rename q_1
	st.Canvases[0].Nodes = append(st.Canvases[0].Nodes[:4], st.Canvases[0].Nodes[5:]...) // delete q_3
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	files := snapshot(t, dir)
	if _, ok := files["canvases/main/nodes/daily-temps.query.sql"]; !ok {
		t.Error("renamed file not written")
	}
	if _, ok := files["canvases/main/nodes/daily-temperature.query.sql"]; ok {
		t.Error("old file left behind after rename")
	}
	if _, ok := files["canvases/main/nodes/bare-dashes.query.sql"]; ok {
		t.Error("deleted node's file left behind")
	}
	if files["canvases/main/nodes/from-an-agent.note.md"] != dropped {
		t.Error("a file the writer didn't know about was touched")
	}

	// And reading picks up the dropped file, placed below everything else.
	got, _, probs, err := Read(dir)
	if err != nil || len(probs) != 0 {
		t.Fatalf("read: %v %v", err, probs)
	}
	var found Node
	for _, n := range got.Canvases[0].Nodes {
		if n["id"] == "m_new" {
			found = n
		}
	}
	if found == nil || found["content"] != "hello" {
		t.Fatalf("dropped note = %v", found)
	}
	if y, _ := num(found["y"]); y < 1200 {
		t.Errorf("dropped note placed at y=%v, expected below the existing nodes", found["y"])
	}
}

func TestRejectsNewerFormat(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "garden.yml"), []byte("format: 2\nname: x\ncanvases: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := Read(dir); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("err = %v", err)
	}
}

func TestValidate(t *testing.T) {
	dir := t.TempDir()
	st := loadFixture(t)
	st.Canvases[0].Nodes[8]["sourceId"] = "q_missing"           // c_1
	st.Canvases[0].Nodes[12]["assertionMode"] = "approximately" // t_cnt
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	conns := "connections:\n  - id: ok\n    type: postgres\n    password: { env: PG_PASSWORD }\n  - id: bad\n    type: postgres\n    password: hunter2\n"
	if err := os.WriteFile(filepath.Join(dir, "connections.yml"), []byte(conns), 0o644); err != nil {
		t.Fatal(err)
	}
	probs, err := Validate(dir)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, p := range probs {
		if p.Severity == Error {
			msgs = append(msgs, p.Message)
		}
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{`source "q_missing"`, `"approximately"`, "connection bad: password"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing error %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "connection ok") {
		t.Error("an env reference was flagged")
	}
	if len(msgs) != 3 {
		t.Errorf("want 3 errors, got %d:\n%s", len(msgs), all)
	}
}

func TestPasses(t *testing.T) {
	cases := []struct {
		spec TestSpec
		rows [][]any
		want bool
	}{
		{TestSpec{Mode: "no_rows"}, nil, true},
		{TestSpec{Mode: "no_rows"}, [][]any{{1}}, false},
		{TestSpec{Mode: "row_count", Operator: "==", Expected: 2}, [][]any{{1}, {2}}, true},
		{TestSpec{Mode: "row_count", Operator: ">", Expected: 2}, [][]any{{1}, {2}}, false},
		{TestSpec{Mode: "scalar_equals", Operator: "==", Expected: 3}, [][]any{{int64(3)}}, true},
		{TestSpec{Mode: "scalar_equals", Operator: ">=", Expected: 3}, [][]any{{"4.5"}}, true},
		{TestSpec{Mode: "scalar_equals", Operator: "==", Expected: 0}, [][]any{{nil}}, true}, // Number(null) === 0
		{TestSpec{Mode: "scalar_equals", Operator: "==", Expected: 1}, [][]any{{true}}, true},
		{TestSpec{Mode: "scalar_equals", Operator: "==", Expected: 0}, [][]any{{"abc"}}, false}, // NaN
		{TestSpec{Mode: "scalar_equals", Operator: "==", Expected: 0}, nil, false},
	}
	for i, c := range cases {
		if got := c.spec.Passes(c.rows); got != c.want {
			t.Errorf("case %d (%+v, %v) = %v, want %v", i, c.spec, c.rows, got, c.want)
		}
	}
	if s := TestSpecOf(Node{}); s.Mode != "no_rows" || s.Operator != "==" {
		t.Errorf("defaults = %+v", s)
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func diffLines(a, b string) int {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(al) != len(bl) {
		return -1
	}
	n := 0
	for i := range al {
		if al[i] != bl[i] {
			n++
		}
	}
	return n
}

func deepDiff(path string, a, b any) []string {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: %#v != %#v", path, a, b)}
		}
		var out []string
		for k := range av {
			out = append(out, deepDiff(path+"."+k, av[k], bv[k])...)
		}
		for k := range bv {
			if _, ok := av[k]; !ok {
				out = append(out, fmt.Sprintf("%s.%s: missing in want, have %#v", path, k, bv[k]))
			}
		}
		return out
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return []string{fmt.Sprintf("%s: length/type differs: %d vs %#v", path, len(av), b)}
		}
		var out []string
		for i := range av {
			out = append(out, deepDiff(fmt.Sprintf("%s[%d]", path, i), av[i], bv[i])...)
		}
		return out
	}
	if !reflect.DeepEqual(a, b) {
		return []string{fmt.Sprintf("%s: want %#v, have %#v", path, a, b)}
	}
	return nil
}

// Opt-in: SQLGARDEN_ROUNDTRIP_STATE_DB=/path/to/state.db go test -run RealState ./internal/workspace
// converts a real app database's canvases to a folder and back, and compares.
// The database is opened read-only.
func TestRealStateRoundTrip(t *testing.T) {
	path := os.Getenv("SQLGARDEN_ROUNDTRIP_STATE_DB")
	if path == "" {
		t.Skip("set SQLGARDEN_ROUNDTRIP_STATE_DB to a state.db to run")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var js string
	if err := db.QueryRow(`SELECT nodes_json FROM canvas_state WHERE key = 'v1'`).Scan(&js); err != nil {
		t.Fatal(err)
	}
	var st State
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _, probs, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range probs {
		t.Log(p)
	}
	nodes := 0
	for _, c := range st.Canvases {
		nodes += len(c.Nodes)
	}
	if diff := deepDiff("", canonical(t, st), canonical(t, got)); len(diff) > 0 {
		t.Fatalf("round trip differs (%d canvases, %d nodes):\n%s", len(st.Canvases), nodes, strings.Join(diff, "\n"))
	}
	t.Logf("round trip identical: %d canvases, %d nodes", len(st.Canvases), nodes)
}

func TestRemovedCanvas(t *testing.T) {
	st := loadFixture(t)
	st.Canvases = append(st.Canvases,
		Canvas{ID: "tab_2", Name: "Scratch", Nodes: []Node{{"kind": "markdown", "id": "m_s", "name": "Temp", "content": "x"}}},
		Canvas{ID: "tab_3", Name: "Kept files", Nodes: []Node{{"kind": "markdown", "id": "m_k", "name": "Gone", "content": "y"}}},
	)
	dir := t.TempDir()
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	// Someone adds a file of their own to the third canvas.
	mine := filepath.Join(dir, "canvases", "kept-files", "nodes", "mine.note.md")
	if err := os.WriteFile(mine, []byte("---\nid: m_mine\nname: mine\n---\nkeep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st.Canvases = st.Canvases[:1] // remove both
	if err := Write(dir, st, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "canvases", "scratch")); !os.IsNotExist(err) {
		t.Error("removed canvas's folder left behind")
	}
	if _, err := os.Stat(filepath.Join(dir, "canvases", "kept-files", "nodes", "gone.note.md")); !os.IsNotExist(err) {
		t.Error("removed canvas's node file left behind")
	}
	if _, err := os.Stat(filepath.Join(dir, "canvases", "kept-files", "canvas.yml")); !os.IsNotExist(err) {
		t.Error("removed canvas's canvas.yml left behind")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("a file the writer didn't know about was deleted")
	}
	got, _, _, err := Read(dir)
	if err != nil || len(got.Canvases) != 1 {
		t.Fatalf("read: %v, %d canvases", err, len(got.Canvases))
	}
}
