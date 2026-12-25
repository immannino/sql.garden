package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/urfave/cli/v3"

	"sql.garden/internal/appstate"
	"sql.garden/internal/pg"
	"sql.garden/internal/workspace"
)

// savedPostgres finds one of the user's own saved Postgres connections. The
// name always comes from the command line, never from a workspace's files, so
// a folder can't choose which database gets its SQL.
func savedPostgres(cmd *cli.Command, name string) (appstate.Connection, error) {
	var found appstate.Connection
	err := withState(cmd, func(db *appstate.DB) error {
		conns, err := db.ListConnections()
		if err != nil {
			return exit(exitBroken, "%v", err)
		}
		var have []string
		for _, c := range conns {
			if !strings.EqualFold(c.Type, "postgres") {
				continue
			}
			if strings.EqualFold(c.Name, name) || workspace.Alias(c.Name) == name {
				found = c
				return nil
			}
			have = append(have, c.Name)
		}
		if len(have) == 0 {
			return exit(exitUsage, "no saved Postgres connections; add one with sqlgarden connection add")
		}
		return exit(exitUsage, "no saved Postgres connection %q (have: %s)", name, strings.Join(have, ", "))
	})
	return found, err
}

// runServer sends one statement to a Postgres server in a read-only
// transaction and prints its rows.
func runServer(ctx context.Context, cmd *cli.Command, name, query, format string, limit int) error {
	saved, err := savedPostgres(cmd, name)
	if err != nil {
		return err
	}
	cfg, err := pgx.ParseConfig(saved.DSN)
	if err != nil {
		// pgx's message can quote the connection string.
		return exit(exitFailed, "the connection string of %q couldn't be read", saved.Name)
	}
	pg.Harden(cfg)

	// Ctrl+C stops the query on the server too.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return exit(exitFailed, "connecting to %s: %v", saved.Name, err)
	}
	defer conn.Close(context.Background())
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	rows, err := tx.Query(queryCtx, query)
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	defer rows.Close()
	var cols []string
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	var result [][]any
	more := false
	for rows.Next() {
		if limit > 0 && len(result) == limit {
			more = true
			break
		}
		vals, err := rows.Values()
		if err != nil {
			return exit(exitFailed, "%v", err)
		}
		for i, v := range vals {
			vals[i] = serverValue(v, format)
		}
		result = append(result, vals)
	}
	if more {
		cancel() // don't wait for the rest
		rows.Close()
	} else if rows.Close(); rows.Err() != nil {
		return exit(exitFailed, "%v", rows.Err())
	}
	if err := printRows(out(cmd), errw(cmd), format, cols, result, len(result)); err != nil {
		return err
	}
	if more {
		fmt.Fprintf(errw(cmd), "showing the first %d rows (--limit 0 prints all)\n", limit)
	}
	return nil
}

// serverValue readies a Postgres value for printRows, which formats times
// itself. JSON and array values are written as JSON rather than Go syntax.
func serverValue(v any, format string) any {
	switch x := v.(type) {
	case []byte:
		return pg.Value(x)
	case map[string]any, []any:
		if format != "json" {
			if b, err := json.Marshal(pg.Value(x)); err == nil {
				return string(b)
			}
		}
	}
	if _, ok := v.(time.Time); ok {
		return v
	}
	return pg.Value(v)
}
