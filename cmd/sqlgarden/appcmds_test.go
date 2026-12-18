package main

import (
	"encoding/json"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
)

// useTestState points the CLI at a temporary app folder with an in-memory
// credential store, and returns a way to open it again to check results.
func useTestState(t *testing.T) (*appstate.MemSecrets, func() *appstate.DB) {
	t.Helper()
	dir := t.TempDir()
	secrets := appstate.NewMemSecrets()
	origOpen, origTerm, origStdin := openState, isTerminal, stdin
	openState = func(string) (*appstate.DB, error) { return appstate.Open(dir, secrets) }
	isTerminal = func() bool { return false }
	t.Cleanup(func() { openState, isTerminal, stdin = origOpen, origTerm, origStdin })
	return secrets, func() *appstate.DB {
		db, err := appstate.Open(dir, secrets)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
}

const pgDSN = "postgres://trader:hunter2-secret@db.internal:5432/positions?sslmode=require"

func TestConnectionCommands(t *testing.T) {
	secrets, open := useTestState(t)
	t.Setenv("PG_DSN", pgDSN)

	if code, stdout, stderr := runCLI("connection", "add", "Prod DB", "--type", "postgres", "--from-env", "PG_DSN"); code != 0 || !strings.Contains(stdout, "alias prod_db") {
		t.Fatalf("add: %d %s %s", code, stdout, stderr)
	}
	conns, _ := open().ListConnections()
	if len(conns) != 1 || conns[0].DSN != pgDSN || !conns[0].ReadOnly || !secrets.Has(appstate.KeyringAccount(conns[0].ID)) {
		t.Fatalf("stored: %+v", conns)
	}

	// A secret is never an argument, and without a terminal there's no prompt.
	if code, _, stderr := runCLI("connection", "add", "Other", "--type", "postgres"); code != 2 || !strings.Contains(stderr, "--from-env") {
		t.Fatalf("no secret source: %d %s", code, stderr)
	}
	// Same alias as an existing connection.
	if code, _, stderr := runCLI("connection", "add", "prod-db", "--type", "duckdb", "--path", "/x.duckdb"); code != 2 || !strings.Contains(stderr, "alias prod_db") {
		t.Fatalf("alias clash: %d %s", code, stderr)
	}
	if code, _, stderr := runCLI("connection", "add", "wh", "--type", "duckdb"); code != 2 || !strings.Contains(stderr, "--path") {
		t.Fatalf("duckdb without --path: %d %s", code, stderr)
	}
	stdin = strings.NewReader("/data/wh.duckdb\n")
	if code, _, stderr := runCLI("connection", "add", "Warehouse", "--type", "duckdb", "--path", "/data/wh.duckdb", "--read-write"); code != 0 {
		t.Fatalf("add duckdb: %d %s", code, stderr)
	}
	t.Setenv("S3_KEY", "AKIATESTKEY")
	t.Setenv("S3_SECRET", "s3-secret")
	if code, _, stderr := runCLI("connection", "add", "Lake", "--type", "s3", "--bucket", "lake", "--key-id-env", "S3_KEY"); code != 2 || !strings.Contains(stderr, "both") {
		t.Fatalf("s3 half credentials: %d %s", code, stderr)
	}
	if code, _, stderr := runCLI("connection", "add", "Lake", "--type", "s3", "--bucket", "lake", "--prefix", "raw/", "--key-id-env", "S3_KEY", "--secret-env", "S3_SECRET"); code != 0 {
		t.Fatalf("add s3: %d %s", code, stderr)
	}

	code, stdout, _ := runCLI("connection", "list")
	if code != 0 || strings.Contains(stdout, "hunter2") || strings.Contains(stdout, "s3-secret") || strings.Contains(stdout, "AKIA") ||
		!strings.Contains(stdout, "postgres://trader@db.internal:5432/positions") || !strings.Contains(stdout, "s3://lake/raw/") || !strings.Contains(stdout, "read-write") {
		t.Fatalf("list:\n%s", stdout)
	}
	code, stdout, _ = runCLI("connection", "list", "--json")
	var rows []map[string]any
	if code != 0 || json.Unmarshal([]byte(stdout), &rows) != nil || len(rows) != 3 || strings.Contains(stdout, "hunter2") {
		t.Fatalf("list --json: %s", stdout)
	}

	// set: rename keeps the stored string; --stdin replaces it.
	if code, _, stderr := runCLI("connection", "set", "prod_db", "--rename", "Positions"); code != 0 {
		t.Fatalf("rename: %d %s", code, stderr)
	}
	stdin = strings.NewReader("postgres://trader:new-pass@db2.internal/positions\n")
	if code, _, stderr := runCLI("connection", "set", "positions", "--dsn", "--stdin", "--read-write"); code != 0 {
		t.Fatalf("set dsn: %d %s", code, stderr)
	}
	c, _ := open().GetConnection(conns[0].ID)
	if c.Name != "Positions" || c.DSN != "postgres://trader:new-pass@db2.internal/positions" || c.ReadOnly {
		t.Fatalf("after set: %+v", c)
	}
	if code, _, stderr := runCLI("connection", "set", "Positions"); code != 2 || !strings.Contains(stderr, "nothing to change") {
		t.Fatalf("empty set: %d %s", code, stderr)
	}
	// set on S3 keeps what isn't mentioned.
	if code, _, stderr := runCLI("connection", "set", "lake", "--region", "eu-west-1"); code != 0 {
		t.Fatalf("s3 set: %d %s", code, stderr)
	}
	all, _ := open().ListConnections()
	var lake appstate.Connection
	for _, x := range all {
		if x.Name == "Lake" {
			lake = x
		}
	}
	var cfg map[string]string
	_ = json.Unmarshal([]byte(lake.DSN), &cfg)
	if cfg["bucket"] != "lake" || cfg["secret"] != "s3-secret" || cfg["region"] != "eu-west-1" {
		t.Fatalf("s3 after set: %v", cfg)
	}

	if code, _, stderr := runCLI("connection", "rm", "Positions"); code != 0 {
		t.Fatalf("rm: %d %s", code, stderr)
	}
	if secrets.Has(appstate.KeyringAccount(conns[0].ID)) {
		t.Fatal("rm left the connection string in the credential store")
	}
	if code, _, stderr := runCLI("connection", "rm", "Positions"); code != 2 || !strings.Contains(stderr, "no saved connection") {
		t.Fatalf("rm again: %d %s", code, stderr)
	}
}

func TestConfigCommands(t *testing.T) {
	secrets, open := useTestState(t)

	code, stdout, _ := runCLI("config", "list")
	if code != 0 || !strings.Contains(stdout, "theme") || !strings.Contains(stdout, "ai.api_key   (not set)") {
		t.Fatalf("list:\n%s", stdout)
	}
	if code, stdout, _ := runCLI("config", "set", "theme", "dark"); code != 0 || stdout != "theme = dark\n" {
		t.Fatalf("set theme: %d %q", code, stdout)
	}
	if code, _, stderr := runCLI("config", "set", "theme", "purple"); code != 2 || !strings.Contains(stderr, "system, light, dark") {
		t.Fatalf("bad theme: %d %s", code, stderr)
	}
	if code, _, _ := runCLI("config", "set", "ai.enabled", "true"); code != 0 {
		t.Fatal("ai.enabled")
	}
	if code, _, stderr := runCLI("config", "set", "ai.api_key", "sk-plain"); code != 2 || !strings.Contains(stderr, "secret") {
		t.Fatalf("secret as argument: %d %s", code, stderr)
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-test")
	if code, stdout, _ := runCLI("config", "set", "ai.api_key", "--from-env", "ANTHROPIC_API_KEY"); code != 0 || stdout != "ai.api_key = (set)\n" {
		t.Fatalf("set secret: %d %q", code, stdout)
	}
	if code, stdout, _ := runCLI("config", "get", "ai.api_key"); code != 0 || stdout != "(set)\n" {
		t.Fatalf("get secret: %d %q", code, stdout)
	}
	if code, _, stderr := runCLI("config", "get", "nope"); code != 2 || !strings.Contains(stderr, "unknown setting") {
		t.Fatalf("unknown: %d %s", code, stderr)
	}

	// The app reads exactly what it would have written itself.
	db := open()
	app, _ := db.Setting(appstate.AppSettingsKey)
	ai, _ := db.SecretSetting(appstate.AISettingsKey)
	rawAI, _ := db.Setting(appstate.AISettingsKey)
	if app != `{"theme":"dark"}` || !strings.Contains(ai, `"apiKey":"sk-ant-test"`) || !strings.Contains(ai, `"enabled":true`) ||
		!strings.Contains(ai, `"model":"claude-sonnet-4-6"`) || strings.Contains(rawAI, "sk-ant-test") {
		t.Fatalf("stored: app=%s ai=%s raw=%s", app, ai, rawAI)
	}

	if code, stdout, _ := runCLI("config", "unset", "ai.api_key"); code != 0 || stdout != "ai.api_key = (not set)\n" {
		t.Fatalf("unset: %d %q", code, stdout)
	}
	if secrets.Has(appstate.SettingAccount(appstate.AISettingsKey, "apiKey")) {
		t.Fatal("unset left the key in the credential store")
	}
}
