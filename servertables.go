package main

// A server card set to "Use as table": its whole result is copied into an
// in-memory DuckDB table named after the card, so DuckDB SQL can join it with
// anything else. The server does its part in its own dialect; nothing is saved
// to disk.

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/marcboeker/go-duckdb"
)

// maxServerTableRows stops a query from pulling a whole database by accident.
var maxServerTableRows = 1_000_000

const serverTableStaging = "__sqg_staging"

// serverTables are the tables a session filled from a server, by lower-case name.
type serverTables struct {
	mu     sync.Mutex // one copy at a time
	byName map[string]serverTable
}

type serverTable struct {
	alias, query string
	rows         int
	filled       time.Time
}

// textResult is a result as Postgres writes it, which DuckDB can cast from.
type textResult struct {
	columns []string
	types   []string // DuckDB types
	rows    [][]driver.Value
}

// text reads a query's whole result, always in a read-only transaction.
func (s *pgServer) text(ctx context.Context, query string, max int) (textResult, error) {
	var out textResult
	pool, err := s.open()
	if err != nil {
		return out, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return out, err
	}
	defer conn.Release()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Dates and times in a form that doesn't depend on the server's settings.
	for _, set := range []string{"SET LOCAL datestyle = 'ISO, YMD'", "SET LOCAL timezone = 'UTC'"} {
		if _, err := tx.Exec(ctx, set); err != nil {
			return out, err
		}
	}

	queryCtx, stop := context.WithCancel(ctx)
	defer stop()
	rows, err := tx.Query(queryCtx, query, pgx.QueryResultFormats{pgx.TextFormatCode})
	if err != nil {
		return out, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for _, f := range rows.FieldDescriptions() {
		name := f.Name
		for i := 2; seen[strings.ToLower(name)]; i++ {
			name = fmt.Sprintf("%s_%d", f.Name, i)
		}
		seen[strings.ToLower(name)] = true
		out.columns = append(out.columns, name)
		out.types = append(out.types, duckType(f.DataTypeOID, f.TypeModifier))
	}
	if len(out.columns) == 0 {
		return out, fmt.Errorf("the query returns no columns, so there's no table to make")
	}
	for rows.Next() {
		if len(out.rows) == max {
			stop()
			return out, fmt.Errorf("the query returns more than %d rows; narrow or aggregate it on the server", max)
		}
		raw := rows.RawValues()
		row := make([]driver.Value, len(raw))
		for i, v := range raw {
			if v != nil {
				row[i] = string(v)
			}
		}
		out.rows = append(out.rows, row)
	}
	rows.Close()
	return out, rows.Err()
}

// duckType is the DuckDB type for a Postgres column. Types with no close match
// (arrays, JSON, intervals, enums …) stay as the text Postgres writes.
func duckType(oid uint32, typmod int32) string {
	switch oid {
	case pgtype.BoolOID:
		return "BOOLEAN"
	case pgtype.Int2OID:
		return "SMALLINT"
	case pgtype.Int4OID:
		return "INTEGER"
	case pgtype.Int8OID:
		return "BIGINT"
	case pgtype.Float4OID:
		return "FLOAT"
	case pgtype.Float8OID:
		return "DOUBLE"
	case pgtype.NumericOID:
		if typmod >= 4 {
			precision, scale := (typmod-4)>>16&0xffff, (typmod-4)&0xffff
			if precision >= 1 && precision <= 38 && scale >= 0 && scale <= precision {
				return fmt.Sprintf("DECIMAL(%d,%d)", precision, scale)
			}
		}
		return "DOUBLE"
	case pgtype.DateOID:
		return "DATE"
	case pgtype.TimeOID:
		return "TIME"
	case pgtype.TimestampOID:
		return "TIMESTAMP"
	case pgtype.TimestamptzOID:
		return "TIMESTAMPTZ"
	case pgtype.UUIDOID:
		return "UUID"
	}
	return "VARCHAR"
}

// MaterializeServer fills the table name from a query on the Postgres server
// behind alias, and returns how many rows it holds. With refresh false, a table
// already filled by the same query is kept as it is.
func (a *App) MaterializeServer(ctx context.Context, alias, name, query string, refresh bool) (int, error) {
	if a.locked(ctx) {
		return 0, errTemplateLocked
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, serverTableStaging) {
		return 0, fmt.Errorf("the card needs a name to use as the table's")
	}
	s := a.sess(ctx)
	asked := time.Now()
	s.tables.mu.Lock()
	defer s.tables.mu.Unlock()

	key := strings.ToLower(name)
	have, ours := s.tables.byName[key]
	exists := a.tableExists(ctx, name)
	if ours && exists && have.alias == alias && have.query == query &&
		// Filled while this call was waiting: that's as fresh as a refresh.
		(!refresh || have.filled.After(asked)) {
		return have.rows, nil
	}
	if exists && !ours {
		if !refresh {
			return 0, nil // a query that names it reads the table that's there
		}
		return 0, fmt.Errorf("there's already a table called %q; rename the card", name)
	}
	server := s.pg.get(alias)
	if server == nil {
		return 0, fmt.Errorf("%s isn't connected", alias)
	}
	result, err := server.text(ctx, query, maxServerTableRows)
	if err != nil {
		return 0, err
	}
	if err := fillTable(ctx, s, name, result); err != nil {
		return 0, fmt.Errorf("copying the result into %q: %w", name, err)
	}
	if s.tables.byName == nil {
		s.tables.byName = map[string]serverTable{}
	}
	s.tables.byName[key] = serverTable{alias: alias, query: query, rows: len(result.rows), filled: time.Now()}
	return len(result.rows), nil
}

// fillTable loads the text into a staging table, then casts it into place, so a
// failure leaves the previous table as it was.
func fillTable(ctx context.Context, s *session, name string, r textResult) error {
	conn, err := s.duck.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	staging := make([]string, len(r.columns))
	cast := make([]string, len(r.columns))
	for i, col := range r.columns {
		staging[i] = fmt.Sprintf("c%d VARCHAR", i)
		cast[i] = fmt.Sprintf(`CAST(c%d AS %s) AS "%s"`, i, r.types[i], escapeDoubleQuote(col))
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("CREATE OR REPLACE TABLE memory.main.%s (%s)", serverTableStaging, strings.Join(staging, ", "))); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "DROP TABLE IF EXISTS memory.main."+serverTableStaging)
	}()
	if err := conn.Raw(func(dc any) error {
		appender, err := duckdb.NewAppenderFromConn(dc.(driver.Conn), "", serverTableStaging)
		if err != nil {
			return err
		}
		for _, row := range r.rows {
			if err := appender.AppendRow(row...); err != nil {
				_ = appender.Close()
				return err
			}
		}
		return appender.Close()
	}); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, fmt.Sprintf(`CREATE OR REPLACE TABLE memory.main."%s" AS SELECT %s FROM memory.main.%s`,
		escapeDoubleQuote(name), strings.Join(cast, ", "), serverTableStaging))
	return err
}

// DropServerTable removes a table MaterializeServer made. Other tables are left
// alone.
func (a *App) DropServerTable(ctx context.Context, name string) error {
	s := a.sess(ctx)
	s.tables.mu.Lock()
	defer s.tables.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(name))
	if _, ours := s.tables.byName[key]; !ours {
		return nil
	}
	delete(s.tables.byName, key)
	_, err := s.duck.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS memory.main."%s"`, escapeDoubleQuote(strings.TrimSpace(name))))
	return err
}
