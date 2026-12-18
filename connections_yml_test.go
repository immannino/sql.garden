package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

func TestSavingAFolderListsTheConnectionsItUses(t *testing.T) {
	a := newTestApp(t)
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	a.persist = p
	dir := t.TempDir()
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.sess(bg).store = fs
	if _, err := fs.LoadCanvasState(); err != nil {
		t.Fatal(err)
	}

	for _, c := range []ConnectionRecord{
		{ID: "c_prod", Name: "Prod", Type: "postgres", DSN: "postgres://me:topsecret@db.internal/trades", ReadOnly: true},
		{ID: "c_other", Name: "Other", Type: "sqlite", DSN: "/somewhere/else.db"},
	} {
		if _, err := a.SaveConnection(c); err != nil {
			t.Fatal(err)
		}
	}
	state := func(sql string) string {
		return `{"version":2,"activeCanvasId":"t1","canvases":[{"id":"t1","name":"Main","nodes":[` +
			`{"id":"q1","kind":"query","name":"Trades","x":0,"y":0,"sql":` + jsonString(sql) + `}]}]}`
	}
	path := filepath.Join(dir, workspace.ConnectionsFile)

	if err := a.SaveCanvasState(bg, state("SELECT 1")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("connections.yml written though no query uses a connection")
	}

	if err := a.SaveCanvasState(bg, state(`SELECT * FROM "prod".public.trades`)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if !strings.Contains(out, "id: c_prod") || !strings.Contains(out, "host: db.internal") {
		t.Fatalf("prod not listed:\n%s", out)
	}
	if strings.Contains(out, "topsecret") || strings.Contains(out, "c_other") {
		t.Fatalf("secret or unused connection written:\n%s", out)
	}

	// A connection added later is picked up (the cache is reset on save).
	if _, err := a.SaveConnection(ConnectionRecord{ID: "c_wh", Name: "Warehouse", Type: "duckdb", DSN: "/wh.duckdb"}); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveCanvasState(bg, state(`SELECT * FROM prod.t JOIN warehouse.main.x USING (id)`)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "id: c_wh") {
		t.Fatalf("warehouse not added:\n%s", b)
	}
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
