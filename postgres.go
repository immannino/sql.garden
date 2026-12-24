package main

// Queries sent to a Postgres server as they are, rather than through DuckDB:
// the server does the filtering, joining and sorting, and only the rows shown
// come back. DuckDB's ATTACH stays for joining Postgres with local tables.

import (
	"context"
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgServer is one connected Postgres database. Its pool opens on first use.
type pgServer struct {
	dsn      string
	readOnly bool

	mu   sync.Mutex
	pool *pgxpool.Pool
}

// pgServers holds a session's Postgres connections by alias.
type pgServers struct {
	mu      sync.Mutex
	byAlias map[string]*pgServer
}

func (p *pgServers) set(alias, dsn string, readOnly bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byAlias == nil {
		p.byAlias = map[string]*pgServer{}
	}
	p.byAlias[alias].close()
	p.byAlias[alias] = &pgServer{dsn: dsn, readOnly: readOnly}
}

func (p *pgServers) remove(alias string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byAlias[alias].close()
	delete(p.byAlias, alias)
}

func (p *pgServers) get(alias string) *pgServer {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.byAlias[alias]
}

func (p *pgServers) aliases() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []string{}
	for alias := range p.byAlias {
		out = append(out, alias)
	}
	slices.Sort(out)
	return out
}

func (p *pgServers) closeAll() {
	for _, alias := range p.aliases() {
		p.remove(alias)
	}
}

func (s *pgServer) close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pool != nil {
		// Close waits for queries in flight; don't hold the caller up for them.
		go s.pool.Close()
		s.pool = nil
	}
}

func (s *pgServer) open() (*pgxpool.Pool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pool != nil {
		return s.pool, nil
	}
	cfg, err := pgxpool.ParseConfig(s.dsn)
	if err != nil {
		// pgx's message can quote the connection string.
		return nil, fmt.Errorf("the connection string couldn't be read")
	}
	cfg.MaxConns = 4
	// The extended protocol takes one statement per call, so SQL can't end the
	// read-only transaction and carry on. Whatever the connection string says.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	// Cancelling tells the server to stop, not just this end.
	cfg.ConnConfig.BuildContextWatcherHandler = func(c *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: c, DeadlineDelay: 3 * time.Second}
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	s.pool = pool
	return pool, nil
}

// query runs one statement. maxRows <= 0 returns every row. On a read-only
// connection it stops reading past maxRows and sets More; a writable one reads
// to the end, so that stopping can't undo a write that returns rows.
func (s *pgServer) query(ctx context.Context, query string, maxRows int) (QueryResult, error) {
	start := time.Now()
	pool, err := s.open()
	if err != nil {
		return QueryResult{}, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer conn.Release()

	mode := pgx.ReadWrite
	if s.readOnly {
		mode = pgx.ReadOnly
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return QueryResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	queryCtx, stop := context.WithCancel(ctx)
	defer stop()
	rows, err := tx.Query(queryCtx, query)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	cols := make([]string, len(fields))
	types := make([]string, len(fields))
	for i, f := range fields {
		cols[i] = f.Name
		types[i] = pgTypeName(conn.Conn().TypeMap(), f.DataTypeOID)
	}

	out := make([]map[string]any, 0)
	total, more := 0, false
	for rows.Next() {
		if maxRows > 0 && total == maxRows && s.readOnly {
			more = true
			break
		}
		total++
		if maxRows > 0 && total > maxRows {
			continue // count only
		}
		vals, err := rows.Values()
		if err != nil {
			return QueryResult{}, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			row[col] = pgValue(vals[i])
		}
		out = append(out, row)
	}
	if more {
		// Ask the server to stop rather than send the rest. The connection is
		// discarded by the pool.
		stop()
		rows.Close()
	} else {
		rows.Close()
		if err := rows.Err(); err != nil {
			return QueryResult{}, err
		}
		if !s.readOnly {
			if err := tx.Commit(ctx); err != nil {
				return QueryResult{}, err
			}
		}
	}

	return QueryResult{
		Columns:     cols,
		ColumnTypes: types,
		Rows:        out,
		RowCount:    total,
		DurationMs:  float64(time.Since(start).Microseconds()) / 1000,
		Truncated:   more || len(out) < total,
		More:        more,
	}, nil
}

// pgTypeNames gives Postgres types the names DuckDB results use, which the
// app's column badges and charts know.
var pgTypeNames = map[string]string{
	"int2": "SMALLINT", "int4": "INTEGER", "int8": "BIGINT", "float4": "FLOAT", "float8": "DOUBLE",
	"numeric": "DECIMAL", "bool": "BOOLEAN", "text": "VARCHAR", "varchar": "VARCHAR", "bpchar": "VARCHAR",
	"name": "VARCHAR", "timestamptz": "TIMESTAMP WITH TIME ZONE", "jsonb": "JSON",
}

func pgTypeName(m *pgtype.Map, oid uint32) string {
	t, ok := m.TypeForOID(oid)
	if !ok {
		return "" // an enum or other type of the database's own
	}
	if name, ok := pgTypeNames[t.Name]; ok {
		return name
	}
	return strings.ToUpper(t.Name)
}

// pgValue turns a value into one that survives the trip to the window.
func pgValue(v any) any {
	switch val := v.(type) {
	case nil, bool, string, int16, int32, int64, map[string]any:
		return val
	case float32:
		return pgFloat(float64(val))
	case float64:
		return pgFloat(val)
	case time.Time:
		return val.Format(time.RFC3339Nano)
	case []byte:
		return `\x` + hex.EncodeToString(val)
	case [16]byte:
		return fmt.Sprintf("%x-%x-%x-%x-%x", val[0:4], val[4:6], val[6:8], val[8:10], val[10:16])
	case []any:
		out := make([]any, len(val))
		for i, x := range val {
			out[i] = pgValue(x)
		}
		return out
	case pgtype.Numeric:
		f, err := val.Float64Value()
		if err != nil || !f.Valid {
			return nil
		}
		return pgFloat(f.Float64)
	case driver.Valuer: // intervals, ranges and the like, as Postgres writes them
		s, err := val.Value()
		if err != nil {
			return fmt.Sprint(val)
		}
		return s
	case fmt.Stringer:
		return val.String()
	default:
		return val
	}
}

// pgFloat keeps NaN and infinity, which JSON has no number for, as text.
func pgFloat(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Sprint(f)
	}
	return f
}

// ServerConnections lists the connected Postgres databases whose cards can run
// on the server.
func (a *App) ServerConnections(ctx context.Context) []string {
	if a.locked(ctx) {
		return []string{}
	}
	return a.sess(ctx).pg.aliases()
}

// queryServer runs SQL, in the database's own dialect, on the Postgres server
// behind a connection.
func (a *App) queryServer(ctx context.Context, alias, query string, maxRows int) (QueryResult, error) {
	if a.locked(ctx) {
		return QueryResult{}, errTemplateLocked
	}
	server := a.sess(ctx).pg.get(alias)
	if server == nil {
		return QueryResult{}, fmt.Errorf("%s isn't connected", alias)
	}
	return server.query(ctx, query, maxRows)
}
