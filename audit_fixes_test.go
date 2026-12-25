package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
	"sql.garden/internal/appstate"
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
