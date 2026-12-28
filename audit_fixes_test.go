package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	_ "modernc.org/sqlite"
	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

func TestFailedImportKeepsTheTable(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.sess(bg).duck.Exec(`CREATE TABLE precious AS SELECT 1 AS x`); err != nil {
		t.Fatal(err)
	}
	var acts []CanvasAction
	for name, got := range map[string]string{
		"file": a.toolImportFile(bg, map[string]any{"path": filepath.Join(t.TempDir(), "missing.parquet"), "table_name": "precious"}, &acts),
		"url":  a.toolImportURL(bg, map[string]any{"url": "nope://x", "table_name": "precious"}, &acts),
		"s3":   a.toolImportS3(bg, map[string]any{"s3_url": "s3://", "table_name": "precious"}, &acts),
		"csv":  a.toolImportCSVData(bg, map[string]any{"csv_text": "a,a\n\"", "table_name": "precious"}, &acts),
	} {
		var x int
		err := a.sess(bg).duck.QueryRow(`SELECT x FROM precious`).Scan(&x)
		if err != nil || x != 1 {
			t.Fatalf("%s: %q lost the table (x=%d, %v)", name, got, x, err)
		}
	}

	// One that works still replaces it.
	a.toolImportCSVData(bg, map[string]any{"csv_text": "x\n2\n", "table_name": "precious"}, &acts)
	var x, spare int
	if err := a.sess(bg).duck.QueryRow(`SELECT x FROM precious`).Scan(&x); err != nil || x != 2 {
		t.Fatalf("not replaced: %d, %v", x, err)
	}
	a.sess(bg).duck.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_name LIKE '__sqg%'`).Scan(&spare)
	if spare != 0 {
		t.Fatalf("%d staging tables left", spare)
	}
}

func TestSqliteImportKeepsTableNames(t *testing.T) {
	a := newTestApp(t)
	file := filepath.Join(t.TempDir(), "s.db")
	lite, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lite.Exec(`CREATE TABLE orders (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	lite.Close()
	names, err := a.ImportSqliteFromPath(bg, file, "")
	if err != nil || len(names) != 1 || names[0] != "orders" {
		t.Fatalf("names = %v, %v", names, err)
	}
}

func TestSecretVariableNeedsItsValueToBecomePlain(t *testing.T) {
	a := newTestApp(t)
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	a.persist = p
	if err := p.SetVariable("dev", appstate.Variable{Name: "TOKEN", Value: "t0p", Secret: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetEnvironmentVariable("dev", appstate.Variable{Name: "TOKEN"}); err == nil {
		t.Fatal("unchecking secret wiped the value")
	}
	if v, err := p.Variable("dev", "TOKEN"); err != nil || v.Value != "t0p" || !v.Secret {
		t.Fatalf("variable = %+v, %v", v, err)
	}
}

func TestUnreadableClaudeConfigIsLeftAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", "")
	path := filepath.Join(home, ".config", "Claude", "claude_desktop_config.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	const broken = `{"mcpServers": {"mine": {}},}`
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	err := (&App{}).WriteMCPToClaudeDesktop()
	got, _ := os.ReadFile(path)
	if err == nil || string(got) != broken || !strings.Contains(err.Error(), "left as it is") {
		t.Fatalf("err = %v, file = %s", err, got)
	}
}

func TestToolListCanvasesAndNodesWithoutPersist(t *testing.T) {
	dir := t.TempDir()
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.SaveCanvasState(sampleCanvas); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	a.persist = nil
	a.sess(bg).store = fs

	canvases := a.toolListCanvases(bg)
	if !strings.Contains(canvases, `name="Main"`) || !strings.Contains(canvases, "nodes=2") {
		t.Fatalf("toolListCanvases without persist: %s", canvases)
	}
	nodes := a.toolListCanvasNodes(bg, "")
	if !strings.Contains(nodes, `id="q1"`) || !strings.Contains(nodes, `name="Daily"`) {
		t.Fatalf("toolListCanvasNodes without persist: %s", nodes)
	}
}

func TestToolRunQueryTruncatesWithoutMaterializingAllRows(t *testing.T) {
	a := newTestApp(t)
	raw := a.toolRunQuery(bg, "SELECT range AS x FROM range(200)")
	var out struct {
		Rows     []map[string]any `json:"rows"`
		RowCount int              `json:"rowCount"`
		Note     string           `json:"note"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode: %v\n%s", err, raw)
	}
	if len(out.Rows) != 50 || out.RowCount != 200 || !strings.Contains(out.Note, "50 of 200") {
		t.Fatalf("unexpected toolRunQuery output: %+v", out)
	}
}

func fakeHTTPResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestAnthropicLoopMultiBlockBadInputTurnCapCancelAndStatus(t *testing.T) {
	a := newTestApp(t)
	origEndpoint, origClient := anthropicEndpoint, aiHTTPClient
	t.Cleanup(func() { anthropicEndpoint, aiHTTPClient = origEndpoint, origClient })
	anthropicEndpoint = "https://anthropic.test/v1/messages"

	// 1. Multi-block text concatenated, and malformed tool input does NOT run clear_canvas.
	var turn atomic.Int32
	var sawToolErr atomic.Bool
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if strings.Contains(string(m.Content), "invalid tool input") {
				sawToolErr.Store(true)
			}
		}
		if turn.Add(1) == 1 {
			return fakeHTTPResp(200, `{"stop_reason":"tool_use","content":[{"type":"text","text":"stale "},{"type":"tool_use","id":"tu1","name":"clear_canvas","input":123}]}`), nil
		}
		return fakeHTTPResp(200, `{"stop_reason":"end_turn","content":[{"type":"text","text":"part1 "},{"type":"text","text":"part2"}]}`), nil
	})}

	res, err := a.runAnthropicLoop(bg, AISettings{Model: "m", APIKey: "k"}, "sys", []AIChatMessage{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Content != "part1 part2" {
		t.Fatalf("content = %q, want %q", res.Content, "part1 part2")
	}
	if len(res.CanvasActions) != 0 {
		t.Fatalf("malformed tool input executed tool: %+v", res.CanvasActions)
	}
	if !sawToolErr.Load() {
		t.Fatal("expected invalid tool input error sent back to model")
	}

	// 2. Hitting the 10-turn cap says so, and keeps what was done.
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return fakeHTTPResp(200, `{"stop_reason":"tool_use","content":[{"type":"text","text":"stale"},{"type":"tool_use","id":"tu","name":"list_tables","input":{}}]}`), nil
	})}
	if res, err := a.runAnthropicLoop(bg, AISettings{Model: "m", APIKey: "k"}, "sys", []AIChatMessage{{Role: "user", Content: "hi"}}); err != nil || res.Content != aiStoppedNote {
		t.Fatalf("at the 10-turn cap: %q, %v", res.Content, err)
	}

	// 3. Non-2xx status without JSON error body returns error.
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		return fakeHTTPResp(http.StatusBadGateway, `{}`), nil
	})}
	if _, err := a.callAnthropic(bg, AISettings{Model: "m", APIKey: "k"}, "sys", nil); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("expected 502 error, got %v", err)
	}

	// 4. Caller context cancellation cancels request.
	cancelCtx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := a.callAnthropic(cancelCtx, AISettings{Model: "m", APIKey: "k"}, "sys", nil); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("expected cancelled context error, got %v", err)
	}
}

func TestOpenAILoopBadInputTurnCapCancelAndStatus(t *testing.T) {
	a := newTestApp(t)
	origEndpoint, origClient := openAIEndpoint, aiHTTPClient
	t.Cleanup(func() { openAIEndpoint, aiHTTPClient = origEndpoint, origClient })
	openAIEndpoint = "https://openai.test/v1/chat/completions"

	// 1. Malformed arguments JSON does NOT execute clear_canvas.
	var turn atomic.Int32
	var sawToolErr atomic.Bool
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if s, ok := m.Content.(string); ok && strings.Contains(s, "invalid tool arguments") {
				sawToolErr.Store(true)
			}
		}
		if turn.Add(1) == 1 {
			return fakeHTTPResp(200, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"clear_canvas","arguments":"{bad json"}}]}}]}`), nil
		}
		return fakeHTTPResp(200, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}]}`), nil
	})}

	res, err := a.runOpenAILoop(bg, AISettings{Model: "m", APIKey: "k"}, "sys", []AIChatMessage{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Content != "done" || len(res.CanvasActions) != 0 || !sawToolErr.Load() {
		t.Fatalf("res=%+v sawToolErr=%v", res, sawToolErr.Load())
	}

	// 2. Hitting the 10-turn cap says so, and keeps what was done.
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return fakeHTTPResp(200, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"list_tables","arguments":"{}"}}]}}]}`), nil
	})}
	if res, err := a.runOpenAILoop(bg, AISettings{Model: "m", APIKey: "k"}, "sys", []AIChatMessage{{Role: "user", Content: "hi"}}); err != nil || res.Content != aiStoppedNote {
		t.Fatalf("at the 10-turn cap: %q, %v", res.Content, err)
	}

	// 3. Non-2xx status without JSON error body returns error.
	aiHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		return fakeHTTPResp(http.StatusServiceUnavailable, `<html>down</html>`), nil
	})}
	if _, err := a.callOpenAI(bg, AISettings{Model: "m", APIKey: "k"}, nil); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("expected 503 error, got %v", err)
	}

	// 4. Caller context cancellation cancels request.
	cancelCtx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := a.callOpenAI(cancelCtx, AISettings{Model: "m", APIKey: "k"}, nil); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("expected cancelled context error, got %v", err)
	}
}

func TestDefaultClaudeDesktopConfigPath(t *testing.T) {
	if got := defaultClaudeDesktopConfigPath("darwin", "/Users/a", ""); got != filepath.Join("/Users/a", "Library", "Application Support", "Claude", "claude_desktop_config.json") {
		t.Fatalf("darwin: %s", got)
	}
	if got := defaultClaudeDesktopConfigPath("windows", `C:\Users\a`, `C:\Users\a\AppData\Roaming`); got != filepath.Join(`C:\Users\a\AppData\Roaming`, "Claude", "claude_desktop_config.json") {
		t.Fatalf("windows with APPDATA: %s", got)
	}
	if got := defaultClaudeDesktopConfigPath("linux", "/home/a", ""); got != filepath.Join("/home/a", ".config", "Claude", "claude_desktop_config.json") {
		t.Fatalf("linux: %s", got)
	}
}

func TestReadFnForPathCaseInsensitive(t *testing.T) {
	cases := map[string]string{
		"DATA.PARQUET": "read_parquet(",
		"DATA.JSON":    "read_json_auto(",
		"DATA.JSONL":   "newline_delimited",
		"DATA.NDJSON":  "newline_delimited",
		"DATA.TSV":     "delim='\t'",
		"DATA.CSV":     "read_csv_auto(",
	}
	for name, want := range cases {
		if got := readFnForPath("/tmp/"+name, name); !strings.Contains(got, want) {
			t.Errorf("readFnForPath(%s) = %q, want substring %q", name, got, want)
		}
	}
}

func TestLoadExtensionEscapesSingleQuotes(t *testing.T) {
	a := newTestApp(t)
	// A quote in the name must stay inside the SQL string literal, never break out.
	err := a.LoadExtension(bg, "nonexistent'; CREATE TABLE pwned AS SELECT 1; --")
	if err == nil {
		t.Fatal("expected error loading nonexistent extension")
	}
	if a.tableExists(bg, "pwned") {
		t.Fatal("SQL injection via LoadExtension executed")
	}
}

func TestWatchAppStateStopsOnContextCancelAndClosedDB(t *testing.T) {
	origPoll := appStatePoll
	appStatePoll = 10 * time.Millisecond
	t.Cleanup(func() { appStatePoll = origPoll })

	// 1. Stops when a.ctx is cancelled (even with stop == nil).
	p1, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	defer p1.Close()
	ctx, cancel := context.WithCancel(context.Background())
	a1 := &App{ctx: ctx, persist: p1}
	done1 := make(chan struct{})
	go func() {
		a1.watchAppState(nil)
		close(done1)
	}()
	cancel()
	select {
	case <-done1:
	case <-time.After(time.Second):
		t.Fatal("watchAppState did not stop on context cancel")
	}

	// 2. Stops when state.db is closed (sql.ErrClosed).
	p2, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	a2 := &App{ctx: context.Background(), persist: p2}
	done2 := make(chan struct{})
	go func() {
		a2.watchAppState(nil)
		close(done2)
	}()
	p2.Close()
	select {
	case <-done2:
	case <-time.After(time.Second):
		t.Fatal("watchAppState did not stop when persist DB closed")
	}
}

func TestFolderStoreGoneTablesSurvivesListTableData(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.sess(bg).store = fs

	if err := a.Exec(bg, `CREATE TABLE keep_t AS SELECT 1 AS id; CREATE TABLE drop_t AS SELECT 2 AS id`); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "keep_t"); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "drop_t"); err != nil {
		t.Fatal(err)
	}
	if r, err := a.RestoreSavedTables(bg); err != nil || !slices.Equal(r, []string{"drop_t", "keep_t"}) {
		t.Fatalf("first restore: %v %v", r, err)
	}

	// Delete drop_t.parquet outside the app, then run a mutating SQL statement
	// (causing tablesync.go to call ListTableData before RestoreSavedTables).
	if err := os.Remove(filepath.Join(dir, "data", "drop_t.parquet")); err != nil {
		t.Fatal(err)
	}
	if err := a.Exec(bg, `INSERT INTO keep_t VALUES (9)`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RestoreSavedTables(bg); err != nil {
		t.Fatal(err)
	}
	if a.tableExists(bg, "drop_t") {
		t.Fatal("drop_t was not dropped after ListTableData ran between delete and RestoreSavedTables")
	}
	if !a.tableExists(bg, "keep_t") {
		t.Fatal("keep_t was unexpectedly dropped")
	}
}

func TestTableExistsAndInTransactionUseCallerContext(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.sess(bg).duck.Exec(`CREATE TABLE t_ctx AS SELECT 1 AS x`); err != nil {
		t.Fatal(err)
	}
	a.ctx = nil // must not panic when a.ctx is nil
	if !a.tableExists(bg, "t_ctx") {
		t.Fatal("tableExists returned false for existing table with nil a.ctx")
	}
	if a.inTransaction(bg) {
		t.Fatal("inTransaction returned true outside transaction with nil a.ctx")
	}
	cancelled, cancel := context.WithCancel(bg)
	cancel()
	if a.tableExists(cancelled, "t_ctx") {
		t.Fatal("tableExists ignored cancelled caller ctx")
	}
	if !a.inTransaction(cancelled) {
		t.Fatal("inTransaction ignored cancelled caller ctx")
	}
}

func TestWatchFingerprintSkipsHiddenDirectories(t *testing.T) {
	dir := t.TempDir()
	hiddenDir := filepath.Join(dir, "canvases", "main", ".hidden")
	if err := os.MkdirAll(hiddenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hiddenDir, "ignored.sql"), []byte("SELECT 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp := watchFingerprint(dir)
	for k := range fp {
		if strings.Contains(k, ".hidden") {
			t.Fatalf("watchFingerprint descended into hidden dir: %s", k)
		}
	}
	snap := snapshotContent(dir)
	for k := range snap {
		if strings.Contains(k, ".hidden") {
			t.Fatalf("snapshotContent descended into hidden dir: %s", k)
		}
	}
}

func TestServiceShutdownStopsPersistTimers(t *testing.T) {
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	oldBounds, oldClose := boundsSaveDelay, closeSettleDelay
	boundsSaveDelay = 15 * time.Millisecond
	closeSettleDelay = 15 * time.Millisecond
	t.Cleanup(func() { boundsSaveDelay, closeSettleDelay = oldBounds, oldClose })

	a := &App{persist: p}
	a.bounds.mu.Lock()
	a.bounds.timer = time.AfterFunc(boundsSaveDelay, a.saveBounds)
	a.bounds.mu.Unlock()
	a.saveOpenWindowsLater()

	if err := a.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	// Timers were stopped and quitting is set; waiting past their delay must not panic or touch closed DB.
	time.Sleep(40 * time.Millisecond)
	a.bounds.mu.Lock()
	bTimer := a.bounds.timer
	a.bounds.mu.Unlock()
	a.windowsMu.Lock()
	cTimer := a.closeTimer
	a.windowsMu.Unlock()
	if bTimer != nil || cTimer != nil {
		t.Fatalf("timers not cleared on shutdown: bounds=%v close=%v", bTimer, cTimer)
	}
}

func TestApplyWindowBoundsOffScreenUnmaximise(t *testing.T) {
	laptop := []*application.Screen{{Bounds: application.Rect{X: 0, Y: 0, Width: 1512, Height: 982}}}

	var boundsCalled, sizeCalled, centerCalled bool
	offScreen := windowBounds{X: 3000, Y: 200, Width: 900, Height: 600, Maximised: true}
	applyWindowBounds(offScreen, laptop,
		func(application.Rect) { boundsCalled = true },
		func(w, h int) { sizeCalled = (w == 900 && h == 600) },
		func() { centerCalled = true },
	)
	if boundsCalled || !sizeCalled || !centerCalled {
		t.Fatalf("off-screen bounds: bounds=%v size=%v center=%v", boundsCalled, sizeCalled, centerCalled)
	}

	boundsCalled, sizeCalled, centerCalled = false, false, false
	onScr := windowBounds{X: 100, Y: 100, Width: 900, Height: 600, Maximised: true}
	applyWindowBounds(onScr, laptop,
		func(r application.Rect) {
			boundsCalled = (r.X == 100 && r.Y == 100 && r.Width == 900 && r.Height == 600)
		},
		func(int, int) { sizeCalled = true },
		func() { centerCalled = true },
	)
	if !boundsCalled || sizeCalled || centerCalled {
		t.Fatalf("on-screen bounds: bounds=%v size=%v center=%v", boundsCalled, sizeCalled, centerCalled)
	}
}

func TestWorkspaceConnectionsSanitizedAliasAndS3Attached(t *testing.T) {
	a := newTestApp(t)
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	a.persist = p

	// Saved connection whose sanitized alias is "my_db".
	if _, err := p.SaveConnection(appstate.Connection{
		Name: "My DB",
		Type: "duckdb",
		DSN:  ":memory:",
	}); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.sess(bg).store = fs

	// Workspace connections.yml with an unsanitized explicit alias and an S3 connection.
	dbFile := filepath.Join(t.TempDir(), "local.duckdb")
	if _, err := a.sess(bg).duck.Exec(`ATTACH '` + dbFile + `' AS tmp_init; DETACH tmp_init`); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, workspace.ConnectionsFile), []byte(`connections:
  - name: Local
    alias: My-DB
    type: duckdb
    path: `+dbFile+`
  - name: Data Lake
    alias: Data-Lake
    type: s3
    bucket: my-bucket
`), 0o644)

	conns, err := a.WorkspaceConnections(bg)
	if err != nil || len(conns) != 2 {
		t.Fatalf("WorkspaceConnections: %v %+v", err, conns)
	}
	if !conns[0].Saved {
		t.Fatalf("unsanitized alias My-DB did not match saved connection My DB: %+v", conns[0])
	}

	// Attach the DuckDB connection and create the S3 secret (simulating a connected S3 entry).
	if _, err := a.ConnectWorkspaceConnection(bg, "My-DB"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.sess(bg).duck.Exec(`CREATE SECRET sqg_s3_data_lake (TYPE HTTP, BEARER_TOKEN 'x')`); err != nil {
		t.Fatal(err)
	}

	out := a.toolListWorkspaceConnections(bg)
	for _, want := range []string{"- My-DB (duckdb", "- Data-Lake (s3"} {
		idx := strings.Index(out, want)
		if idx < 0 {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
		line := out[idx:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		if !strings.Contains(line, "[attached]") {
			t.Errorf("expected [attached] on line %q", line)
		}
	}
}

func TestQuitSavesPendingWindowBounds(t *testing.T) {
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	a := &App{persist: p}
	a.quitting.Store(true)
	a.bounds.mu.Lock()
	a.bounds.timer = time.AfterFunc(time.Hour, a.saveBounds)
	a.bounds.mu.Unlock()
	before, _ := p.Setting(settingWindowBounds)
	a.stopPersistTimers()
	if after, _ := p.Setting(settingWindowBounds); after == before {
		t.Fatal("a pending save was dropped")
	}
}

func TestRemovedTableIsNotReportedGone(t *testing.T) {
	s := &folderStore{dir: t.TempDir()}
	if err := s.RecordTableData("orders", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveTableData("orders"); err != nil {
		t.Fatal(err)
	}
	if gone := s.GoneTables(nil); len(gone) != 0 {
		t.Fatalf("gone: %v", gone)
	}
}
