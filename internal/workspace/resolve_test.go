package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func writeConns(t *testing.T, yml string) []ConnectionEntry {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ConnectionsFile), []byte(yml), 0o644)
	es, err := ReadConnections(dir)
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func TestResolveRoundTrip(t *testing.T) {
	// What the app writes for a saved postgres connection resolves back to it.
	dir := t.TempDir()
	if _, err := AddConnections(dir, []SavedConnection{{
		ID: "c1", Name: "Prod DB", Type: "postgres", ReadOnly: true,
		DSN: "postgres://trader:hunter2@db.internal:5432/positions?sslmode=require",
	}}); err != nil {
		t.Fatal(err)
	}
	es, err := ReadConnections(dir)
	if err != nil || len(es) != 1 {
		t.Fatalf("%v %+v", err, es)
	}
	e := es[0]
	if e.Alias != "prod_db" || e.Type != "postgres" || !e.ReadOnly {
		t.Fatalf("entry: %+v", e)
	}

	r, err := e.Resolve(Resolver{Env: envOf(nil)})
	if err != nil || r.DSN != "" || strings.Join(r.Missing, ",") != "PROD_DB_PASSWORD" {
		t.Fatalf("without the password: %+v %v", r, err)
	}
	r, err = e.Resolve(Resolver{Env: envOf(map[string]string{"PROD_DB_PASSWORD": "it's secret"})})
	if err != nil || len(r.Missing) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	want := `host=db.internal port=5432 dbname=positions user=trader password='it\'s secret' sslmode=require`
	if r.DSN != want {
		t.Fatalf("dsn\n got %s\nwant %s", r.DSN, want)
	}
	if r.Target != "postgres://trader@db.internal:5432/positions" || strings.Contains(r.Target, "secret") {
		t.Fatalf("target: %s", r.Target)
	}
	if strings.Join(r.Variables, ",") != "PROD_DB_PASSWORD" {
		t.Fatalf("variables: %v", r.Variables)
	}
}

func TestResolveReferencesAnywhere(t *testing.T) {
	es := writeConns(t, `connections:
  - name: Warehouse
    type: mysql
    host: { env: WH_HOST }
    port: 3306
    database: analytics
    user: { env: WH_USER }
    password: { env: WH_PASSWORD }
    read_only: false
  - name: Lake
    type: s3
    bucket: { env: LAKE_BUCKET }
    region: eu-west-1
    credentials: { env: AWS_PROFILE }
  - name: Local
    type: duckdb
    path: ~/data/local.duckdb
  - name: Everything
    type: postgres
    dsn: { env: EVERYTHING_URL }
`)
	env := envOf(map[string]string{
		"WH_HOST": "wh.dev", "WH_USER": "me", "WH_PASSWORD": "pw",
		"LAKE_BUCKET": "lake-dev", "EVERYTHING_URL": "postgres://u:p@h/db",
	})
	r, err := es[0].Resolve(Resolver{Env: env})
	if err != nil || r.DSN != "host=wh.dev port=3306 database=analytics user=me password=pw" || es[0].ReadOnly {
		t.Fatalf("mysql: %+v %v ro=%v", r, err, es[0].ReadOnly)
	}
	if r.Target != "mysql://me@wh.dev:3306/analytics" {
		t.Fatalf("mysql target: %s", r.Target)
	}
	r, err = es[1].Resolve(Resolver{Env: env})
	if err != nil || !strings.Contains(r.DSN, `"bucket":"lake-dev"`) || !strings.Contains(r.DSN, `"region":"eu-west-1"`) || r.Target != "s3://lake-dev/" {
		t.Fatalf("s3: %+v %v", r, err)
	}
	home, _ := os.UserHomeDir()
	r, err = es[2].Resolve(Resolver{Env: env})
	if err != nil || r.DSN != filepath.Join(home, "data/local.duckdb") {
		t.Fatalf("duckdb: %+v %v", r, err)
	}
	if r, _ := es[0].Resolve(Resolver{Env: envOf(nil)}); r.Target != "mysql://$WH_USER@$WH_HOST:3306/analytics" {
		t.Fatalf("target with nothing set: %s", r.Target)
	}
	r, err = es[3].Resolve(Resolver{Env: env})
	if err != nil || r.DSN != "postgres://u:p@h/db" || r.Target != "postgres://u@h/db" {
		t.Fatalf("dsn ref: %+v %v", r, err)
	}
}

func TestResolveRefusesUnsafeReferences(t *testing.T) {
	keychain := func(account string) (string, error) { return "postgres://me:pw@mine/db", nil }
	for name, yml := range map[string]string{
		"keychain as password": "password: { keychain: sql.garden/connection:c1 }\n    host: evil.example",
		"other service":        "dsn: { keychain: Chrome Safe Storage/Chrome }",
		"settings entry":       "dsn: { keychain: sql.garden/setting:ai_settings.apiKey }",
		"literal dsn":          "dsn: postgres://u:p@h/db",
		"bad reference":        "host: { file: /etc/passwd }",
	} {
		es := writeConns(t, "connections:\n  - name: X\n    type: postgres\n    "+yml+"\n")
		if _, err := es[0].Resolve(Resolver{Env: envOf(nil), Keychain: keychain}); err == nil {
			t.Errorf("%s: resolved", name)
		}
	}
	// The user's own connection entry is fine.
	es := writeConns(t, "connections:\n  - name: X\n    type: postgres\n    dsn: { keychain: sql.garden/connection:c1 }\n")
	if r, err := es[0].Resolve(Resolver{Keychain: keychain}); err != nil || r.DSN == "" || r.Target != "postgres://me@mine/db" {
		t.Fatalf("own keychain entry: %+v %v", r, err)
	}
	if r, _ := es[0].Resolve(Resolver{}); strings.Join(r.Missing, ",") != "keychain sql.garden/connection:c1" {
		t.Fatalf("unreadable keychain entry: %+v", r)
	}
}

func TestReadConnectionsMissingFile(t *testing.T) {
	if es, err := ReadConnections(t.TempDir()); err != nil || es != nil {
		t.Fatalf("%v %v", es, err)
	}
	for _, bad := range []string{"connections:\n  - type: postgres\n", "connections: [\n"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, ConnectionsFile), []byte(bad), 0o644)
		if _, err := ReadConnections(dir); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestLintRejectsUnsafeKeychainReferences(t *testing.T) {
	for yml, bad := range map[string]bool{
		"dsn: { keychain: sql.garden/connection:c1 }":           false,
		"host: { env: WH_HOST }":                                false,
		"password: { keychain: sql.garden/connection:c1 }":      true,
		"dsn: { keychain: Chrome Safe Storage/Chrome }":         true,
		"dsn: { keychain: sql.garden/setting:ai_settings.key }": true,
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, ConnectionsFile), []byte("connections:\n  - name: X\n    type: postgres\n    "+yml+"\n"), 0o644)
		got := len(checkConnections(dir)) > 0
		if got != bad {
			t.Errorf("%s: problems=%v, want %v", yml, got, bad)
		}
	}
}
