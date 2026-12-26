package main

import (
	"os"
	"testing"

	"sql.garden/internal/appstate"
	"sql.garden/internal/tunnel/tunneltest"
)

func TestConnectThroughSSH(t *testing.T) {
	dsn := os.Getenv("SQG_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("SQG_TEST_POSTGRES isn't set")
	}
	host := tunneltest.SSH(t)
	a := newTestApp(t)
	alias, err := a.connect(bg, appstate.Connection{Name: "far", Type: "postgres", DSN: dsn, ReadOnly: true, SSHHost: host})
	if err != nil {
		t.Fatal(err)
	}
	through := func(catalog, schema, query string) error {
		_, err := a.QueryPreviewIn(bg, catalog, schema, query, 5)
		return err
	}
	if err := through(alias, "", "SELECT 1"); err != nil {
		t.Fatalf("server query: %v", err)
	}
	if err := through(alias, "public", "SELECT count(*) FROM information_schema.tables"); err != nil {
		t.Fatalf("through DuckDB: %v", err)
	}

	// Without ssh nothing answers, so both went through it.
	via := a.sess(bg).pg.get(alias).tunnel
	via.Close()
	a.sess(bg).pg.get(alias).close()
	if err := through(alias, "", "SELECT 2"); err == nil {
		t.Fatal("a server query went round the tunnel")
	}
	if err := a.DisconnectNamed(bg, "far", "postgres"); err != nil {
		t.Fatal(err)
	}
}
