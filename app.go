package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sql.garden/internal/tunnel"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/marcboeker/go-duckdb"
	"github.com/wailsapp/wails/v3/pkg/application"

	"sql.garden/internal/appstate"
	"sql.garden/internal/release"
	"sql.garden/internal/workspace"
)

// mcpNodeEntry is a lightweight record of a node added via MCP/AI this session,
// kept in memory so list_canvas_nodes doesn't depend on the frontend auto-save.
type mcpNodeEntry struct {
	ID         string
	Name       string
	Kind       string                // "query" | "chart" | "markdown" | "table" | "data"
	CanvasID   string                // canvas the node belongs to ("" = active canvas at creation time)
	Connection *workspace.Connection // nil: local tables
}

// App holds all application state. Every exported method becomes a callable
// binding in the frontend via the Wails runtime.
type App struct {
	ctx             context.Context
	deepLinkMu      sync.Mutex
	pendingDeepLink string   // pack URL awaiting pickup by the frontend
	sessions        sessions // workspaces open in this app; see session.go
	persist         *appstate.DB
	bounds          boundsState // window size and position per workspace (windowbounds.go)
	mcpMu           sync.Mutex
	mcpClosed       bool
	mcpSrv          *mcpServer
	mcpNodeRegistry sync.Map // id → mcpNodeEntry
	mcpCanvases     sync.Map // id → name (canvases created via MCP this session)
	savedConns      connCache

	// Reopening windows at launch; see reopen.go.
	firstWindow    *application.WebviewWindow // created in main before startup
	pendingWindows []store                    // workspaces to reopen once started
	quitting       atomic.Bool
	windowsMu      sync.Mutex
	closeTimer     *time.Timer
	savedWindows   string // the open-windows setting as last saved

	// Folders handed over by the OS (osopen.go).
	launchMu   sync.Mutex
	started    bool
	launchOpen []string // arrived before the app started

	// Workspace folders waiting for review (trust_app.go).
	reviewMu  sync.Mutex
	reviews   []*workspaceReview
	reviewSeq int
	trusted   map[string]bool

	// Community template catalog and cache (community_app.go).
	community communityConfig
}

func NewApp() *App {
	return &App{}
}

// ServiceStartup runs before the window loads. ctx is cancelled at shutdown.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx
	go cleanUpOldUpdates()

	pdb, err := appstate.OpenDefault()
	if err != nil {
		// Non-fatal: app runs fine without persistence (data won't survive restart).
		fmt.Printf("sql.garden: persistence unavailable: %v\n", err)
	} else {
		a.persist = pdb
		if err := pdb.MigrateSecrets(); err != nil {
			log.Printf("sql.garden: moving secrets to the credential store: %v", err)
		}
	}

	stores := a.startupStores()
	s, err := newSession(stores[len(stores)-1]) // the window that was in front
	if err != nil {
		panic(fmt.Sprintf("failed to open DuckDB: %v", err))
	}
	a.pendingWindows = stores[:len(stores)-1]
	a.setActive(s)
	if a.firstWindow != nil {
		a.bindWindow(a.firstWindow.ID(), a.firstWindow.Name(), s)
	}
	a.watchSession(s)

	// Seed AWS env vars from stored credentials so DuckDB's httpfs extension
	// finds the correct region when the app is launched from Finder/Dock (no
	// shell profile runs in that case, so env vars from ~/.zshrc are absent).
	if creds, err := a.GetS3Credentials(); err == nil && creds.Region != "" {
		os.Setenv("AWS_DEFAULT_REGION", creds.Region) //nolint:errcheck
	}

	go a.startMCPServer()
	return nil
}

// handleDeepLink receives sqlgarden://import?pack=<url> links (Wails'
// ApplicationLaunchedWithUrl event, on both macOS and Windows). The pack URL is
// buffered and a "deep-link:import" event is emitted as a signal; the frontend
// collects it with TakePendingDeepLink. Buffering matters on cold launch, when
// the link can arrive before the page has subscribed to events.
func (a *App) handleDeepLink(rawURL string) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "sqlgarden" || u.Host != "import" {
		return
	}
	packURL := u.Query().Get("pack")
	if packURL == "" {
		return
	}
	a.deepLinkMu.Lock()
	a.pendingDeepLink = packURL
	a.deepLinkMu.Unlock()
	emitToCurrent("deep-link:import")
}

// TakePendingDeepLink returns the most recent deep-linked pack URL and clears
// it, or "" when there is none.
func (a *App) TakePendingDeepLink() string {
	a.deepLinkMu.Lock()
	defer a.deepLinkMu.Unlock()
	link := a.pendingDeepLink
	a.pendingDeepLink = ""
	return link
}

// FetchPackJSON downloads a .sql.garden.json pack from the given URL server-side
// (bypassing any CORS restrictions in the webview) and returns the raw JSON string.
func (a *App) FetchPackJSON(packURL string) (string, error) {
	req, err := http.NewRequestWithContext(a.ctx, http.MethodGet, packURL, nil)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	req.Header.Set("User-Agent", "sql.garden/1.0")
	req.Header.Set("Accept", "application/json, */*")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20)) // 50 MB cap
	if err != nil {
		return "", fmt.Errorf("read failed: %w", err)
	}
	return string(body), nil
}

// emit returns a menu click handler that forwards a named event to the frontend.
func emit(event string) func(*application.Context) {
	return func(*application.Context) { emitToCurrent(event) }
}

// tildePath shortens a path under the home folder to ~/….
func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + p[len(home):]
	}
	return p
}

// activeFolder is the active session's workspace folder, or "".
func (a *App) activeFolder() string {
	a.sessions.mu.Lock()
	defer a.sessions.mu.Unlock()
	if a.sessions.active == nil || a.sessions.active.store == nil {
		return ""
	}
	return a.sessions.active.store.Folder()
}

// ServiceShutdown runs when the application quits.
func (a *App) ServiceShutdown() error {
	a.beginQuit()
	a.stopPersistTimers()
	a.mcpMu.Lock()
	a.mcpClosed = true
	var srv *http.Server
	if a.mcpSrv != nil {
		srv = a.mcpSrv.srv
	}
	a.mcpMu.Unlock()
	if srv != nil {
		srv.Close()
	}
	if a.persist != nil {
		a.persist.Close()
	}
	for _, s := range a.allSessions() {
		s.close()
	}
	return nil
}

func (a *App) GetMCPPort() int { return MCPPort }

// ── Persistence ───────────────────────────────────────────────────────────────

// SaveCanvasState replaces the saved canvas node list with the given JSON blob.
func (a *App) SaveCanvasState(ctx context.Context, nodesJSON string) error {
	s := a.sess(ctx)
	err := s.store.SaveCanvasState(nodesJSON)
	if err == nil {
		a.syncConnections(s, nodesJSON)
		// What the user saves from the app, they've seen.
		if fs, ok := s.store.(*folderStore); ok {
			a.approveSQL(fs.dir, nodesJSON, false)
		}
	}
	if errors.Is(err, ErrChangedOnDisk) {
		// Tell the window, so it can offer to reload.
		if w := windowOf(ctx); w != nil {
			w.EmitEvent("workspace:changed-on-disk", err.Error())
		}
	}
	return err
}

// LoadCanvasState returns the previously saved canvas JSON, or "" on first run.
func (a *App) LoadCanvasState(ctx context.Context) (string, error) {
	return a.sess(ctx).store.LoadCanvasState()
}

// ReadTextFile reads a local file and returns its contents as a UTF-8 string.
// Used by the frontend to read dropped .sql.garden.json node bundles.
func (a *App) ReadTextFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading file: %w", err)
	}
	return string(b), nil
}

// ImportTableFromJSON creates a DuckDB table from a JSON array of row objects and
// persists it as parquet. Used when restoring exported node bundles that embed data.
func (a *App) ImportTableFromJSON(ctx context.Context, tableName, jsonRows string) error {
	tmp, err := os.CreateTemp("", "sqg_import_*.json")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(jsonRows); err != nil {
		tmp.Close()
		return fmt.Errorf("writing import data: %w", err)
	}
	tmp.Close()
	safeTable := escapeDoubleQuote(tableName)
	safePath := escapeSingleQuote(tmp.Name())
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf(`CREATE OR REPLACE TABLE "%s" AS FROM read_json_auto('%s')`, safeTable, safePath),
	); err != nil {
		return fmt.Errorf("loading table from JSON: %w", err)
	}
	return a.SaveTableData(ctx, tableName)
}

// SaveTableData copies a DuckDB table to a parquet file and records its path.
func (a *App) SaveTableData(ctx context.Context, tableName string) error {
	st := a.sess(ctx).store
	path := st.ParquetPath(tableName)
	if path == "" {
		return nil // no storage (persistence unavailable)
	}
	if dw, ok := st.(dataWriter); ok {
		dw.beginDataWrite()
		defer dw.endDataWrite()
	}
	safeTable := escapeDoubleQuote(tableName)
	safePath := escapeSingleQuote(path)
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf(`COPY "%s" TO '%s' (FORMAT PARQUET)`, safeTable, safePath),
	); err != nil {
		return err
	}
	return st.RecordTableData(tableName, path)
}

// GetTableDataPath returns the parquet file path for a table, or "" if unknown.
func (a *App) GetTableDataPath(ctx context.Context, tableName string) (string, error) {
	return a.sess(ctx).store.TableDataPath(tableName)
}

// ── Connection profiles ───────────────────────────────────────────────────────

// ConnectionRecord is a saved connection as the frontend sees it. It has the
// same fields as appstate.Connection (state.db), so the two convert directly.
type ConnectionRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"` // "postgres" | "sqlite" | "duckdb" | "mysql" | "s3"
	DSN       string `json:"dsn"`
	ReadOnly  bool   `json:"readOnly"`
	CreatedAt int64  `json:"createdAt"` // Unix seconds
	SSHHost   string `json:"sshHost"`
}

// SaveConnection creates or updates a saved connection profile.
func (a *App) SaveConnection(conn ConnectionRecord) (ConnectionRecord, error) {
	if a.persist == nil {
		return conn, nil
	}
	defer a.savedConns.reset()
	c, err := a.persist.SaveConnection(appstate.Connection(conn))
	return ConnectionRecord(c), err
}

// ListConnections returns all saved connection profiles ordered by creation time.
func (a *App) ListConnections() ([]ConnectionRecord, error) {
	if a.persist == nil {
		return nil, nil
	}
	conns, err := a.persist.ListConnections()
	out := make([]ConnectionRecord, len(conns))
	for i, c := range conns {
		out[i] = ConnectionRecord(c)
	}
	return out, err
}

// DeleteConnection removes a saved connection profile by ID.
func (a *App) DeleteConnection(id string) error {
	if a.persist == nil {
		return nil
	}
	defer a.savedConns.reset()
	return a.persist.DeleteConnection(id)
}

// AutoConnectResult is returned per-connection by AutoConnectAll.
type AutoConnectResult struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
	Error string `json:"error,omitempty"`
}

// AutoConnectAll tries to connect every saved connection on startup.
// Failures are reported per-entry rather than aborting the whole list.
func (a *App) AutoConnectAll(ctx context.Context) []AutoConnectResult {
	if a.persist == nil || a.locked(ctx) {
		return nil
	}
	conns, err := a.persist.ListConnections()
	if err != nil || len(conns) == 0 {
		return nil
	}
	results := make([]AutoConnectResult, 0, len(conns))
	for _, conn := range conns {
		alias, err := a.ConnectSaved(ctx, conn.ID)
		r := AutoConnectResult{ID: conn.ID, Name: conn.Name, Alias: alias}
		if err != nil {
			r.Error = err.Error()
		}
		results = append(results, r)
	}
	return results
}

// ── SQL Views ─────────────────────────────────────────────────────────────────

// CreateView creates or replaces a named DuckDB VIEW over the given SQL.
func (a *App) CreateView(ctx context.Context, name, sql string) error {
	_, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf(`CREATE OR REPLACE VIEW "%s" AS %s`, escapeDoubleQuote(name), sql))
	return err
}

// DropView removes a named VIEW if it exists.
func (a *App) DropView(ctx context.Context, name string) error {
	_, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf(`DROP VIEW IF EXISTS "%s"`, escapeDoubleQuote(name)))
	return err
}

// ConnectSaved loads any required extension and ATTACHes the saved connection.
// Returns the alias used so the frontend can reference it in SQL.
func (a *App) ConnectSaved(ctx context.Context, id string) (string, error) {
	if a.locked(ctx) {
		return "", errTemplateLocked
	}
	if a.persist == nil {
		return "", fmt.Errorf("persistence not available")
	}
	conn, err := a.persist.GetConnection(id)
	if err != nil {
		return "", err
	}
	return a.connect(ctx, conn)
}

// connect loads any extension the connection needs and attaches it (for S3,
// creates its httpfs secret) under the alias of its name.
func (a *App) connect(ctx context.Context, conn appstate.Connection) (string, error) {
	// S3 connections use httpfs secrets instead of DuckDB ATTACH.
	if strings.EqualFold(conn.Type, "s3") {
		var cfg S3ConnConfig
		if err := json.Unmarshal([]byte(conn.DSN), &cfg); err != nil {
			return "", fmt.Errorf("invalid S3 connection config: %w", err)
		}
		secretName := "sqg_s3_" + sanitizeAlias(conn.Name)
		if err := a.createS3Secret(ctx, secretName, cfg); err != nil {
			return "", fmt.Errorf("setting up S3 connection: %w", err)
		}
		return sanitizeAlias(conn.Name), nil
	}

	switch strings.ToLower(conn.Type) {
	case "postgres":
		if err := a.LoadExtension(ctx, "postgres"); err != nil {
			return "", fmt.Errorf("loading postgres extension: %w", err)
		}
	case "mysql":
		if err := a.LoadExtension(ctx, "mysql"); err != nil {
			return "", fmt.Errorf("loading mysql extension: %w", err)
		}
	}

	alias := sanitizeAlias(conn.Name)
	dbType := strings.ToUpper(conn.Type)
	if dbType == "DUCKDB" {
		dbType = "" // native attach, no TYPE clause
	}

	dsn := conn.DSN
	if strings.EqualFold(conn.Type, "postgres") {
		dsn = postgresURLToKV(dsn)
	}

	// Best-effort detach before re-attaching. Ignore "not found" and "already
	// exists" — AttachDatabase handles the latter if DETACH couldn't run.
	_, _ = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`DETACH "%s"`, escapeDoubleQuote(alias)))
	a.sess(ctx).pg.remove(alias)

	// Through SSH, both DuckDB and server queries use a local port.
	var via *tunnel.Tunnel
	if conn.SSHHost != "" {
		if !strings.EqualFold(conn.Type, "postgres") {
			return "", fmt.Errorf("only Postgres connections can use an SSH tunnel")
		}
		host, port, err := tunnel.Target(conn.DSN)
		if err != nil {
			return "", err
		}
		if via, err = tunnel.Open(conn.SSHHost, host, port); err != nil {
			return "", err
		}
		keywords, err := via.Keywords(conn.DSN)
		if err != nil {
			via.Close()
			return "", err
		}
		dsn += keywords // later keywords win
	}

	if err := a.AttachDatabase(ctx, AttachOptions{
		Alias:    alias,
		DSN:      dsn,
		Type:     dbType,
		ReadOnly: conn.ReadOnly,
	}); err != nil {
		via.Close()
		return "", err
	}
	if strings.EqualFold(conn.Type, "postgres") {
		a.sess(ctx).pg.set(alias, conn.DSN, conn.ReadOnly, via)
	}
	return alias, nil
}

// DisconnectSaved DETACHes a previously connected saved connection.
// For S3 connections it drops the associated httpfs secret instead.
func (a *App) DisconnectSaved(ctx context.Context, id string) error {
	if a.persist == nil {
		return nil
	}
	conn, err := a.persist.GetConnection(id)
	if err != nil {
		return err
	}
	return a.DisconnectNamed(ctx, conn.Name, conn.Type)
}

// DisconnectNamed detaches a connection by the name and type it was
// connected with. The frontend uses it when the saved record is already gone
// or renamed (changed from the sqlgarden CLI).
func (a *App) DisconnectNamed(ctx context.Context, name, typ string) error {
	if strings.EqualFold(typ, "s3") {
		secretName := "sqg_s3_" + sanitizeAlias(name)
		_, _ = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf("DROP SECRET IF EXISTS %s", sanitizeAlias(secretName)))
		return nil
	}
	err := a.DetachDatabase(ctx, sanitizeAlias(name))
	a.sess(ctx).pg.remove(sanitizeAlias(name)) // after: detaching may use the tunnel
	return err
}

// ── Schema explorer ───────────────────────────────────────────────────────────

type SchemaInfo struct {
	Name string `json:"name"`
}

type TableInfo struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // "table" or "view"
}

type ColumnMeta struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

// GetDatabaseSchemas lists an attached database's schemas. DuckDB marks the
// main schema of attached DuckDB and SQLite files internal, so it's let through.
func (a *App) GetDatabaseSchemas(ctx context.Context, alias string) ([]SchemaInfo, error) {
	rows, err := a.sess(ctx).duck.QueryContext(a.ctx,
		`SELECT schema_name FROM duckdb_schemas()
		 WHERE database_name = ? AND (internal = false OR schema_name = 'main')
		 ORDER BY schema_name`,
		alias,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SchemaInfo
	for rows.Next() {
		var s SchemaInfo
		if err := rows.Scan(&s.Name); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (a *App) GetSchemaTables(ctx context.Context, alias, schema string) ([]TableInfo, error) {
	q := fmt.Sprintf(
		`SELECT table_name AS name,
		        CASE table_type WHEN 'VIEW' THEN 'view' ELSE 'table' END AS kind
		 FROM "%s".information_schema.tables
		 WHERE table_schema = ?
		 ORDER BY kind, name`,
		escapeDoubleQuote(alias),
	)
	rows, err := a.sess(ctx).duck.QueryContext(a.ctx, q, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableInfo
	for rows.Next() {
		var t TableInfo
		if err := rows.Scan(&t.Name, &t.Kind); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (a *App) GetTableColumns(ctx context.Context, alias, schema, table string) ([]ColumnMeta, error) {
	rows, err := a.sess(ctx).duck.QueryContext(a.ctx,
		`SELECT column_name, data_type, is_nullable::BOOLEAN
		 FROM duckdb_columns()
		 WHERE database_name = ? AND schema_name = ? AND table_name = ?
		 ORDER BY column_index`,
		alias, schema, table,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ColumnMeta
	for rows.Next() {
		var c ColumnMeta
		if err := rows.Scan(&c.Name, &c.Type, &c.Nullable); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// sanitizeAlias converts a connection name to a valid DuckDB identifier.
func sanitizeAlias(name string) string { return workspace.Alias(name) }

// ── App settings ─────────────────────────────────────────────────────────────

type AppSettings struct {
	Theme string `json:"theme"` // "dark" | "light" | "system"
}

func (a *App) GetAppSettings() (AppSettings, error) {
	if a.persist == nil {
		return AppSettings{Theme: "system"}, nil
	}
	raw, err := a.persist.Setting(appstate.AppSettingsKey)
	if err != nil || raw == "" {
		return AppSettings{Theme: "system"}, nil
	}
	var s AppSettings
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return AppSettings{Theme: "system"}, nil
	}
	return s, nil
}

func (a *App) SaveAppSettings(s AppSettings) error {
	if a.persist == nil {
		return nil
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return a.persist.SetSetting(appstate.AppSettingsKey, string(raw))
}

// ── S3 credentials ────────────────────────────────────────────────────────────

type S3Credentials struct {
	Key      string `json:"key"`
	Secret   string `json:"secret"`
	Region   string `json:"region"`
	Endpoint string `json:"endpoint"` // optional; leave blank for AWS
}

// S3ConnConfig is stored as JSON in the DSN field of an S3 connection record.
type S3ConnConfig struct {
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix"`
	Key      string `json:"key"`
	Secret   string `json:"secret"`
	Region   string `json:"region"`
	Endpoint string `json:"endpoint"`
}

// S3Object represents a single importable file in an S3 bucket.
type S3Object struct {
	Key          string `json:"key"`          // full path within bucket (e.g. "data/sales.csv")
	Name         string `json:"name"`         // basename (e.g. "sales.csv")
	Ext          string `json:"ext"`          // lowercase extension (e.g. ".csv")
	LastModified int64  `json:"lastModified"` // Unix seconds
	Size         int64  `json:"size"`         // bytes
}

var s3ImportableExts = map[string]bool{
	".parquet": true, ".csv": true,
	".json": true, ".jsonl": true, ".ndjson": true,
}

// createS3Secret installs httpfs and creates a scoped DuckDB secret for one S3 connection.
func (a *App) createS3Secret(ctx context.Context, secretName string, cfg S3ConnConfig) error {
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, `INSTALL httpfs; LOAD httpfs`); err != nil {
		return fmt.Errorf("loading httpfs: %w", err)
	}
	var parts []string
	parts = append(parts, "TYPE S3")
	if cfg.Key != "" {
		parts = append(parts,
			fmt.Sprintf("KEY_ID '%s'", escapeSingleQuote(cfg.Key)),
			fmt.Sprintf("SECRET '%s'", escapeSingleQuote(cfg.Secret)),
		)
	} else {
		// No explicit credentials — fall back to the AWS credential chain
		// (~/.aws/credentials, env vars, instance metadata, etc.)
		parts = append(parts, "PROVIDER credential_chain")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	parts = append(parts, fmt.Sprintf("REGION '%s'", escapeSingleQuote(region)))
	if cfg.Endpoint != "" {
		parts = append(parts,
			fmt.Sprintf("ENDPOINT '%s'", escapeSingleQuote(cfg.Endpoint)),
			"URL_STYLE 'path'",
		)
	}
	if cfg.Bucket != "" {
		parts = append(parts, fmt.Sprintf("SCOPE 's3://%s'", escapeSingleQuote(cfg.Bucket)))
	}
	_, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf("CREATE OR REPLACE SECRET %s (%s)", sanitizeAlias(secretName), strings.Join(parts, ", ")))
	return err
}

// ListS3Objects lists importable files in an S3 connection's bucket using the
// native AWS SDK. Listing is independent of DuckDB — pagination, credential
// chain, and S3-compatible endpoints all work correctly.
func (a *App) ListS3Objects(id string) ([]S3Object, error) {
	if a.persist == nil {
		return nil, fmt.Errorf("persistence not available")
	}
	conn, err := a.persist.GetConnection(id)
	if err != nil {
		return nil, err
	}
	var cfg S3ConnConfig
	if err := json.Unmarshal([]byte(conn.DSN), &cfg); err != nil {
		return nil, fmt.Errorf("invalid S3 config: %w", err)
	}

	// Build AWS config — explicit credentials take priority; otherwise fall
	// back to the full credential chain (env vars, ~/.aws/credentials, etc.).
	var awsCfg aws.Config
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	if cfg.Key != "" {
		awsCfg, err = config.LoadDefaultConfig(a.ctx,
			config.WithRegion(region),
			config.WithCredentialsProvider(
				credentials.NewStaticCredentialsProvider(cfg.Key, cfg.Secret, ""),
			),
		)
	} else {
		awsCfg, err = config.LoadDefaultConfig(a.ctx, config.WithRegion(region))
	}
	if err != nil {
		return nil, fmt.Errorf("building AWS config: %w", err)
	}

	s3Opts := []func(*s3.Options){}
	if cfg.Endpoint != "" {
		endpoint := cfg.Endpoint
		s3Opts = append(s3Opts, func(o *s3.Options) {
			o.BaseEndpoint = &endpoint
			o.UsePathStyle = true // required for MinIO / R2
		})
	}

	client := s3.NewFromConfig(awsCfg, s3Opts...)
	paginator := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: &cfg.Bucket,
		Prefix: &cfg.Prefix,
	})

	var objects []S3Object
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(a.ctx)
		if err != nil {
			return nil, fmt.Errorf("listing S3 objects: %w", err)
		}
		for _, obj := range page.Contents {
			key := aws.ToString(obj.Key)
			ext := strings.ToLower(filepath.Ext(key))
			if !s3ImportableExts[ext] {
				continue
			}
			var lm int64
			if obj.LastModified != nil {
				lm = obj.LastModified.Unix()
			}
			var sz int64
			if obj.Size != nil {
				sz = *obj.Size
			}
			objects = append(objects, S3Object{Key: key, Name: filepath.Base(key), Ext: ext, LastModified: lm, Size: sz})
		}
	}
	return objects, nil
}

func (a *App) GetS3Credentials() (S3Credentials, error) {
	if a.persist == nil {
		return S3Credentials{Region: "us-east-1"}, nil
	}
	raw, err := a.persist.SecretSetting(appstate.S3CredentialsKey)
	if err != nil || raw == "" {
		return S3Credentials{Region: "us-east-1"}, nil
	}
	var c S3Credentials
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return S3Credentials{Region: "us-east-1"}, nil
	}
	return c, nil
}

func (a *App) SaveS3Credentials(creds S3Credentials) error {
	if a.persist == nil {
		return nil
	}
	raw, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	return a.persist.SetSecretSetting(appstate.S3CredentialsKey, string(raw))
}

const appVersion = "v0.10.2"

// GetAppVersion returns the current application version string.
func (a *App) GetAppVersion() string { return appVersion }

// GetDuckDBVersion returns the DuckDB version string (e.g. "v1.1.3") by
// querying the runtime, so it always matches the bundled go-duckdb build.
func (a *App) GetDuckDBVersion(ctx context.Context) (string, error) {
	var v string
	if err := a.sess(ctx).duck.QueryRow("SELECT version()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// UpdateInfo is the result of CheckForUpdate.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseURL"`
	// CanInstall: InstallUpdate can update this copy in place. When it can't,
	// InstallNote says why (the release page is the way to update then).
	CanInstall  bool   `json:"canInstall"`
	InstallNote string `json:"installNote"`
}

// CheckForUpdate looks up the latest release and whether this copy of the
// app can install it itself.
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	info := UpdateInfo{
		CurrentVersion: appVersion,
		ReleaseURL:     "https://github.com/" + release.Repo + "/releases",
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	c := updateClient
	c.HTTP = &http.Client{Timeout: 8 * time.Second}
	rel, err := c.Fetch(ctx, "")
	if err != nil {
		return info, err
	}
	info.LatestVersion = strings.TrimPrefix(rel.TagName, "v")
	if rel.HTMLURL != "" {
		info.ReleaseURL = rel.HTMLURL
	}
	info.HasUpdate = release.Compare(rel.TagName, appVersion) > 0
	if info.HasUpdate {
		info.CanInstall, info.InstallNote = canInstall(rel)
	}
	return info, nil
}

// canInstall reports whether InstallUpdate can install rel here, and why not.
func canInstall(rel release.Release) (bool, string) {
	exe, err := appExecutable()
	if err != nil {
		return false, err.Error()
	}
	if _, err := installTarget(runtime.GOOS, exe); err != nil {
		return false, err.Error()
	}
	if !rel.Has(appAsset(runtime.GOOS)) || !rel.Has("SHA256SUMS") {
		return false, "this release has no app download to install"
	}
	return true, ""
}

// MCPConfigStatus describes whether the Claude Desktop MCP config already
// contains the sql-garden entry, and where the config file lives.
type MCPConfigStatus struct {
	Found      bool   `json:"found"`
	Path       string `json:"path"`
	Configured bool   `json:"configured"`
}

// GetMCPConfigStatus detects the Claude Desktop config file and reports
// whether sql-garden is already registered in it.
func (a *App) GetMCPConfigStatus() MCPConfigStatus {
	path, err := claudeDesktopConfigPath()
	if err != nil {
		return MCPConfigStatus{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return MCPConfigStatus{Found: true, Path: path}
	}
	return MCPConfigStatus{
		Found:      true,
		Path:       path,
		Configured: strings.Contains(string(data), "sql-garden"),
	}
}

// WriteMCPToClaudeDesktop merges the sql-garden MCP entry into the Claude
// Desktop config file, creating it if it does not yet exist.
func (a *App) WriteMCPToClaudeDesktop() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	path, pathErr := claudeDesktopConfigPath()
	if pathErr != nil {
		// File doesn't exist yet — create at the platform's standard location.
		path = defaultClaudeDesktopConfigPath(runtime.GOOS, home, os.Getenv("APPDATA"))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var cfg map[string]interface{}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A config we can't read holds the user's other servers: leave it alone.
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return fmt.Errorf("%s isn't valid JSON, so it was left as it is: %w", path, err)
		}
	}
	if cfg == nil {
		cfg = make(map[string]interface{})
	}

	servers, _ := cfg["mcpServers"].(map[string]interface{})
	if servers == nil {
		servers = make(map[string]interface{})
	}
	servers["sql-garden"] = map[string]interface{}{
		"url": fmt.Sprintf("http://127.0.0.1:%d/mcp", MCPPort),
	}
	cfg["mcpServers"] = servers

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

func defaultClaudeDesktopConfigPath(goos, home, appData string) string {
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	case "windows":
		if appData != "" {
			return filepath.Join(appData, "Claude", "claude_desktop_config.json")
		}
		return filepath.Join(home, "AppData", "Roaming", "Claude", "claude_desktop_config.json")
	default:
		return filepath.Join(home, ".config", "Claude", "claude_desktop_config.json")
	}
}

func claudeDesktopConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	candidates := []string{
		filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json"),
		filepath.Join(os.Getenv("APPDATA"), "Claude", "claude_desktop_config.json"),
		filepath.Join(home, ".config", "Claude", "claude_desktop_config.json"),
	}
	for _, p := range candidates {
		if p == filepath.Join("", "Claude", "claude_desktop_config.json") {
			continue // skip empty APPDATA
		}
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("claude_desktop_config.json not found")
}

// RestoreSavedTables loads every table that has a parquet snapshot back into
// DuckDB (which is in-memory, so tables don't survive a restart) and returns
// the names it loaded. It runs before canvas nodes are restored: samples and
// MCP's materialize tools save tables that no table/data node refers to, and
// queries on the canvas still read them. A snapshot that is missing or fails
// to load is skipped so one bad file doesn't block the rest.
func (a *App) RestoreSavedTables(ctx context.Context) ([]string, error) {
	st := a.sess(ctx).store
	if ts, ok := st.(*templateStore); ok {
		return ts.tableNames(), nil // loaded when the template opened
	}
	saved, err := st.ListTableData()
	if err != nil {
		return nil, err
	}
	restored := make([]string, 0, len(saved))
	for _, t := range saved {
		if _, err := os.Stat(t.Path); err != nil {
			fmt.Printf("sql.garden: skipping saved table %q: %v\n", t.Name, err)
			continue
		}
		if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE OR REPLACE TABLE "%s" AS SELECT * FROM read_parquet('%s')`,
			escapeDoubleQuote(t.Name), escapeSingleQuote(t.Path),
		)); err != nil {
			fmt.Printf("sql.garden: restoring saved table %q: %v\n", t.Name, err)
			continue
		}
		restored = append(restored, t.Name)
	}
	// Tables whose file was deleted from the workspace folder go too.
	if g, ok := st.(interface{ GoneTables([]savedTable) []string }); ok {
		for _, name := range g.GoneTables(saved) {
			if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`DROP TABLE IF EXISTS "%s"`, escapeDoubleQuote(name))); err != nil {
				fmt.Printf("sql.garden: dropping table %q: %v\n", name, err)
			}
		}
	}
	return restored, nil
}

// DeleteTableData removes a table's parquet snapshot and its SQLite record.
func (a *App) DeleteTableData(ctx context.Context, tableName string) error {
	st := a.sess(ctx).store
	if dw, ok := st.(dataWriter); ok {
		dw.beginDataWrite()
		defer dw.endDataWrite()
	}
	path, err := st.RemoveTableData(tableName)
	if err != nil {
		return err
	}
	if path != "" {
		os.Remove(path) //nolint:errcheck
	}
	return nil
}

// ── Types shared with the frontend ───────────────────────────────────────────

type QueryResult struct {
	Columns     []string         `json:"columns"`
	ColumnTypes []string         `json:"columnTypes"`
	Rows        []map[string]any `json:"rows"`
	RowCount    int              `json:"rowCount"` // total rows produced by the query
	DurationMs  float64          `json:"durationMs"`
	// More: there are more rows than RowCount; reading stopped there.
	More bool `json:"more,omitempty"`
	// Truncated is true when Rows holds only the first maxRows of RowCount
	// (QueryPreview). Query never truncates.
	Truncated bool `json:"truncated"`
}

type ColumnInfo struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	PrimaryKey bool   `json:"primaryKey"`
	Nullable   bool   `json:"nullable"`
}

// ── Core query methods ────────────────────────────────────────────────────────

// Query executes a SELECT and returns typed rows.
func (a *App) Query(ctx context.Context, query string) (QueryResult, error) {
	dropping := a.savedTablesDropping(ctx, query)
	r, err := a.runQuery(ctx, query, 0)
	if err == nil {
		a.saveChangedTables(ctx, query)
		a.forgetDroppedTables(ctx, dropping)
	}
	return r, err
}

// QueryPreview executes a SELECT but returns at most maxRows rows, with
// RowCount set to the total and Truncated set when rows were dropped. The
// remaining rows are still counted, but never scanned, normalized or sent to
// the frontend: large results otherwise cross the bridge as one JSON object
// per row and are parsed on the UI thread.
func (a *App) QueryPreview(ctx context.Context, query string, maxRows int) (QueryResult, error) {
	if maxRows <= 0 {
		return QueryResult{}, fmt.Errorf("maxRows must be positive, got %d", maxRows)
	}
	dropping := a.savedTablesDropping(ctx, query)
	r, err := a.runQuery(ctx, query, maxRows)
	if err == nil {
		a.saveChangedTables(ctx, query)
		a.forgetDroppedTables(ctx, dropping)
	}
	return r, err
}

// QueryPreviewIn is QueryPreview run against a connected database: unqualified
// table names resolve in catalog.schema first, then in the local tables. With
// no schema, the SQL is sent to the Postgres server behind catalog as it is.
func (a *App) QueryPreviewIn(ctx context.Context, catalog, schema, query string, maxRows int) (QueryResult, error) {
	if maxRows <= 0 {
		return QueryResult{}, fmt.Errorf("maxRows must be positive, got %d", maxRows)
	}
	if schema == "" {
		return a.queryServer(ctx, catalog, query, maxRows)
	}
	dropping := a.savedTablesDropping(ctx, query)
	r, err := a.runQueryIn(ctx, catalog, schema, query, maxRows)
	if err == nil {
		a.saveChangedTables(ctx, query)
		a.forgetDroppedTables(ctx, dropping)
	}
	return r, err
}

// runQueryIn holds the session's one connection while the search path points
// elsewhere, so no other query runs with it changed, and puts it back after.
func (a *App) runQueryIn(ctx context.Context, catalog, schema, query string, maxRows int) (QueryResult, error) {
	conn, err := a.sess(ctx).duck.Conn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer conn.Close()

	var tables int
	if err := conn.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.schemata WHERE catalog_name = ? AND schema_name = ?`,
		catalog, schema).Scan(&tables); err != nil {
		return QueryResult{}, err
	}
	if tables == 0 {
		return QueryResult{}, fmt.Errorf("%s.%s isn't connected", catalog, schema)
	}

	path := `"` + escapeDoubleQuote(catalog) + `"."` + escapeDoubleQuote(schema) + `",memory.main`
	if _, err := conn.ExecContext(ctx, "SET search_path = '"+escapeSingleQuote(path)+"'"); err != nil {
		return QueryResult{}, err
	}
	// Deferred after conn.Close above, so it runs first, also when the query
	// fails. Always RESET: current_setting can still report a path that was
	// reset earlier, so putting back "what was there" would leave it changed.
	defer func() { _, _ = conn.ExecContext(context.Background(), "RESET search_path") }()
	return scanQuery(ctx, conn, query, maxRows)
}

// runQuery backs Query and QueryPreview. maxRows <= 0 means no limit.
func (a *App) runQuery(ctx context.Context, query string, maxRows int) (QueryResult, error) {
	// The call's context: cancelling the call from the window interrupts DuckDB.
	return scanQuery(ctx, a.sess(ctx).duck, query, maxRows)
}

// querier is a database or one connection to it.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func scanQuery(ctx context.Context, db querier, query string, maxRows int) (QueryResult, error) {
	start := time.Now()
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}
	// Read column types before iterating: once rows.Next() returns false the
	// result set is closed and ColumnTypes() returns nothing (it previously
	// ran after the loop, so desktop results always had empty columnTypes).
	colTypes, _ := rows.ColumnTypes()
	typeNames := make([]string, len(colTypes))
	for i, ct := range colTypes {
		typeNames[i] = ct.DatabaseTypeName()
	}

	result := make([]map[string]any, 0)
	total := 0
	for rows.Next() {
		total++
		if maxRows > 0 && total > maxRows {
			continue // count only
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return QueryResult{}, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			row[col] = normalizeValue(vals[i])
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, err
	}

	return QueryResult{
		Columns:     cols,
		ColumnTypes: typeNames,
		Rows:        result,
		RowCount:    total,
		DurationMs:  float64(time.Since(start).Microseconds()) / 1000,
		Truncated:   len(result) < total,
	}, nil
}

// ClipboardGet returns the current clipboard text content.
func (a *App) ClipboardGet() string {
	text, _ := application.Get().Clipboard.Text()
	return text
}

// ClipboardSet writes text to the system clipboard.
func (a *App) ClipboardSet(text string) {
	application.Get().Clipboard.SetText(text)
}

// Exec runs a statement that returns no rows (CREATE, INSERT, DROP, etc.).
func (a *App) Exec(ctx context.Context, query string) error {
	dropping := a.savedTablesDropping(ctx, query)
	_, err := a.sess(ctx).duck.ExecContext(a.ctx, query)
	if err == nil {
		a.saveChangedTables(ctx, query)
		a.forgetDroppedTables(ctx, dropping)
	}
	return err
}

// GetTableInfo returns column metadata for a table (mirrors PRAGMA table_info).
func (a *App) GetTableInfo(ctx context.Context, tableName string) ([]ColumnInfo, error) {
	rows, err := a.sess(ctx).duck.QueryContext(a.ctx,
		fmt.Sprintf("PRAGMA table_info('%s')", escapeSingleQuote(tableName)),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []ColumnInfo
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull bool
		var dflt any
		var pk bool
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, ColumnInfo{
			Name:       name,
			Type:       typ,
			PrimaryKey: pk,
			Nullable:   !notnull,
		})
	}
	return cols, rows.Err()
}

// LoadExtension installs and loads a DuckDB extension by name.
func (a *App) LoadExtension(ctx context.Context, name string) error {
	safe := escapeSingleQuote(name)
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf("LOAD '%s'", safe)); err != nil {
		if _, err2 := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf("INSTALL '%s'", safe)); err2 != nil {
			return err2
		}
		if _, err2 := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf("LOAD '%s'", safe)); err2 != nil {
			return err2
		}
	}
	return nil
}

// ── External database connections ─────────────────────────────────────────────
// postgresURLToKV converts a postgres:// or postgresql:// URL into libpq key=value
// format, which is what DuckDB's postgres extension reliably accepts.
// DSNs already in key=value format are returned unchanged.
func postgresURLToKV(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "postgres" && scheme != "postgresql" {
		return dsn
	}

	var kv []string
	if h := u.Hostname(); h != "" {
		kv = append(kv, "host="+pgKVVal(h))
	}
	if p := u.Port(); p != "" {
		kv = append(kv, "port="+p)
	}
	if db := strings.TrimPrefix(u.Path, "/"); db != "" {
		kv = append(kv, "dbname="+pgKVVal(db))
	}
	if u.User != nil {
		if user := u.User.Username(); user != "" {
			kv = append(kv, "user="+pgKVVal(user))
		}
		if pass, ok := u.User.Password(); ok {
			kv = append(kv, "password="+pgKVVal(pass))
		}
	}
	for k, vals := range u.Query() {
		if len(vals) > 0 {
			kv = append(kv, k+"="+pgKVVal(vals[0]))
		}
	}
	return strings.Join(kv, " ")
}

// pgKVVal quotes a libpq key=value value if it contains whitespace or quotes.
// Single quotes and backslashes are backslash-escaped per the libpq spec.
func pgKVVal(s string) string {
	if !strings.ContainsAny(s, " \t'\\") {
		return s
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}

// DuckDB can ATTACH external databases — Postgres, MySQL, SQLite — natively.
// The frontend passes a connection string; we attach it under a user-chosen alias.

type AttachOptions struct {
	Alias    string `json:"alias"` // name used in SQL, e.g. "prod"
	DSN      string `json:"dsn"`   // e.g. "dbname=mydb host=localhost"
	Type     string `json:"type"`  // "postgres", "sqlite", "mysql", ""
	ReadOnly bool   `json:"readOnly"`
}

// AttachDatabase ATTACHes an external database into DuckDB so its tables are
// queryable alongside local DuckDB tables.
func (a *App) AttachDatabase(ctx context.Context, opts AttachOptions) error {
	// Build options clause — DuckDB requires all options inside one (…) block.
	var optParts []string
	if opts.Type != "" {
		optParts = append(optParts, "TYPE "+opts.Type)
	}
	if opts.ReadOnly {
		optParts = append(optParts, "READ_ONLY")
	}
	optClause := ""
	if len(optParts) > 0 {
		optClause = " (" + strings.Join(optParts, ", ") + ")"
	}
	stmt := fmt.Sprintf(
		"ATTACH '%s' AS \"%s\"%s",
		escapeSingleQuote(opts.DSN),
		escapeDoubleQuote(opts.Alias),
		optClause,
	)
	_, err := a.sess(ctx).duck.ExecContext(a.ctx, stmt)
	if err != nil && strings.Contains(err.Error(), "already exists") {
		// The alias is already attached (e.g. DETACH couldn't run because of open
		// pool connections, or AutoConnectAll ran twice on hot-reload). The database
		// is accessible, so treat this as success.
		return nil
	}
	return err
}

// DetachDatabase removes an attached database. Returns nil if the alias was
// never attached — DETACH IF EXISTS is not supported in this DuckDB version.
func (a *App) DetachDatabase(ctx context.Context, alias string) error {
	_, err := a.sess(ctx).duck.ExecContext(a.ctx,
		fmt.Sprintf(`DETACH "%s"`, escapeDoubleQuote(alias)),
	)
	if err != nil && (strings.Contains(err.Error(), "not found") ||
		strings.Contains(err.Error(), "does not exist") ||
		strings.Contains(err.Error(), "not open")) {
		return nil
	}
	return err
}

// ListAttachedDatabases returns the databases currently attached to DuckDB.
func (a *App) ListAttachedDatabases(ctx context.Context) (QueryResult, error) {
	return a.Query(ctx, "SELECT database_name, path, type FROM duckdb_databases() WHERE database_name != 'memory' ORDER BY database_name")
}

// ── File import ──────────────────────────────────────────────────────────────
// The browser can read a File's bytes; we receive them as base64, write to a
// temp file on the real filesystem, and let DuckDB read it natively.

func (a *App) ImportFileFromBase64(ctx context.Context, b64data, origFilename, tableName string) error {
	data, err := base64.StdEncoding.DecodeString(b64data)
	if err != nil {
		return fmt.Errorf("decoding file data: %w", err)
	}

	ext := filepath.Ext(origFilename)
	tmp, err := os.CreateTemp("", "sqgarden_*"+ext)
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}
	tmp.Close()

	readFn := readFnForPath(tmpPath, origFilename)
	safeTable := escapeDoubleQuote(tableName)
	_, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`CREATE TABLE "%s" AS SELECT * FROM %s`, safeTable, readFn))
	return err
}

// ImportFromPath reads a file already on the local filesystem directly into DuckDB.
func (a *App) ImportFromPath(ctx context.Context, filePath, tableName string) error {
	readFn := readFnForPath(filePath, filePath)
	safeTable := escapeDoubleQuote(tableName)
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
		`CREATE TABLE "%s" AS SELECT * FROM %s`, safeTable, readFn,
	)); err != nil {
		if !isCsvPath(filePath) {
			return err
		}
		// Retry with all_varchar=true for the same DuckDB POINT-type false-positive.
		_, err2 := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE TABLE "%s" AS SELECT * FROM read_csv_auto('%s', all_varchar=true)`,
			safeTable, escapeSingleQuote(filePath),
		))
		return err2
	}
	return nil
}

// ImportFromUrl downloads a file over HTTP/HTTPS into a temp file and imports it.
// The file extension is inferred from the URL path; Content-Type is used as a
// fallback. This avoids the DuckDB httpfs extension entirely for plain HTTP URLs.
func (a *App) ImportFromUrl(ctx context.Context, rawURL, tableName string) error {
	if a.locked(ctx) {
		return errTemplateLocked
	}
	if strings.HasPrefix(rawURL, "s3://") {
		return a.importFromS3(ctx, rawURL, tableName)
	}
	req, err := http.NewRequestWithContext(a.ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "sql.garden/1.0")
	req.Header.Set("Accept", "text/csv,application/octet-stream,application/json,*/*")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetching URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	ct := resp.Header.Get("Content-Type")
	if strings.Contains(ct, "text/html") {
		return fmt.Errorf("server returned HTML instead of data (Content-Type: %s) — the URL may require login or JavaScript", ct)
	}

	// Derive extension from the URL path before query string / fragment.
	// Fall back to Content-Type when the path has no recognisable extension.
	urlPath := rawURL
	if i := strings.IndexAny(rawURL, "?#"); i >= 0 {
		urlPath = rawURL[:i]
	}
	ext := strings.ToLower(filepath.Ext(urlPath))
	if ext == "" || ext == "." {
		switch {
		case strings.Contains(ct, "parquet"):
			ext = ".parquet"
		case strings.Contains(ct, "json"):
			ext = ".json"
		default:
			ext = ".csv"
		}
	}

	tmp, err := os.CreateTemp("", "sqgarden_url_*"+ext)
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return fmt.Errorf("downloading: %w", err)
	}
	tmp.Close()

	readFn := readFnForPath(tmpPath, tmpPath)
	safeTable := escapeDoubleQuote(tableName)
	if _, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
		`CREATE TABLE "%s" AS SELECT * FROM %s`, safeTable, readFn,
	)); err != nil && isCsvPath(tmpPath) {
		// DuckDB's auto_detect sometimes misidentifies "(lat, lon)" coordinate
		// strings as PostgreSQL POINT types, which require the postgres extension.
		// Retry with all_varchar=true to skip type inference entirely.
		_, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE TABLE "%s" AS SELECT * FROM read_csv_auto('%s', all_varchar=true)`,
			safeTable, escapeSingleQuote(tmpPath),
		))
	}
	return err
}

// IngestFromUrl fetches a URL and appends or replaces a target DuckDB table.
// conflictMode: "append" inserts new rows, "replace" recreates the table.
func (a *App) IngestFromUrl(ctx context.Context, rawURL, tableName, conflictMode string) (int64, error) {
	if a.locked(ctx) {
		return 0, errTemplateLocked
	}
	req, err := http.NewRequestWithContext(a.ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "sql.garden/1.0")
	req.Header.Set("Accept", "text/csv,application/octet-stream,application/json,*/*")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("fetching URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	ct := resp.Header.Get("Content-Type")
	urlPath := rawURL
	if i := strings.IndexAny(rawURL, "?#"); i >= 0 {
		urlPath = rawURL[:i]
	}
	ext := strings.ToLower(filepath.Ext(urlPath))
	if ext == "" || ext == "." {
		switch {
		case strings.Contains(ct, "parquet"):
			ext = ".parquet"
		case strings.Contains(ct, "json"):
			ext = ".json"
		default:
			ext = ".csv"
		}
	}

	tmp, err := os.CreateTemp("", "sqgarden_ingest_*"+ext)
	if err != nil {
		return 0, fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return 0, fmt.Errorf("downloading: %w", err)
	}
	tmp.Close()

	readFn := readFnForPath(tmpPath, tmpPath)
	safeTable := escapeDoubleQuote(tableName)

	// Check if the target table already exists.
	var exists int
	_ = a.sess(ctx).duck.QueryRowContext(a.ctx,
		`SELECT COUNT(*) FROM information_schema.tables
		 WHERE table_catalog = current_database() AND table_schema = 'main' AND table_name = ?`, tableName,
	).Scan(&exists)

	var rowsAdded int64
	if conflictMode == "replace" || exists == 0 {
		if _, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE OR REPLACE TABLE "%s" AS SELECT * FROM %s`, safeTable, readFn,
		)); err != nil {
			return 0, err
		}
		_ = a.sess(ctx).duck.QueryRowContext(a.ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s"`, safeTable)).Scan(&rowsAdded)
	} else {
		// Append mode: insert rows from the fetched file into the existing table.
		res, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`INSERT INTO "%s" SELECT * FROM %s`, safeTable, readFn,
		))
		if err != nil {
			return 0, err
		}
		rowsAdded, _ = res.RowsAffected()
	}
	return rowsAdded, nil
}

// importFromS3 imports a file from an S3-compatible store using DuckDB's httpfs extension.
func (a *App) importFromS3(ctx context.Context, rawURL, tableName string) error {
	creds, err := a.GetS3Credentials()
	if err != nil {
		return fmt.Errorf("loading S3 credentials: %w", err)
	}

	// Install and load httpfs (idempotent).
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, `INSTALL httpfs; LOAD httpfs`); err != nil {
		return fmt.Errorf("loading httpfs extension: %w", err)
	}

	// Build the CREATE SECRET statement.
	var secretParts []string
	secretParts = append(secretParts, "TYPE S3")
	if creds.Key != "" {
		secretParts = append(secretParts,
			fmt.Sprintf("KEY_ID '%s'", escapeSingleQuote(creds.Key)),
			fmt.Sprintf("SECRET '%s'", escapeSingleQuote(creds.Secret)),
		)
	} else {
		secretParts = append(secretParts, "PROVIDER credential_chain")
	}
	region := creds.Region
	if region == "" {
		region = "us-east-1"
	}
	secretParts = append(secretParts, fmt.Sprintf("REGION '%s'", escapeSingleQuote(region)))
	if creds.Endpoint != "" {
		secretParts = append(secretParts, fmt.Sprintf("ENDPOINT '%s'", escapeSingleQuote(creds.Endpoint)))
		secretParts = append(secretParts, "URL_STYLE 'path'")
	}
	secretSQL := fmt.Sprintf("CREATE OR REPLACE SECRET sqg_s3 (%s)", strings.Join(secretParts, ", "))
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, secretSQL); err != nil {
		return fmt.Errorf("configuring S3 secret: %w", err)
	}

	// Determine file type from the s3:// path.
	urlPath := rawURL
	if i := strings.IndexAny(rawURL, "?#"); i >= 0 {
		urlPath = rawURL[:i]
	}
	ext := strings.ToLower(filepath.Ext(urlPath))

	safeURL := escapeSingleQuote(rawURL)
	safeTable := escapeDoubleQuote(tableName)

	var readExpr string
	switch ext {
	case ".parquet":
		readExpr = fmt.Sprintf("read_parquet('%s')", safeURL)
	case ".json", ".jsonl", ".ndjson":
		readExpr = fmt.Sprintf("read_json_auto('%s')", safeURL)
	default:
		readExpr = fmt.Sprintf("read_csv_auto('%s')", safeURL)
	}

	_, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`CREATE TABLE "%s" AS SELECT * FROM %s`, safeTable, readExpr))
	return err
}

// ImportSqliteFromPath imports all user tables from a SQLite file already on disk.
// prefix is prepended to each table name (e.g. "crm_" → "crm_users"). Empty = no prefix.
// Returns the DuckDB table names created.
func (a *App) ImportSqliteFromPath(ctx context.Context, filePath, prefix string) ([]string, error) {
	alias := fmt.Sprintf("_sqg_%d", time.Now().UnixNano())
	safePath := escapeSingleQuote(filePath)
	safeAlias := escapeDoubleQuote(alias)

	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
		`ATTACH '%s' AS "%s" (TYPE SQLITE, READ_ONLY)`, safePath, safeAlias,
	)); err != nil {
		return nil, fmt.Errorf("attaching SQLite DB: %w", err)
	}
	defer a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`DETACH "%s"`, safeAlias)) //nolint:errcheck

	tableRows, err := a.sess(ctx).duck.QueryContext(a.ctx, fmt.Sprintf(
		`SELECT table_name FROM information_schema.tables WHERE table_catalog = '%s' AND table_schema = 'main' ORDER BY table_name`,
		escapeSingleQuote(alias),
	))
	if err != nil {
		return nil, fmt.Errorf("listing SQLite tables: %w", err)
	}
	var srcTables []string
	for tableRows.Next() {
		var name string
		if err := tableRows.Scan(&name); err != nil {
			tableRows.Close()
			return nil, err
		}
		srcTables = append(srcTables, name)
	}
	tableRows.Close()
	if err := tableRows.Err(); err != nil {
		return nil, err
	}

	var created []string
	for _, tbl := range srcTables {
		base := tbl
		if prefix != "" {
			base = prefix + tbl
		}
		target, err := a.uniqueTableName(ctx, base)
		if err != nil {
			continue
		}
		src := fmt.Sprintf(`"%s"."%s"`, safeAlias, escapeDoubleQuote(tbl))
		if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE TABLE "%s" AS SELECT * FROM %s`, escapeDoubleQuote(target), src,
		)); err != nil {
			continue
		}
		created = append(created, target)
	}
	return created, nil
}

const dataFilePattern = "*.csv;*.tsv;*.parquet;*.json;*.jsonl;*.sqlite;*.db"

// fileFilter is a save-dialog filter: a label and a ;-separated glob list.
type fileFilter struct{ name, pattern string }

// promptSave shows the native save dialog and returns the chosen path, or ""
// if the user cancelled.
func promptSave(title, suggestedName string, filters []fileFilter) (string, error) {
	d := application.Get().Dialog.SaveFile().
		SetMessage(title).
		SetFilename(suggestedName).
		CanCreateDirectories(true)
	for _, f := range filters {
		d.AddFilter(f.name, f.pattern)
	}
	return d.PromptForSingleSelection()
}

// OpenFileDialog shows the native file picker for a single file.
func (a *App) OpenFileDialog() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Open data file").
		AddFilter("Data files", dataFilePattern).
		PromptForSingleSelection()
}

// OpenMultipleFilesDialog shows the native file picker allowing multiple selection.
func (a *App) OpenMultipleFilesDialog() ([]string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Open data files").
		AddFilter("Data files", dataFilePattern).
		PromptForMultipleSelection()
}

// SaveFileWithDialog shows the native save-file dialog pre-filled with the
// suggested filename, then writes content to the chosen path.
// Returns the path written to, or an empty string if the user cancelled.
func (a *App) SaveFileWithDialog(suggestedName, content string) (string, error) {
	ext := strings.TrimPrefix(filepath.Ext(suggestedName), ".")

	filterMap := map[string]fileFilter{
		"csv":  {"CSV (*.csv)", "*.csv"},
		"tsv":  {"TSV (*.tsv)", "*.tsv"},
		"json": {"JSON (*.json)", "*.json"},
		"md":   {"Markdown (*.md)", "*.md"},
		"svg":  {"SVG Image (*.svg)", "*.svg"},
	}
	filters := []fileFilter{}
	if f, ok := filterMap[ext]; ok {
		filters = append(filters, f)
	}
	filters = append(filters, fileFilter{"All files", "*.*"})

	path, err := promptSave("Save file", suggestedName, filters)
	if err != nil || path == "" {
		return "", err
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("writing file: %w", err)
	}
	return path, nil
}

// SaveImageFileWithDialog shows a native save dialog for a PNG image supplied
// as a base64 data URL (data:image/png;base64,...). Returns the written path.
func (a *App) SaveImageFileWithDialog(suggestedName, dataURL string) (string, error) {
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		return "", fmt.Errorf("unexpected data URL format")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		return "", fmt.Errorf("decoding image: %w", err)
	}

	path, err := promptSave("Save image", suggestedName, []fileFilter{
		{"PNG Image (*.png)", "*.png"},
		{"All files", "*.*"},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0644); err != nil {
		return "", fmt.Errorf("writing file: %w", err)
	}
	return path, nil
}

// ImportSqliteFromBase64 imports all user tables from a SQLite database file.
// Native DuckDB (non-WASM) can ATTACH SQLite files directly.
// Returns the DuckDB table names that were created.
func (a *App) ImportSqliteFromBase64(ctx context.Context, b64data, origFilename string) ([]string, error) {
	data, err := base64.StdEncoding.DecodeString(b64data)
	if err != nil {
		return nil, fmt.Errorf("decoding file data: %w", err)
	}

	ext := filepath.Ext(origFilename)
	tmp, err := os.CreateTemp("", "sqgarden_*"+ext)
	if err != nil {
		return nil, fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("writing temp file: %w", err)
	}
	tmp.Close()

	alias := fmt.Sprintf("_sqg_%d", time.Now().UnixNano())
	safePath := escapeSingleQuote(tmpPath)
	safeAlias := escapeDoubleQuote(alias)

	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
		`ATTACH '%s' AS "%s" (TYPE SQLITE, READ_ONLY)`, safePath, safeAlias,
	)); err != nil {
		return nil, fmt.Errorf("attaching SQLite DB: %w", err)
	}
	defer a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`DETACH "%s"`, safeAlias)) //nolint:errcheck

	// List user tables from the attached database
	tableRows, err := a.sess(ctx).duck.QueryContext(a.ctx, fmt.Sprintf(
		`SELECT table_name FROM information_schema.tables WHERE table_catalog = '%s' AND table_schema = 'main' ORDER BY table_name`,
		escapeSingleQuote(alias),
	))
	if err != nil {
		return nil, fmt.Errorf("listing SQLite tables: %w", err)
	}
	var srcTables []string
	for tableRows.Next() {
		var name string
		if err := tableRows.Scan(&name); err != nil {
			tableRows.Close()
			return nil, err
		}
		srcTables = append(srcTables, name)
	}
	tableRows.Close()
	if err := tableRows.Err(); err != nil {
		return nil, err
	}

	var created []string
	for _, tbl := range srcTables {
		target, err := a.uniqueTableName(ctx, tbl)
		if err != nil {
			continue
		}
		src := fmt.Sprintf(`"%s"."%s"`, safeAlias, escapeDoubleQuote(tbl))
		if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
			`CREATE TABLE "%s" AS SELECT * FROM %s`, escapeDoubleQuote(target), src,
		)); err != nil {
			continue
		}
		created = append(created, target)
	}
	return created, nil
}

// uniqueTableName returns a name not already used in the main DuckDB schema.
func (a *App) uniqueTableName(ctx context.Context, base string) (string, error) {
	name := base
	for i := 1; i <= 100; i++ {
		rows, err := a.sess(ctx).duck.QueryContext(a.ctx, fmt.Sprintf(
			`SELECT 1 FROM information_schema.tables WHERE table_catalog = current_database() AND table_schema = 'main' AND table_name = '%s' LIMIT 1`,
			escapeSingleQuote(name),
		))
		if err != nil {
			return "", err
		}
		exists := rows.Next()
		rows.Close()
		if !exists {
			return name, nil
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}
	return "", fmt.Errorf("could not find unique name for %q after 100 attempts", base)
}

// CopyTableToParquet serialises a DuckDB table to Parquet and returns it
// base64-encoded. Used by usePersistence to save table data to IndexedDB
// (same as the web version) until the SQLite persistence layer is wired up.
func (a *App) CopyTableToParquet(ctx context.Context, tableName string) (string, error) {
	tmp, err := os.CreateTemp("", "sqgarden_export_*.parquet")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	safeTable := escapeDoubleQuote(tableName)
	safePath := escapeSingleQuote(tmpPath)
	if _, err := a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(`COPY "%s" TO '%s' (FORMAT PARQUET)`, safeTable, safePath)); err != nil {
		return "", err
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func normalizeValue(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case []byte:
		// Try JSON first, fall back to string
		var j any
		if json.Unmarshal(val, &j) == nil {
			return j
		}
		return string(val)
	case time.Time:
		return val.Format(time.RFC3339Nano)
	case duckdb.Decimal:
		// Otherwise it reaches the frontend as {Width, Scale, Value}.
		return val.Float64()
	case float32:
		return finite(float64(val), val)
	case float64:
		return finite(val, val)
	case []any:
		for i := range val {
			val[i] = normalizeValue(val[i])
		}
		return val
	case map[string]any:
		for k := range val {
			val[k] = normalizeValue(val[k])
		}
		return val
	default:
		return val
	}
}

// finite returns v, or f as text when it's NaN or infinite: JSON has no number
// for those, so one would fail the whole result.
func finite(f float64, v any) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return v
}

func isCsvPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv", ".tsv", ".txt", "":
		return true
	}
	return false
}

func escapeSingleQuote(s string) string {
	result := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			result = append(result, '\'', '\'')
		} else {
			result = append(result, s[i])
		}
	}
	return string(result)
}

func escapeDoubleQuote(s string) string {
	result := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			result = append(result, '"', '"')
		} else {
			result = append(result, s[i])
		}
	}
	return string(result)
}

// readFnForPath returns the DuckDB read function call for a given file path,
// using the original filename's extension to pick the right reader.
func readFnForPath(tmpPath, origName string) string {
	ext := strings.ToLower(filepath.Ext(origName))
	safePath := escapeSingleQuote(tmpPath)
	switch ext {
	case ".parquet":
		return fmt.Sprintf("read_parquet('%s')", safePath)
	case ".json":
		return fmt.Sprintf("read_json_auto('%s')", safePath)
	case ".jsonl", ".ndjson":
		return fmt.Sprintf("read_json_auto('%s', format='newline_delimited')", safePath)
	case ".tsv":
		return fmt.Sprintf("read_csv_auto('%s', delim='\t')", safePath)
	default: // .csv, .txt, and anything else
		return fmt.Sprintf("read_csv_auto('%s')", safePath)
	}
}
