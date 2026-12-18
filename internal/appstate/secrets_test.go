package appstate

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

const testDSN = "postgres://trader:hunter2-secret@db.internal:5432/positions"

func rawDSN(t *testing.T, p *DB, id string) (string, int) {
	t.Helper()
	var dsn string
	var inKeyring int
	if err := p.db.QueryRow(`SELECT COALESCE(dsn, ''), dsn_in_keyring FROM saved_connections WHERE id = ?`, id).Scan(&dsn, &inKeyring); err != nil {
		t.Fatal(err)
	}
	return dsn, inKeyring
}

func TestConnectionDSNGoesToCredentialStore(t *testing.T) {
	secrets := NewMemSecrets()
	p, err := Open(t.TempDir(), secrets)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	c, err := p.SaveConnection(Connection{Name: "prod", Type: "postgres", DSN: testDSN})
	if err != nil {
		t.Fatal(err)
	}
	if dsn, flag := rawDSN(t, p, c.ID); dsn != "" || flag != 1 {
		t.Fatalf("state.db row = (%q, %d), want ('', 1)", dsn, flag)
	}
	if secrets.m[KeyringAccount(c.ID)] != testDSN {
		t.Fatalf("credential store has %q", secrets.m[KeyringAccount(c.ID)])
	}

	got, err := p.GetConnection(c.ID)
	if err != nil || got.DSN != testDSN {
		t.Fatalf("getConnection DSN = %q, %v", got.DSN, err)
	}
	list, err := p.ListConnections()
	if err != nil || len(list) != 1 || list[0].DSN != testDSN {
		t.Fatalf("listConnections = %+v, %v", list, err)
	}

	if err := p.DeleteConnection(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.m[KeyringAccount(c.ID)]; ok {
		t.Fatal("secret left in credential store after delete")
	}
}

func TestConnectionDSNFallsBackToSQLiteWithoutStore(t *testing.T) {
	secrets := NewMemSecrets()
	secrets.fail = true
	p, err := Open(t.TempDir(), secrets)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	c, err := p.SaveConnection(Connection{Name: "prod", Type: "postgres", DSN: testDSN})
	if err != nil {
		t.Fatal(err)
	}
	if dsn, flag := rawDSN(t, p, c.ID); dsn != testDSN || flag != 0 {
		t.Fatalf("state.db row = (%q, %d), want the DSN kept in place", dsn, flag)
	}
	if got, _ := p.GetConnection(c.ID); got.DSN != testDSN {
		t.Fatalf("getConnection DSN = %q", got.DSN)
	}
}

// A state.db written by an older version (no dsn_in_keyring column, DSN in
// plain text) is migrated by MigrateSecrets, and the password is gone from the file.
func TestLegacyPlaintextDSNIsMigrated(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "state.db")
	old, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`
		CREATE TABLE saved_connections (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, type TEXT NOT NULL, dsn TEXT,
			read_only INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL DEFAULT (strftime('%s','now')));
		PRAGMA secure_delete = OFF;
		INSERT INTO saved_connections (id, name, type, dsn) VALUES
			('conn_1', 'prod', 'postgres', '` + testDSN + `'),
			('conn_2', 'local file', 'duckdb', ''),
			('conn_old', 'deleted long ago', 'postgres', 'postgres://ops:old-deleted-pw@h/db' || printf('%.9000c', '-'));
		DELETE FROM saved_connections WHERE id = 'conn_old';
	`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	if raw, _ := os.ReadFile(dbPath); !bytes.Contains(raw, []byte("old-deleted-pw")) {
		t.Fatal("test setup: the deleted connection's password should linger in the legacy file")
	}

	secrets := NewMemSecrets()
	p, err := Open(dir, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if dsn, _ := rawDSN(t, p, "conn_1"); dsn != testDSN {
		t.Fatal("Open alone moved a secret; only MigrateSecrets should")
	}
	if err := p.MigrateSecrets(); err != nil {
		t.Fatal(err)
	}
	if dsn, flag := rawDSN(t, p, "conn_1"); dsn != "" || flag != 1 {
		t.Fatalf("conn_1 row = (%q, %d), want migrated", dsn, flag)
	}
	if dsn, flag := rawDSN(t, p, "conn_2"); dsn != "" || flag != 0 {
		t.Fatalf("conn_2 row = (%q, %d), empty DSN should stay as is", dsn, flag)
	}
	if got, _ := p.GetConnection("conn_1"); got.DSN != testDSN {
		t.Fatalf("getConnection DSN = %q", got.DSN)
	}
	p.Close()

	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, pw := range []string{"hunter2-secret", "old-deleted-pw"} {
		if bytes.Contains(raw, []byte(pw)) {
			t.Fatalf("%q still present in state.db bytes after migration", pw)
		}
	}
}

// Opt-in: SQLGARDEN_KEYRING_LIVE=1 go test -run Live . exercises the real OS
// credential store under a throwaway service name, and cleans up after itself.
func TestOSKeyringLive(t *testing.T) {
	if os.Getenv("SQLGARDEN_KEYRING_LIVE") == "" {
		t.Skip("set SQLGARDEN_KEYRING_LIVE=1 to run against the OS credential store")
	}
	k := OSKeyring{service: "sql.garden.test"}
	p, err := Open(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	c, err := p.SaveConnection(Connection{Name: "live", Type: "postgres", DSN: testDSN + "?q='it''s'&x=$HOME"})
	if err != nil {
		t.Fatal(err)
	}
	defer k.Delete(KeyringAccount(c.ID))
	if dsn, flag := rawDSN(t, p, c.ID); dsn != "" || flag != 1 {
		t.Fatalf("state.db row = (%q, %d): credential store not used", dsn, flag)
	}
	got, err := p.GetConnection(c.ID)
	if err != nil || got.DSN != testDSN+"?q='it''s'&x=$HOME" {
		t.Fatalf("round trip = %q, %v", got.DSN, err)
	}
	if err := p.DeleteConnection(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get(KeyringAccount(c.ID)); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("after delete, Get err = %v", err)
	}
}

func TestSecretSettingFields(t *testing.T) {
	secrets := NewMemSecrets()
	p, err := Open(t.TempDir(), secrets)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	in := `{"enabled":true,"provider":"anthropic","apiKey":"sk-ant-very-secret","model":"m","userPrompt":"be brief"}`
	if err := p.SetSecretSetting(AISettingsKey, in); err != nil {
		t.Fatal(err)
	}
	stored, _ := p.Setting(AISettingsKey)
	if bytes.Contains([]byte(stored), []byte("sk-ant-very-secret")) || !bytes.Contains([]byte(stored), []byte(`"userPrompt":"be brief"`)) {
		t.Fatalf("stored setting = %s; want the key replaced and the rest kept", stored)
	}
	got, err := p.SecretSetting(AISettingsKey)
	if err != nil || !bytes.Contains([]byte(got), []byte(`"apiKey":"sk-ant-very-secret"`)) {
		t.Fatalf("getSecretSetting = %s, %v", got, err)
	}

	// Clearing the key removes it from the credential store.
	if err := p.SetSecretSetting(AISettingsKey, `{"apiKey":""}`); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.m[SettingAccount(AISettingsKey, "apiKey")]; ok {
		t.Fatal("cleared API key left in the credential store")
	}
}

func TestLegacySecretSettingsAreMigrated(t *testing.T) {
	dir := t.TempDir()
	p, err := Open(dir, nil) // an older version: no credential store
	if err != nil {
		t.Fatal(err)
	}
	_ = p.SetSetting(S3CredentialsKey, `{"key":"AKIAOLDKEY","secret":"old-s3-secret","region":"eu-west-1","endpoint":""}`)
	p.Close()

	secrets := NewMemSecrets()
	p, err = Open(dir, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.MigrateSecrets(); err != nil {
		t.Fatal(err)
	}
	stored, _ := p.Setting(S3CredentialsKey)
	if bytes.Contains([]byte(stored), []byte("old-s3-secret")) || bytes.Contains([]byte(stored), []byte("AKIAOLDKEY")) {
		t.Fatalf("stored = %s; want key and secret moved", stored)
	}
	got, _ := p.SecretSetting(S3CredentialsKey)
	if !bytes.Contains([]byte(got), []byte(`"secret":"old-s3-secret"`)) || !bytes.Contains([]byte(got), []byte(`"region":"eu-west-1"`)) {
		t.Fatalf("getSecretSetting = %s", got)
	}
	p.Close()
	raw, _ := os.ReadFile(filepath.Join(dir, "state.db"))
	if bytes.Contains(raw, []byte("old-s3-secret")) {
		t.Fatal("S3 secret still present in state.db bytes after migration")
	}
}

func TestDataVersionMovesOnlyForOtherWriters(t *testing.T) {
	dir := t.TempDir()
	app, err := Open(dir, NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	cli, err := Open(dir, NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	v0, _ := app.DataVersion()
	if err := app.SetSetting("x", "1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := app.DataVersion(); v != v0 {
		t.Fatalf("own write moved data_version %d → %d", v0, v)
	}
	if _, err := cli.SaveConnection(Connection{Name: "wh", Type: "duckdb", DSN: "/wh.duckdb"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := app.DataVersion(); v == v0 {
		t.Fatal("another connection's write didn't move data_version")
	}
}
