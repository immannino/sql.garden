package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sql.garden/internal/tunnel"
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

// connectServer opens one of the user's saved Postgres connections.
// The returned func closes the connection and any SSH tunnel under it.
func connectServer(ctx context.Context, cmd *cli.Command, name string) (*pgx.Conn, func(), error) {
	saved, err := savedPostgres(cmd, name)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := pgx.ParseConfig(saved.DSN)
	if err != nil {
		// pgx's message can quote the connection string.
		return nil, nil, exit(exitFailed, "the connection string of %q couldn't be read", saved.Name)
	}
	pg.Harden(cfg)
	var via *tunnel.Tunnel
	if saved.SSHHost != "" {
		host, port, err := tunnel.Target(saved.DSN)
		if err != nil {
			return nil, nil, exit(exitFailed, "%s: %v", saved.Name, err)
		}
		if via, err = tunnel.Open(saved.SSHHost, host, port); err != nil {
			return nil, nil, exit(exitFailed, "%s: %v", saved.Name, err)
		}
		via.Apply(cfg)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		via.Close()
		return nil, nil, exit(exitFailed, "connecting to %s: %v", saved.Name, err)
	}
	return conn, func() {
		conn.Close(context.Background())
		via.Close()
	}, nil
}

// readServer sends one statement in its own read-only transaction, handing
// each row to row until it returns false.
func readServer(ctx context.Context, conn *pgx.Conn, query string, row func([]any) bool) (cols []string, more bool, err error) {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	rows, err := tx.Query(queryCtx, query)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, false, err
		}
		if !row(vals) {
			cancel() // don't wait for the rest
			return cols, true, nil
		}
	}
	rows.Close()
	return cols, false, rows.Err()
}

// runServer sends one statement to a Postgres server, read-only, and prints
// its rows.
func runServer(ctx context.Context, cmd *cli.Command, name, query, format string, limit int) error {
	// Ctrl+C stops the query on the server too.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	conn, closeServer, err := connectServer(ctx, cmd, name)
	if err != nil {
		return err
	}
	defer closeServer()
	var result [][]any
	cols, more, err := readServer(ctx, conn, query, func(vals []any) bool {
		if limit > 0 && len(result) == limit {
			return false
		}
		for i, v := range vals {
			vals[i] = serverValue(v, format)
		}
		result = append(result, vals)
		return true
	})
	if err != nil {
		return exit(exitFailed, "%v", err)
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
