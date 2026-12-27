package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
)

// testTemplate makes a template folder with one table and the given query.
func testTemplate(t *testing.T, query string) string {
	t.Helper()
	dir := t.TempDir()
	canvas, _ := json.Marshal(map[string]any{
		"tables": []any{map[string]any{"file": "orders.csv", "name": "orders", "nodeId": "t1", "x": 0, "y": 0}},
		"nodes":  []any{map[string]any{"type": "query", "nodeId": "q1", "name": "q", "sql": query}},
	})
	for name, body := range map[string]string{
		"template.json": `{"version":1,"title":"Shop","description":"d","author":"Ada","license":"CC0-1.0"}`,
		"canvas.json":   string(canvas),
		"orders.csv":    "id,total\n1,10\n2,20\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func openTestTemplate(t *testing.T, dir string) *App {
	t.Helper()
	s, err := loadTemplate(bg, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.close() })
	a := &App{ctx: bg}
	a.setActive(s)
	return a
}

// A template's SQL must not reach files, the network or extensions, and
// mustn't be able to turn that back on.
func TestTemplateSessionIsLocked(t *testing.T) {
	a := openTestTemplate(t, testTemplate(t, "SELECT 1"))
	out := t.TempDir()
	secret := filepath.Join(out, "secret.txt")
	if err := os.WriteFile(secret, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT * FROM read_text('` + secret + `')`,
		`SELECT * FROM '` + secret + `'`,
		`SELECT * FROM glob('` + out + `/*')`,
		`COPY orders TO '` + out + `/out.csv'`,
		`EXPORT DATABASE '` + out + `/export'`,
		`ATTACH '` + out + `/x.db'`,
		`SELECT * FROM read_csv('https://example.com/a.csv')`,
		`INSTALL httpfs`,
		`LOAD httpfs`,
		`SET enable_external_access=true`,
		`SET lock_configuration=false`,
		`RESET enable_external_access`,
	} {
		if _, err := a.Query(bg, q); err == nil {
			t.Errorf("%s: ran in a locked session", q)
		}
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 {
		t.Errorf("files were written: %v", entries)
	}
	for name, err := range map[string]error{
		"ImportFromUrl": a.ImportFromUrl(bg, "https://example.com/a.csv", "x"),
		"IngestFromUrl": func() error {
			_, err := a.IngestFromUrl(bg, "https://example.com/a.csv", "x", "append")
			return err
		}(),
		"ConnectSaved": func() error { _, err := a.ConnectSaved(bg, "id"); return err }(),
	} {
		if err != errTemplateLocked {
			t.Errorf("%s: %v, want the template error", name, err)
		}
	}
}

// Ordinary work still runs, and the canvas has the template's cards.
func TestTemplateSessionWorksInMemory(t *testing.T) {
	a := openTestTemplate(t, testTemplate(t, "SELECT sum(total) FROM orders"))
	restored, err := a.RestoreSavedTables(bg)
	if err != nil || !slices.Equal(restored, []string{"orders"}) {
		t.Fatalf("restored %v, %v", restored, err)
	}
	if err := a.Exec(bg, `INSERT INTO orders VALUES (3, 30)`); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "orders"); err != nil {
		t.Fatal(err)
	}
	js, err := a.LoadCanvasState(bg)
	if err != nil {
		t.Fatal(err)
	}
	var st workspace.State
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, n := range st.Canvases[0].Nodes {
		kinds = append(kinds, n["kind"].(string))
	}
	if !slices.Equal(kinds, []string{"table", "query"}) {
		t.Fatalf("cards %v", kinds)
	}
	info := infoOf(a.sess(bg).store)
	if info.Kind != "template" || info.Name != "Shop" || info.Author != "Ada" {
		t.Errorf("info %+v", info)
	}
	if got := a.toolGetWorkspace(bg); !strings.Contains(got, "access is off") {
		t.Errorf("get_workspace: %s", got)
	}
}

// Saving a template writes its cards and its original tables to a normal
// workspace.
func TestSaveTemplateAsWorkspace(t *testing.T) {
	a := openTestTemplate(t, testTemplate(t, "SELECT 1"))
	if err := a.Exec(bg, `DELETE FROM orders`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	info, err := a.saveAsWorkspace(bg, dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != "folder" {
		t.Fatalf("info %+v", info)
	}
	if _, err := a.RestoreSavedTables(bg); err != nil {
		t.Fatal(err)
	}
	r, err := a.Query(bg, `SELECT count(*) AS n FROM orders`)
	if err != nil || r.Rows[0]["n"] != int64(2) {
		t.Fatalf("rows %v, %v", r.Rows, err)
	}
}

func TestTemplateExploreTabs(t *testing.T) {
	dir := testTemplate(t, "SELECT * FROM orders")
	path := filepath.Join(dir, "canvas.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"explore":[{"name":"Dash","dashboard":true,"rows":[["q1"]]}],` + string(raw[1:])
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := loadTemplate(bg, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	var state workspace.State
	if err := json.Unmarshal([]byte(s.store.(*templateStore).canvas), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Explore) != 1 || state.Explore[0].Rows[0][0] != "q1" {
		t.Fatalf("explore tabs: %+v", state.Explore)
	}
}

func TestLoadTemplateRejects(t *testing.T) {
	bad := testTemplate(t, "SELECT 1")
	if err := os.WriteFile(filepath.Join(bad, "extra.sh"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	web := testTemplate(t, "SELECT 1")
	if err := os.WriteFile(filepath.Join(web, "template.json"), []byte(`{"version":1,"title":"t","description":"d","author":"a","license":"l","webData":[{"table":"w","url":"https://example.com/w.csv","format":"csv","sample":"w.csv"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(web, "w.csv"), []byte("a\n1\n"), 0o600) //nolint:errcheck
	for dir, want := range map[string]string{bad: "extra.sh", web: "from the web"} {
		if _, err := loadTemplate(bg, dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want one about %q", err, want)
		}
	}
}

// Templates aren't reopened at the next launch, or confused with the app's
// own canvases.
func TestTemplateStoreKey(t *testing.T) {
	ts := &templateStore{dir: "/x"}
	if k := storeKey(ts); k != "template:/x" {
		t.Errorf("key %q", k)
	}
	a := &App{}
	a.bindWindow(1, "w1", &session{store: appStore{}})
	a.bindWindow(2, "w2", &session{store: ts})
	if keys := a.openWindowKeys(); !slices.Equal(keys, []string{"app"}) {
		t.Errorf("open windows %v", keys)
	}
}
