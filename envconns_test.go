package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

// A workspace's DuckDB-file connection whose path comes from the active
// environment: listed, refused while the variable is missing, connected and
// queryable once it's set, and pointed elsewhere by switching environment.
func TestWorkspaceConnectionsFollowTheEnvironment(t *testing.T) {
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

	// Two DuckDB files standing in for dev and prod.
	for _, env := range []string{"dev", "prod"} {
		file := filepath.Join(t.TempDir(), env+".duckdb")
		if _, err := a.sess(bg).duck.Exec(`ATTACH '` + file + `' AS mk`); err != nil {
			t.Fatal(err)
		}
		a.sess(bg).duck.Exec(`CREATE TABLE mk.main.trades AS SELECT '` + env + `' AS env`)
		a.sess(bg).duck.Exec(`DETACH mk`)
		if err := p.SetVariable(env, appstate.Variable{Name: "WH_PATH", Value: file}); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, workspace.ConnectionsFile), []byte(`connections:
  - name: Warehouse
    type: duckdb
    path: { env: WH_PATH }
`), 0o644)

	conns, err := a.WorkspaceConnections(bg)
	if err != nil || len(conns) != 1 {
		t.Fatalf("%v %+v", err, conns)
	}
	if c := conns[0]; c.Alias != "warehouse" || strings.Join(c.Missing, ",") != "WH_PATH" || c.Fingerprint != "" {
		t.Fatalf("with no environment: %+v", c)
	}
	if _, err := a.ConnectWorkspaceConnection(bg, "warehouse"); err == nil || !strings.Contains(err.Error(), "WH_PATH") {
		t.Fatalf("connecting without WH_PATH: %v", err)
	}

	envOf := func() string {
		t.Helper()
		res, err := a.Query(bg, "SELECT env FROM warehouse.main.trades")
		if err != nil {
			t.Fatal(err)
		}
		return res.Rows[0]["env"].(string)
	}
	p.SetActiveEnvironment("dev")
	conns, _ = a.WorkspaceConnections(bg)
	devFP := conns[0].Fingerprint
	if len(conns[0].Missing) != 0 || devFP == "" || strings.Join(conns[0].Variables, ",") != "WH_PATH" {
		t.Fatalf("in dev: %+v", conns[0])
	}
	if alias, err := a.ConnectWorkspaceConnection(bg, "warehouse"); err != nil || alias != "warehouse" {
		t.Fatalf("connect in dev: %q %v", alias, err)
	}
	if got := envOf(); got != "dev" {
		t.Fatalf("dev reads %q", got)
	}
	// Read-only by default.
	if _, err := a.Query(bg, "CREATE TABLE warehouse.main.x AS SELECT 1"); err == nil {
		t.Fatal("wrote to a read-only workspace connection")
	}

	p.SetActiveEnvironment("prod")
	conns, _ = a.WorkspaceConnections(bg)
	if conns[0].Fingerprint == devFP {
		t.Fatal("fingerprint didn't change with the environment")
	}
	if _, err := a.ConnectWorkspaceConnection(bg, "warehouse"); err != nil {
		t.Fatal(err)
	}
	if got := envOf(); got != "prod" {
		t.Fatalf("after switching, reads %q", got)
	}
	if out := a.toolListWorkspaceConnections(bg); !strings.Contains(out, "Environment: prod") || !strings.Contains(out, "warehouse (duckdb, read-only)") || !strings.Contains(out, "[attached]") {
		t.Fatalf("tool output:\n%s", out)
	}
	if err := a.DisconnectWorkspaceConnection(bg, "warehouse", "duckdb"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ConnectWorkspaceConnection(bg, "nope"); err == nil {
		t.Fatal("connected an alias that isn't listed")
	}
}
