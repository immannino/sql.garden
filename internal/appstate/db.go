// Package appstate is the desktop app's own storage: state.db (settings,
// saved connections, the app-storage canvas and its tables) plus the OS
// credential store for secrets. The app and the sqlgarden CLI both use it.
package appstate

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sql.garden/internal/tunnel"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Settings keys shared by the app and the CLI.
const (
	AppSettingsKey   = "app_settings"   // {theme}
	AISettingsKey    = "ai_settings"    // {enabled, provider, apiKey, model, userPrompt}
	S3CredentialsKey = "s3_credentials" // {key, secret, region, endpoint}
)

// Dir is the app's data folder: <user config dir>/sql.garden.
func Dir() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("finding config dir: %w", err)
	}
	return filepath.Join(configDir, "sql.garden"), nil
}

// DataVersion changes whenever another process (the sqlgarden CLI) commits
// to state.db; this process's own writes leave it alone.
func (p *DB) DataVersion() (int64, error) {
	var v int64
	err := p.db.QueryRow(`PRAGMA data_version`).Scan(&v)
	return v, err
}

// DB wraps the SQLite database used to store app state.
type DB struct {
	db      *sql.DB
	dataDir string // directory where parquet snapshots are written

	secrets       Secrets // OS credential store for connection strings; nil = keep in SQLite
	keyringWarned bool
}

// OpenDefault opens the app's own state.db, with secrets in the OS credential store.
func OpenDefault() (*DB, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	return Open(dir, NewOSKeyring())
}

// Open opens (creating if needed) the state database in appDir.
func Open(appDir string, secrets Secrets) (*DB, error) {
	dataDir := filepath.Join(appDir, "data")

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating data dir: %w", err)
	}

	dbPath := filepath.Join(appDir, "state.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening state db: %w", err)
	}
	db.SetMaxOpenConns(1)
	// The app and the CLI can both have it open; wait for the other's write.
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		db.Close()
		return nil, fmt.Errorf("opening state db: %w", err)
	}

	if err := migrateSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrating schema: %w", err)
	}

	p := &DB{db: db, dataDir: dataDir, secrets: secrets}
	return p, nil
}

func migrateSchema(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS canvas_state (
			key         TEXT PRIMARY KEY,
			nodes_json  TEXT NOT NULL,
			updated_at  INTEGER NOT NULL DEFAULT (strftime('%s','now'))
		);

		CREATE TABLE IF NOT EXISTS table_data (
			table_name   TEXT PRIMARY KEY,
			parquet_path TEXT NOT NULL,
			updated_at   INTEGER NOT NULL DEFAULT (strftime('%s','now'))
		);

		CREATE TABLE IF NOT EXISTS saved_connections (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			type        TEXT NOT NULL,
			dsn         TEXT,
			read_only   INTEGER NOT NULL DEFAULT 1,
			created_at  INTEGER NOT NULL DEFAULT (strftime('%s','now'))
		);

		CREATE TABLE IF NOT EXISTS settings (
			key        TEXT PRIMARY KEY,
			value      TEXT NOT NULL,
			updated_at INTEGER NOT NULL DEFAULT (strftime('%s','now'))
		);
	`)
	if err != nil {
		return err
	}
	// Freed pages are zeroed, so removed connection strings don't linger in the file.
	if _, err := db.Exec(`PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "saved_connections", "dsn_in_keyring", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := addColumnIfMissing(db, "saved_connections", "ssh_host", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	return migrateEnvironments(db)
}

// ── App settings ──────────────────────────────────────────────────────────────

func (p *DB) SetSetting(key, value string) error {
	_, err := p.db.Exec(
		`INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES (?, ?, strftime('%s','now'))`,
		key, value,
	)
	return err
}

func (p *DB) Setting(key string) (string, error) {
	var value string
	err := p.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (p *DB) Close() {
	if p.db != nil {
		p.db.Close()
	}
}

// ── Canvas state ──────────────────────────────────────────────────────────────

func (p *DB) SaveCanvasState(nodesJSON string) error {
	_, err := p.db.Exec(
		`INSERT OR REPLACE INTO canvas_state (key, nodes_json, updated_at)
		 VALUES ('v1', ?, strftime('%s','now'))`,
		nodesJSON,
	)
	return err
}

// loadCanvasState returns the saved JSON, or "" if nothing has been saved yet.
func (p *DB) LoadCanvasState() (string, error) {
	var js string
	err := p.db.QueryRow(`SELECT nodes_json FROM canvas_state WHERE key = 'v1'`).Scan(&js)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return js, err
}

// ── Table data (parquet files) ────────────────────────────────────────────────

// parquetPath returns the canonical on-disk path for a table's snapshot.
func (p *DB) ParquetPath(tableName string) string {
	// Replace path-separator characters so the name is safe to use as a filename.
	safe := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, tableName)
	return filepath.Join(p.dataDir, safe+".parquet")
}

func (p *DB) RecordTableData(tableName, path string) error {
	_, err := p.db.Exec(
		`INSERT OR REPLACE INTO table_data (table_name, parquet_path, updated_at)
		 VALUES (?, ?, strftime('%s','now'))`,
		tableName, path,
	)
	return err
}

// Table is one row of table_data.
type Table struct {
	Name string
	Path string
}

// listTableData returns every table with a parquet snapshot, oldest first.
func (p *DB) ListTableData() ([]Table, error) {
	rows, err := p.db.Query(`SELECT table_name, parquet_path FROM table_data ORDER BY updated_at, table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Table
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Name, &t.Path); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// getTableDataPath returns the parquet path for a table, or "" if not recorded.
func (p *DB) TableDataPath(tableName string) (string, error) {
	var path string
	err := p.db.QueryRow(`SELECT parquet_path FROM table_data WHERE table_name = ?`, tableName).Scan(&path)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return path, err
}

// ── Saved connections ─────────────────────────────────────────────────────────

// Connection is persisted to SQLite and exposed to the frontend.
type Connection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"` // "postgres" | "sqlite" | "duckdb" | "mysql"
	DSN       string `json:"dsn"`
	ReadOnly  bool   `json:"readOnly"`
	CreatedAt int64  `json:"createdAt"` // Unix seconds
	SSHHost   string `json:"sshHost"`   // reach a Postgres server through this SSH host
}

func (p *DB) SaveConnection(conn Connection) (Connection, error) {
	if conn.ID == "" {
		conn.ID = fmt.Sprintf("conn_%d", time.Now().UnixNano())
	}
	if conn.CreatedAt == 0 {
		conn.CreatedAt = time.Now().Unix()
	}
	if conn.SSHHost != "" {
		if !strings.EqualFold(conn.Type, "postgres") {
			return conn, fmt.Errorf("only Postgres connections can use an SSH tunnel")
		}
		if err := tunnel.CheckHost(conn.SSHHost); err != nil {
			return conn, err
		}
	}
	dsnColumn, inKeyring := p.storeDSN(conn.ID, conn.DSN)
	if conn.DSN == "" && p.DSNUnreadable(conn.ID) {
		// Empty because it couldn't be read, not because it was cleared.
		inKeyring = 1
	} else if inKeyring == 0 && p.secrets != nil {
		// Empty DSN, or the store failed: make sure no stale secret is left behind.
		_ = p.secrets.Delete(KeyringAccount(conn.ID))
	}
	_, err := p.db.Exec(
		`INSERT OR REPLACE INTO saved_connections (id, name, type, dsn, dsn_in_keyring, read_only, created_at, ssh_host)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		conn.ID, conn.Name, conn.Type, dsnColumn, inKeyring, boolToInt(conn.ReadOnly), conn.CreatedAt, conn.SSHHost,
	)
	return conn, err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (p *DB) ListConnections() ([]Connection, error) {
	rows, err := p.db.Query(
		`SELECT id, name, type, COALESCE(dsn, ''), dsn_in_keyring, read_only, created_at, ssh_host
		 FROM saved_connections ORDER BY created_at`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conns []Connection
	for rows.Next() {
		var c Connection
		var readOnly, inKeyring int
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.DSN, &inKeyring, &readOnly, &c.CreatedAt, &c.SSHHost); err != nil {
			return nil, err
		}
		c.ReadOnly = readOnly != 0
		c.DSN = p.loadDSN(c.ID, c.DSN, inKeyring)
		conns = append(conns, c)
	}
	return conns, rows.Err()
}

func (p *DB) GetConnection(id string) (Connection, error) {
	var c Connection
	var readOnly, inKeyring int
	err := p.db.QueryRow(
		`SELECT id, name, type, COALESCE(dsn, ''), dsn_in_keyring, read_only, created_at, ssh_host
		 FROM saved_connections WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.Type, &c.DSN, &inKeyring, &readOnly, &c.CreatedAt, &c.SSHHost)
	if err == sql.ErrNoRows {
		return Connection{}, fmt.Errorf("connection %q not found", id)
	}
	if err != nil {
		return Connection{}, err
	}
	c.ReadOnly = readOnly != 0
	c.DSN = p.loadDSN(c.ID, c.DSN, inKeyring)
	return c, nil
}

func (p *DB) DeleteConnection(id string) error {
	if _, err := p.db.Exec(`DELETE FROM saved_connections WHERE id = ?`, id); err != nil {
		return err
	}
	if p.secrets != nil {
		if err := p.secrets.Delete(KeyringAccount(id)); err != nil {
			log.Printf("sql.garden: connection %s: removing its connection string from the credential store: %v", id, err)
		}
	}
	return nil
}

// removeTableData deletes the SQLite record and returns the parquet path so the
// caller can remove the file.
func (p *DB) RemoveTableData(tableName string) (string, error) {
	var path string
	err := p.db.QueryRow(`SELECT parquet_path FROM table_data WHERE table_name = ?`, tableName).Scan(&path)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, err = p.db.Exec(`DELETE FROM table_data WHERE table_name = ?`, tableName)
	return path, err
}
