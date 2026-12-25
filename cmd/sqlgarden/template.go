package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/urfave/cli/v3"

	"sql.garden/internal/template"
)

// ── template ─────────────────────────────────────────────────────────────────

func templateCommand() *cli.Command {
	return &cli.Command{
		Name:  "template",
		Usage: "Check template folders",
		Commands: []*cli.Command{
			{
				Name:      "check",
				Usage:     "Check a template folder: format, files, SQL and tests; exits with 1 on problems",
				ArgsUsage: "<folder>",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "json", Usage: "print results as JSON"},
				},
				Action: templateCheckAction,
			},
		},
	}
}

func templateCheckAction(_ context.Context, cmd *cli.Command) error {
	if cmd.NArg() != 1 {
		return exit(exitUsage, "usage: sqlgarden template check <folder>")
	}
	dir := cmd.Args().First()

	res, err := template.Check(dir, openDuckTemplateEngine)
	if err != nil {
		return exit(exitUsage, "%v", err)
	}

	stdout := out(cmd)
	if cmd.Bool("json") {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"valid":    res.Valid(),
			"path":     res.Dir,
			"summary":  res.Summary,
			"problems": res.Problems,
		})
		if !res.Valid() {
			return exit(exitFailed, "")
		}
		return nil
	}

	if !res.Valid() {
		for _, p := range res.Problems {
			fmt.Fprintf(stdout, "ERROR   %s\n", p)
		}
		fmt.Fprintf(stdout, "%s: %d problem(s)\n", dir, len(res.Problems))
		return exit(exitFailed, "")
	}

	fmt.Fprintf(stdout, "%s: valid (%d table(s), %d node(s), %d test(s))\n",
		dir, res.Summary.Tables, res.Summary.Nodes, res.Summary.Tests)
	return nil
}

// duckTemplateEngine implements template.Engine using a fresh in-memory
// DuckDB instance with a single connection so loaded tables and lockdown
// settings apply to every query.
type duckTemplateEngine struct {
	db *sql.DB
}

func openDuckTemplateEngine() (template.Engine, error) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("opening DuckDB: %w", err)
	}
	db.SetMaxOpenConns(1)
	return &duckTemplateEngine{db: db}, nil
}

func (e *duckTemplateEngine) LoadCSV(tableName, csvPath string) error {
	_, _, err := loadCSVTable(e.db, tableName, csvPath)
	return err
}

// LockDown cuts the engine off before a template's SQL runs. The app's
// lockEngine sets the same, so keep the two alike.
func (e *duckTemplateEngine) LockDown() error {
	for _, q := range []string{
		`SET autoinstall_known_extensions=false`,
		`SET autoload_known_extensions=false`,
		`SET enable_external_access=false`,
		`SET lock_configuration=true`,
	} {
		if _, err := e.db.Exec(q); err != nil {
			return fmt.Errorf("locking the database (%s): %w", q, err)
		}
	}
	return nil
}

func (e *duckTemplateEngine) Query(q string) ([][]any, error) {
	return queryRows(e.db, q)
}

func (e *duckTemplateEngine) Close() error {
	return e.db.Close()
}
