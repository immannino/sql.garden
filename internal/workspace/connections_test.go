package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const secret = "hunter2-very-secret"

func TestAddConnectionsNeverWritesSecrets(t *testing.T) {
	dir := t.TempDir()
	conns := []SavedConnection{
		{ID: "c1", Name: "Prod replica", Type: "postgres", DSN: "postgres://readonly:" + secret + "@db.internal:5432/trading?sslmode=require", ReadOnly: true},
		{ID: "c2", Name: "Orders", Type: "mysql", DSN: "host=mysql.local port=3306 user=app passwd='" + secret + "' database=shop"},
		{ID: "c3", Name: "Recon drops", Type: "s3", DSN: `{"bucket":"recon","region":"us-east-1","key":"AKIA123","secret":"` + secret + `"}`},
		{ID: "c4", Name: "Cloud", Type: "duckdb", DSN: "md:analytics?motherduck_token=" + secret + "&saas_mode=true"},
		{ID: "c5", Name: "Local", Type: "sqlite", DSN: "/data/app.db"},
		{ID: "c6", Name: "Weird", Type: "postgres", DSN: "not a dsn " + secret},
		{ID: "c7", Name: "Kept", Type: "postgres", DSNKeychain: "sql.garden/connection:c7"},
	}
	added, err := AddConnections(dir, conns)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != len(conns) {
		t.Fatalf("added %v", added)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ConnectionsFile))
	out := string(b)
	for _, s := range []string{secret, "AKIA123"} {
		if strings.Contains(out, s) {
			t.Fatalf("secret %q written:\n%s", s, out)
		}
	}
	for _, want := range []string{
		"host: db.internal", "port: 5432", "database: trading", "user: readonly",
		"options: {sslmode: require}", "password: {env: PROD_REPLICA_PASSWORD}",
		"host: mysql.local", "password: {env: ORDERS_PASSWORD}",
		"bucket: recon", "secret_key: {env: RECON_DROPS_SECRET_ACCESS_KEY}",
		"path: md:analytics", "token: {env: CLOUD_TOKEN}", "options: {saas_mode: \"true\"}",
		"path: /data/app.db",
		"dsn: {env: WEIRD_DSN}",
		"dsn: {keychain: 'sql.garden/connection:c7'}",
		"alias: prod_replica", "read_only: true",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// What we write passes the workspace's own secret check.
	if probs := checkConnections(dir); len(probs) != 0 {
		t.Fatalf("validate: %v\n%s", probs, out)
	}
}

func TestAddConnectionsKeepsWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConnectionsFile)
	hand := "# our team's connections\nconnections:\n  - id: c1\n    name: Prod replica\n    host: edited-by-hand # keep me\n"
	os.WriteFile(path, []byte(hand), 0o644)

	added, err := AddConnections(dir, []SavedConnection{
		{ID: "c1", Name: "Prod replica", Type: "postgres", DSN: "postgres://u@db/x"},
		{ID: "other-id", Name: "prod replica", Type: "postgres", DSN: "postgres://u@db/x"}, // same alias
	})
	if err != nil || len(added) != 0 {
		t.Fatalf("added %v, err %v", added, err)
	}
	if b, _ := os.ReadFile(path); string(b) != hand {
		t.Fatalf("file changed with nothing to add:\n%s", b)
	}

	added, err = AddConnections(dir, []SavedConnection{{ID: "c2", Name: "Warehouse", Type: "sqlite", DSN: "/w.db"}})
	if err != nil || len(added) != 1 {
		t.Fatalf("added %v, err %v", added, err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{"# our team's connections", "host: edited-by-hand # keep me", "name: Warehouse"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in:\n%s", want, b)
		}
	}
}

func TestUsedBy(t *testing.T) {
	pg := SavedConnection{Name: "Prod Replica", Type: "postgres"}
	s3 := SavedConnection{Name: "drops", Type: "s3", DSN: `{"bucket":"recon"}`}
	cases := []struct {
		c    SavedConnection
		text string
		want bool
	}{
		{pg, `SELECT * FROM prod_replica.public.trades`, true},
		{pg, "prod_replica.public.t", true},
		{pg, `SELECT * FROM "prod_replica".public.trades`, true},
		{pg, `SELECT my_prod_replica.x FROM t`, false},
		{pg, `SELECT * FROM trades -- prod_replica`, false},
		{s3, `read_parquet('s3://recon/eod/*.parquet')`, true},
		{s3, `read_parquet('s3://recon-old/x.parquet')`, false},
	}
	for _, tc := range cases {
		if got := tc.c.UsedBy(tc.text); got != tc.want {
			t.Errorf("%s UsedBy(%s) = %v, want %v", tc.c.Name, tc.text, got, tc.want)
		}
	}
}

func TestStateText(t *testing.T) {
	st := State{Canvases: []Canvas{{Nodes: []Node{{"kind": "query", "sql": `SELECT * FROM "prod_replica".t`, "x": 1.0}}}}}
	if !(SavedConnection{Name: "prod replica", Type: "postgres"}).UsedBy(StateText(st)) {
		t.Fatal("quoted alias in a node's SQL not found")
	}
}

func TestDescribeMalformedFileQueryFallsBackCleanly(t *testing.T) {
	for _, typ := range []string{"sqlite", "duckdb"} {
		fields := describe(SavedConnection{
			ID:       "c1",
			Name:     "Local",
			Type:     typ,
			DSN:      typ + ":///tmp/secret.db?bad=%zz",
			ReadOnly: true,
		})
		var hasPath, hasDSN bool
		for _, f := range fields {
			if f.key == "path" {
				hasPath = true
			}
			if f.key == "dsn" {
				hasDSN = true
			}
		}
		if hasPath || !hasDSN {
			t.Fatalf("%s malformed query: hasPath=%v hasDSN=%v fields=%+v", typ, hasPath, hasDSN, fields)
		}
	}
}
