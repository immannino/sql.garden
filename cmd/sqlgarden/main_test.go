package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

// makeStateDB builds a state.db like the app's, with one saved table.
func makeStateDB(t *testing.T, dir string, st workspace.State) string {
	t.Helper()
	parquet := filepath.Join(dir, "trades.parquet")
	duck, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := duck.Exec(`COPY (SELECT * FROM (VALUES (1, 'AAPL', 100), (2, 'MSFT', 50), (3, 'AAPL', 25)) t(trade_id, ticker, qty)) TO '` + parquet + `' (FORMAT parquet)`); err != nil {
		t.Fatal(err)
	}
	duck.Close()

	path := filepath.Join(dir, "state.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	js, _ := json.Marshal(st)
	for _, q := range []string{
		`CREATE TABLE canvas_state (key TEXT PRIMARY KEY, nodes_json TEXT NOT NULL, updated_at INTEGER)`,
		`CREATE TABLE table_data (table_name TEXT PRIMARY KEY, parquet_path TEXT NOT NULL, updated_at INTEGER)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO canvas_state (key, nodes_json) VALUES ('v1', ?)`, string(js)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO table_data (table_name, parquet_path) VALUES ('trades', ?)`, parquet); err != nil {
		t.Fatal(err)
	}
	return path
}

func state(tests ...workspace.Node) workspace.State {
	nodes := []workspace.Node{
		{"kind": "table", "id": "t_1", "name": "trades", "x": 0, "y": 0, "color": "#000", "columns": []any{}},
		// A view on a view: aapl depends on big_trades, listed first to exercise the retry.
		{"kind": "query", "id": "q_2", "name": "aapl", "x": 0, "y": 300, "color": "#000", "sql": "SELECT * FROM big_trades WHERE ticker = 'AAPL';", "isView": true},
		{"kind": "query", "id": "q_1", "name": "big_trades", "x": 0, "y": 600, "color": "#000", "sql": "SELECT * FROM trades WHERE qty >= 50", "isView": true},
	}
	nodes = append(nodes, tests...)
	return workspace.State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []workspace.Canvas{{ID: "tab_1", Name: "Recon", Nodes: nodes}}}
}

func test(id, name, sql, mode string, extra ...any) workspace.Node {
	n := workspace.Node{"kind": "test", "id": id, "name": name, "x": 0, "y": 900, "color": "#000", "sql": sql, "assertionMode": mode, "interval": 0}
	for i := 0; i+1 < len(extra); i += 2 {
		n[extra[i].(string)] = extra[i+1]
	}
	return n
}

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestImportValidateCheck(t *testing.T) {
	tmp := t.TempDir()
	src := makeStateDB(t, tmp, state(
		test("t_a", "No negative quantities", "SELECT * FROM trades WHERE qty < 0", "no_rows"),
		test("t_b", "Two big trades", "SELECT * FROM big_trades", "row_count", "expectedValue", 2, "operator", "=="),
		test("t_c", "AAPL volume at least 100", "SELECT SUM(qty) FROM aapl", "scalar_equals", "expectedValue", 100, "operator", ">="),
	))
	ws := filepath.Join(tmp, "ws")

	code, out, errOut := runCLI("import", src, ws, "--name", "Ops")
	if code != exitOK || !strings.Contains(out, "imported 1 canvas(es), 6 node(s), 1 table(s) and 0 connection(s)") {
		t.Fatalf("import: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "data", "trades.parquet")); err != nil {
		t.Fatal("parquet not copied:", err)
	}
	if code, _, errOut := runCLI("import", src, ws); code != exitUsage || !strings.Contains(errOut, "--force") {
		t.Fatalf("second import without --force: %d %q", code, errOut)
	}

	if code, out, _ := runCLI("validate", ws); code != exitOK || !strings.Contains(out, "valid") {
		t.Fatalf("validate: %d %q", code, out)
	}

	code, out, errOut = runCLI("check", ws)
	if code != exitOK {
		t.Fatalf("check: %d\n%s\n%s", code, out, errOut)
	}
	for _, want := range []string{"PASS  recon / No negative quantities", "PASS  recon / Two big trades", "PASS  recon / AAPL volume at least 100", "3 test(s): 3 passed, 0 failed"} {
		if !strings.Contains(out, want) {
			t.Errorf("check output missing %q:\n%s", want, out)
		}
	}
}

func TestCheckFailures(t *testing.T) {
	tmp := t.TempDir()
	src := makeStateDB(t, tmp, state(
		test("t_a", "Expect no AAPL", "SELECT * FROM trades WHERE ticker = 'AAPL'", "no_rows"),
		test("t_b", "Broken SQL", "SELECT * FROM nowhere", "no_rows"),
		test("t_c", "Still fine", "SELECT 1 WHERE false", "no_rows"),
	))
	ws := filepath.Join(tmp, "ws")
	if code, _, e := runCLI("import", src, ws); code != exitOK {
		t.Fatal(e)
	}
	code, out, _ := runCLI("check", ws, "--json")
	if code != exitFailed {
		t.Fatalf("exit %d, want %d\n%s", code, exitFailed, out)
	}
	var res struct {
		Passed, Failed int
		Results        []testResult
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if res.Passed != 1 || res.Failed != 2 {
		t.Fatalf("passed=%d failed=%d", res.Passed, res.Failed)
	}
	byID := map[string]testResult{}
	for _, r := range res.Results {
		byID[r.ID] = r
	}
	if r := byID["t_a"]; r.Status != "fail" || r.Detail != "returned 2 row(s), expected none" {
		t.Errorf("t_a = %+v", r)
	}
	if r := byID["t_b"]; r.Status != "error" || !strings.Contains(r.Detail, "nowhere") {
		t.Errorf("t_b = %+v", r)
	}
}

func TestValidateReportsErrors(t *testing.T) {
	tmp := t.TempDir()
	src := makeStateDB(t, tmp, state(test("t_a", "Bad mode", "SELECT 1", "sometimes")))
	ws := filepath.Join(tmp, "ws")
	if code, _, e := runCLI("import", src, ws); code != exitOK {
		t.Fatal(e)
	}
	code, out, _ := runCLI("validate", ws)
	if code != exitFailed || !strings.Contains(out, `"sometimes"`) {
		t.Fatalf("validate: %d\n%s", code, out)
	}
	if code, _, e := runCLI("check", filepath.Join(tmp, "not-a-workspace")); code != exitBroken || !strings.Contains(e, "garden.yml") {
		t.Fatalf("check on a non-workspace: %d %q", code, e)
	}
}

func TestVersion(t *testing.T) {
	var out, errb strings.Builder
	if code := run([]string{"version"}, &out, &errb); code != exitOK {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.HasPrefix(out.String(), "sqlgarden dev (workspace format 1)") {
		t.Fatalf("got %q", out.String())
	}
}

func TestImportListsUsedConnections(t *testing.T) {
	tmp := t.TempDir()
	st := state(workspace.Node{"kind": "query", "id": "q_pg", "name": "prod trades", "x": 0, "y": 900, "color": "#000", "sql": "SELECT * FROM prod.public.trades"})
	src := makeStateDB(t, tmp, st)
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE saved_connections (id TEXT PRIMARY KEY, name TEXT, type TEXT, dsn TEXT, dsn_in_keyring INTEGER NOT NULL DEFAULT 0, read_only INTEGER, created_at INTEGER)`,
		`INSERT INTO saved_connections VALUES ('c_prod', 'Prod', 'postgres', '', 1, 1, 0)`,
		`INSERT INTO saved_connections VALUES ('c_old', 'Old', 'postgres', 'postgres://me:pw@old/db', 0, 1, 0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	ws := filepath.Join(tmp, "ws")
	if code, out, errOut := runCLI("import", src, ws); code != exitOK || !strings.Contains(out, "and 1 connection(s)") {
		t.Fatalf("import: %d %q %q", code, out, errOut)
	}
	b, err := os.ReadFile(filepath.Join(ws, workspace.ConnectionsFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "dsn: {keychain: 'sql.garden/connection:c_prod'}") || strings.Contains(string(b), "c_old") {
		t.Fatalf("connections.yml:\n%s", b)
	}
	if code, out, _ := runCLI("validate", ws); code != exitOK {
		t.Fatalf("validate: %d %q", code, out)
	}
}

func TestInit(t *testing.T) {
	ws := filepath.Join(t.TempDir(), "new", "ops")
	if code, out, errOut := runCLI("init", ws, "--name", "Ops"); code != exitOK || !strings.Contains(out, "created a workspace") {
		t.Fatalf("init: %d %q %q", code, out, errOut)
	}
	if code, out, _ := runCLI("validate", ws); code != exitOK {
		t.Fatalf("validate: %d %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "garden.yml")); !strings.Contains(string(b), "name: Ops") {
		t.Fatalf("garden.yml:\n%s", b)
	}
	if code, _, errOut := runCLI("init", ws); code != exitUsage || !strings.Contains(errOut, "already a workspace") {
		t.Fatalf("second init: %d %q", code, errOut)
	}
}

func TestHelpAndUnknownCommands(t *testing.T) {
	if code, out, _ := runCLI(); code != exitOK || !strings.Contains(out, "COMMANDS:") || !strings.Contains(out, "lint") {
		t.Fatalf("no arguments: %d %q", code, out)
	}
	if code, _, errOut := runCLI("tset"); code != exitUsage || !strings.Contains(errOut, `Did you mean "test"?`) {
		t.Fatalf("typo: %d %q", code, errOut)
	}
	// Old names still work but aren't listed.
	if _, out, _ := runCLI("--help"); strings.Contains(out, "validate") || strings.Contains(out, "check ") {
		t.Fatalf("old names listed in help:\n%s", out)
	}
}

func TestCommandsFindTheWorkspaceAboveTheCurrentFolder(t *testing.T) {
	ws := filepath.Join(t.TempDir(), "ops")
	if code, _, e := runCLI("init", ws); code != exitOK {
		t.Fatalf("init: %d %q", code, e)
	}
	sub := filepath.Join(ws, "canvases", "main")
	t.Chdir(sub)
	for _, cmd := range [][]string{{"lint"}, {"test"}, {"-w", ws, "lint"}} {
		if code, out, e := runCLI(cmd...); code != exitOK {
			t.Fatalf("%v from a subfolder: %d %q %q", cmd, code, out, e)
		}
	}
	t.Chdir(t.TempDir())
	if code, _, e := runCLI("lint"); code != exitUsage || !strings.Contains(e, "not inside a workspace") {
		t.Fatalf("outside a workspace: %d %q", code, e)
	}
}

func TestAppCommand(t *testing.T) {
	cases := []struct {
		goos, app string
		want      []string
	}{
		{"darwin", "", []string{"open", "-b", "com.wails.sql-garden", "/ws"}},
		{"darwin", "/Apps/Dev.app", []string{"open", "-a", "/Apps/Dev.app", "/ws"}},
		{"windows", `C:\sg\sql.garden.exe`, []string{`C:\sg\sql.garden.exe`, "/ws"}},
	}
	for _, c := range cases {
		name, args, err := appCommand(c.goos, c.app, "/ws")
		if err != nil || !slices.Equal(append([]string{name}, args...), c.want) {
			t.Errorf("%s %q: %s %v %v", c.goos, c.app, name, args, err)
		}
	}
	if _, _, err := appCommand("linux", "", "/ws"); err == nil || !strings.Contains(err.Error(), "--app") {
		t.Errorf("linux without an app: %v", err)
	}
}

func TestOpenAndInitOpen(t *testing.T) {
	var got [][]string
	orig := launcher
	launcher = func(name string, args ...string) error {
		got = append(got, append([]string{name}, args...))
		return nil
	}
	t.Cleanup(func() { launcher = orig })
	t.Setenv("SQLGARDEN_APP", "/Apps/Test.app") // also keeps the test off any installed app on Linux and Windows

	ws := filepath.Join(t.TempDir(), "ops")
	if code, out, e := runCLI("init", ws, "--open"); code != exitOK || !strings.Contains(out, "opened") {
		t.Fatalf("init --open: %d %q %q", code, out, e)
	}
	t.Chdir(filepath.Join(ws, "canvases"))
	if code, _, e := runCLI("open"); code != exitOK {
		t.Fatalf("open: %d %q", code, e)
	}
	if len(got) != 2 || got[0][len(got[0])-1] != got[1][len(got[1])-1] || !filepath.IsAbs(got[1][len(got[1])-1]) {
		t.Fatalf("launches: %v", got)
	}
	if code, _, e := runCLI("open", t.TempDir()); code != exitUsage || !strings.Contains(e, "not a workspace") {
		t.Fatalf("open on a plain folder: %d %q", code, e)
	}
}

// sqlgarden attaches no connections, so a card that names one must fail, not
// answer from a local table.
func TestRunAndTestRefuseConnectionCards(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "w")
	on := &workspace.Connection{Catalog: "prod", Schema: "public"}
	nodes := workspace.NodesFromActions([]workspace.CanvasAction{
		{Type: "query", NodeID: "q", Name: "live", SQL: "SELECT 1", Connection: on},
		{Type: "test", NodeID: "t", Name: "check", SQL: "SELECT 1 WHERE false", Connection: on},
	})
	st := workspace.State{Version: 2, ActiveCanvasID: "a", Canvases: []workspace.Canvas{{ID: "a", Name: "A", Nodes: nodes}}}
	if err := workspace.Write(dir, st, workspace.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCLI("run", "-w", dir, "live"); code != exitFailed || !strings.Contains(errOut, "prod.public") {
		t.Fatalf("run: %d %q %q", code, out, errOut)
	}
	if code, out, errOut := runCLI("test", "-w", dir); code != exitFailed || !strings.Contains(out+errOut, "prod.public") {
		t.Fatalf("test: %d %q %q", code, out, errOut)
	}
}

func TestRunNewInfoAuditOnTheSampleTemplate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop")
	if code, _, stderr := runCLI("init", dir, "--template", "sample"); code != 0 {
		t.Fatalf("init: %d %s", code, stderr)
	}
	code, stdout, stderr := runCLI("run", "-w", dir, "Revenue by region", "-f", "csv")
	if code != 0 || !strings.HasPrefix(stdout, "region,orders,revenue\n") || strings.Contains(stdout, "{") {
		t.Fatalf("run: %d %q %s", code, stdout, stderr)
	}
	code, stdout, _ = runCLI("run", "-w", dir, "-e", "SELECT ROUND(1.255, 2) AS x, DATE '2026-03-01' AS d", "-f", "json")
	if code != 0 || !strings.Contains(stdout, `"x": 1.26`) || !strings.Contains(stdout, `"d": "2026-03-01"`) {
		t.Fatalf("run json: %d %s", code, stdout)
	}
	if code, _, stderr := runCLI("run", "-w", dir, "nope"); code != 2 || !strings.Contains(stderr, "no query named") {
		t.Fatalf("unknown query: %d %s", code, stderr)
	}
	if code, _, stderr := runCLI("run", "-w", dir, "-e", "SELECT * FROM missing"); code != 1 {
		t.Fatalf("bad SQL: %d %s", code, stderr)
	}

	if code, stdout, stderr := runCLI("new", "-w", dir, "test", "Enough orders", "--sql", "SELECT count(*) FROM orders", "--assert", "scalar_equals", "--operator", ">=", "--expected", "1000"); code != 0 || !strings.Contains(stdout, "enough-orders.test.yml") {
		t.Fatalf("new test: %d %s %s", code, stdout, stderr)
	}
	if code, _, stderr := runCLI("new", "-w", dir, "test", "Bad", "--sql", "SELECT 1", "--assert", "maybe"); code != 2 {
		t.Fatalf("bad --assert: %d %s", code, stderr)
	}
	if code, stdout, _ := runCLI("new", "-w", dir, "canvas", "Recon"); code != 0 || stdout != "created canvases/recon\n" {
		t.Fatalf("new canvas: %d %q", code, stdout)
	}
	if code, _, stderr := runCLI("new", "-w", dir, "chart", "C", "--source", "nope"); code != 2 {
		t.Fatalf("chart of a missing query: %d %s", code, stderr)
	}
	if code, stdout, _ := runCLI("test", "-w", dir); code != 0 || !strings.Contains(stdout, "2 passed") {
		t.Fatalf("test: %d %s", code, stdout)
	}

	code, stdout, _ = runCLI("info", dir, "--json")
	var info struct {
		Name     string `json:"name"`
		Canvases []struct {
			Nodes map[string]int `json:"nodes"`
		} `json:"canvases"`
		Tables []struct{ Name string } `json:"tables"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &info) != nil || info.Name != "shop" || len(info.Canvases) != 2 ||
		info.Canvases[0].Nodes["test"] != 2 || len(info.Tables) != 1 {
		t.Fatalf("info: %d %s", code, stdout)
	}

	if code, stdout, _ := runCLI("audit", dir); code != 0 || !strings.Contains(stdout, "0 error(s)") {
		t.Fatalf("clean audit: %d %s", code, stdout)
	}
	os.WriteFile(filepath.Join(dir, "connections.yml"), []byte("connections:\n  - name: prod\n    type: postgres\n    dsn: postgres://app:hunter22@db.internal/prod\n    password: \"{env: SG_TEST_UNSET_PW}\"\n"), 0o644)
	code, stdout, _ = runCLI("audit", dir)
	if code != 1 || !strings.Contains(stdout, "a URL with a password") || !strings.Contains(stdout, "$SG_TEST_UNSET_PW isn't set") {
		t.Fatalf("audit: %d %s", code, stdout)
	}
}

func TestInitTemplates(t *testing.T) {
	base := t.TempDir()
	code, _, stderr := runCLI("init", filepath.Join(base, "x"), "-t", "fancy")
	if code != exitUsage || !strings.Contains(stderr, "--template") {
		t.Fatalf("unknown template: %d %s", code, stderr)
	}
	for _, want := range []string{"blank", "sample", "ci", "f1", "markets", "economy", "ecommerce", "weather", "finance"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("unknown template error missing %q: %s", want, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "x")); !os.IsNotExist(err) {
		t.Fatal("an unknown template still created the folder")
	}
	ci := filepath.Join(base, "ci")
	if code, _, stderr := runCLI("init", ci, "-t", "ci"); code != 0 {
		t.Fatalf("ci: %d %s", code, stderr)
	}
	wf, err := os.ReadFile(filepath.Join(ci, ".github", "workflows", "sqlgarden.yml"))
	if err != nil || !strings.Contains(string(wf), "sqlgarden test") {
		t.Fatalf("workflow: %v %s", err, wf)
	}
	gi, _ := os.ReadFile(filepath.Join(ci, ".gitignore"))
	if strings.Contains(string(gi), "\ndata/\n") || strings.HasPrefix(string(gi), "data/\n") {
		t.Fatalf("data/ still ignored:\n%s", gi)
	}
	if code, stdout, _ := runCLI("lint", ci); code != 0 {
		t.Fatalf("lint: %d %s", code, stdout)
	}
}

func TestInitSampleDatasetTemplates(t *testing.T) {
	wantSections := map[string][]string{
		"f1":        {"Overview", "Data", "Queries", "Charts"},
		"ecommerce": {"Overview", "Data", "Queries", "Charts"},
		"markets":   {"Overview", "Data", "Price History", "Volatility", "Inline SQL → Chart"},
		"economy":   {"Overview", "Data", "All Indicators", "Fed Funds Rate", "Inline SQL → Chart"},
		"weather":   {"Overview", "Data", "Daily Temperature", "Monthly Avg Temp", "Inline SQL → Chart"},
		"finance":   {"Overview", "Data", "Categorized Transactions", "Monthly Cash Flow", "Spending by Category", "Inline SQL → Chart", "Tests"},
	}

	rectsOverlap := func(a, b workspace.Rect) bool {
		return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
	}
	insideSection := func(r, s workspace.Rect) bool {
		return r.X >= s.X+workspace.SectionPad-0.5 &&
			r.Y >= s.Y+workspace.SectionTop-0.5 &&
			r.X+r.W <= s.X+s.W+0.5 &&
			r.Y+r.H <= s.Y+s.H+0.5
	}

	for _, ds := range sampledata.Datasets {
		t.Run(ds.ID, func(t *testing.T) {
			ws := filepath.Join(t.TempDir(), ds.ID)
			if code, _, stderr := runCLI("init", ws, "-t", ds.ID); code != exitOK {
				t.Fatalf("init -t %s: exit %d: %s", ds.ID, code, stderr)
			}

			// Every sample table is written as Parquet in data/.
			for _, tbl := range ds.Tables {
				if _, err := os.Stat(filepath.Join(ws, "data", tbl+".parquet")); err != nil {
					t.Errorf("missing parquet for %s: %v", tbl, err)
				}
			}

			// Lint is clean (0 errors, 0 warnings).
			if code, stdout, stderr := runCLI("lint", ws); code != exitOK || !strings.Contains(stdout, "valid (0 warning(s))") {
				t.Fatalf("lint %s: exit %d stdout=%q stderr=%q", ds.ID, code, stdout, stderr)
			}

			// Audit is clean (0 errors, 0 warnings).
			if code, stdout, stderr := runCLI("audit", ws); code != exitOK || !strings.Contains(stdout, "0 error(s), 0 warning(s)") {
				t.Fatalf("audit %s: exit %d stdout=%q stderr=%q", ds.ID, code, stdout, stderr)
			}

			// Test passes (and finance actually runs its test node).
			code, stdout, stderr := runCLI("test", ws)
			if code != exitOK {
				t.Fatalf("test %s: exit %d stdout=%q stderr=%q", ds.ID, code, stdout, stderr)
			}
			if ds.ID == "finance" && !strings.Contains(stdout, "1 test(s): 1 passed, 0 failed") {
				t.Errorf("finance test output = %q", stdout)
			}

			// Workspace nodes match canvas.json (tables + nodes) plus laid-out sections,
			// with positions, sizes and colors written to canvas.yml.
			sc, err := sampledata.ReadCanvas(ds.ID)
			if err != nil {
				t.Fatal(err)
			}
			st, _, probs, err := workspace.Read(ws)
			if err != nil || len(probs) != 0 {
				t.Fatalf("workspace.Read: err=%v probs=%v", err, probs)
			}
			nodes := st.Canvases[0].Nodes

			var sections, members []workspace.Node
			var sectionNames []string
			seenMember := false
			byID := map[string]workspace.Node{}
			for _, n := range nodes {
				id := str(n["id"])
				byID[id] = n
				if str(n["color"]) == "" {
					t.Errorf("node %s has no color", id)
				}
				for _, key := range []string{"x", "y", "w", "h"} {
					if _, ok := n[key]; !ok {
						t.Errorf("node %s missing %s in layout", id, key)
					}
				}
				if str(n["kind"]) == "section" {
					if seenMember {
						t.Errorf("section %s appears after non-section nodes", id)
					}
					sections = append(sections, n)
					sectionNames = append(sectionNames, str(n["name"]))
				} else {
					seenMember = true
					members = append(members, n)
				}
			}

			if want := len(sc.Tables) + len(sc.Nodes); len(members) != want {
				t.Fatalf("got %d non-section nodes, want %d", len(members), want)
			}
			if !slices.Equal(sectionNames, wantSections[ds.ID]) {
				t.Errorf("sections = %v, want %v", sectionNames, wantSections[ds.ID])
			}

			// No two non-section nodes overlap, and every non-section node sits inside
			// exactly one section; sections themselves do not overlap.
			secRects := make([]workspace.Rect, len(sections))
			for i, s := range sections {
				secRects[i] = workspace.NodeCanvasBounds(s)
			}
			for i := 0; i < len(secRects); i++ {
				for j := i + 1; j < len(secRects); j++ {
					if rectsOverlap(secRects[i], secRects[j]) {
						t.Errorf("section %q overlaps %q", sections[i]["name"], sections[j]["name"])
					}
				}
			}
			memberRects := make([]workspace.Rect, len(members))
			for i, m := range members {
				memberRects[i] = workspace.NodeCanvasBounds(m)
				inside := 0
				for _, sr := range secRects {
					if insideSection(memberRects[i], sr) {
						inside++
					}
				}
				if inside != 1 {
					t.Errorf("node %s (%s) sits inside %d sections, want 1", m["id"], m["name"], inside)
				}
			}
			for i := 0; i < len(memberRects); i++ {
				for j := i + 1; j < len(memberRects); j++ {
					if rectsOverlap(memberRects[i], memberRects[j]) {
						t.Errorf("node %s overlaps %s", members[i]["id"], members[j]["id"])
					}
				}
			}

			for _, tbl := range sc.Tables {
				n := byID[tbl.NodeID]
				if n == nil || n["kind"] != "table" || n["name"] != tbl.Name {
					t.Errorf("table node %s = %+v", tbl.NodeID, n)
				}
				if cols, _ := n["columns"].([]any); len(cols) == 0 {
					t.Errorf("table node %s has no columns", tbl.NodeID)
				}
			}
			// Every query node executes cleanly via sqlgarden run.
			for _, n := range members {
				if n["kind"] != "query" {
					continue
				}
				if code, _, stderr := runCLI("run", "-w", ws, str(n["id"]), "-f", "json"); code != exitOK {
					t.Errorf("run %s (%s): exit %d: %s", n["id"], n["name"], code, stderr)
				}
			}
		})
	}
}

func TestTestFailsWhenAFileDoesNotLoad(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := runCLI("init", "-t", "sample", dir); code != 0 {
		t.Fatalf("init: %s", stderr)
	}
	tests, _ := filepath.Glob(filepath.Join(dir, "canvases", "*", "nodes", "*.test.yml"))
	if len(tests) != 1 {
		t.Fatalf("want one test file, got %v", tests)
	}
	if err := os.WriteFile(tests[0], []byte("name: no id\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI("test", "-w", dir)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d\n%s%s", code, exitFailed, stdout, stderr)
	}
	if !strings.Contains(stderr, "missing `id`") || !strings.Contains(stdout, "1 workspace error(s)") {
		t.Fatalf("output:\n%s%s", stdout, stderr)
	}
	_, stdout, _ = runCLI("test", "--json", "-w", dir)
	if !strings.Contains(stdout, `"errors": [`) || !strings.Contains(stdout, "missing `id`") {
		t.Fatalf("json: %s", stdout)
	}
}
