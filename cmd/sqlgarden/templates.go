package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sql.garden/internal/workspace"
)

// Templates for sqlgarden init --template.
var templates = map[string]func(dir string) error{
	"blank":  func(string) error { return nil },
	"sample": sampleTemplate,
	"ci":     ciTemplate,
}

const templateNames = "blank, sample or ci"

// sampleTemplate adds a small orders table and a note, query, chart and test
// that use it, so the canvas has something to show and sqlgarden test passes.
func sampleTemplate(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return err
	}
	defer db.Close()
	path := filepath.Join(dir, "data", "orders.parquet")
	if _, err := db.Exec(`COPY (
		SELECT range + 1 AS order_id,
		       DATE '2026-01-01' + CAST(range % 365 AS INTEGER) AS ordered_on,
		       ['North', 'South', 'East', 'West'][CAST(range % 4 AS INTEGER) + 1] AS region,
		       ROUND(20 + (range * 37 % 480) + (range % 7) * 0.25, 2) AS amount
		FROM range(1000)
	) TO ` + literal(path) + ` (FORMAT PARQUET)`); err != nil {
		return fmt.Errorf("writing sample data: %w", err)
	}
	_, m, _, err := workspace.Read(dir)
	if err != nil {
		return err
	}
	canvas := m.Canvases[0]
	add := func(n workspace.Node) (string, error) {
		_, id, err := workspace.AddNode(dir, canvas, n)
		return id, err
	}
	if _, err := add(workspace.Node{"kind": "markdown", "name": "Start here", "content": "# Orders sample\n\n" +
		"`orders` is a table in `data/orders.parquet`. Edit the query, or run `sqlgarden test` to check the data.\n"}); err != nil {
		return err
	}
	q, err := add(workspace.Node{"kind": "query", "name": "Revenue by region",
		"sql": "SELECT region, count(*) AS orders, round(sum(amount), 2) AS revenue\nFROM orders\nGROUP BY region\nORDER BY revenue DESC"})
	if err != nil {
		return err
	}
	if _, err := add(workspace.Node{"kind": "chart", "name": "Revenue by region", "sourceId": q, "chartType": "barY", "xColumn": "region", "yColumn": "revenue"}); err != nil {
		return err
	}
	_, err = add(workspace.Node{"kind": "test", "name": "No negative amounts", "sql": "SELECT * FROM orders WHERE amount < 0", "assertionMode": "no_rows"})
	return err
}

const ciWorkflow = `# Runs sqlgarden lint and test on every push and pull request.
name: sql.garden

on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Install sqlgarden
        run: curl -sSL https://github.com/immannino/sql.garden/releases/latest/download/sqlgarden-linux-amd64.tar.gz | tar -xz -C /usr/local/bin sqlgarden
      - run: sqlgarden lint
      - run: sqlgarden test
`

// ciTemplate adds a GitHub Actions workflow that lints and tests the
// workspace, and stops ignoring data/ so the tests have their tables.
func ciTemplate(dir string) error {
	wf := filepath.Join(dir, ".github", "workflows", "sqlgarden.yml")
	if _, err := os.Stat(wf); err == nil {
		return fmt.Errorf("%s already exists", wf)
	}
	if err := os.MkdirAll(filepath.Dir(wf), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(wf, []byte(ciWorkflow), 0o644); err != nil {
		return err
	}
	gi := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(gi)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "data/" {
			lines[i] = "# data/   (kept in git: the CI tests read these tables)"
		}
	}
	return os.WriteFile(gi, []byte(strings.Join(lines, "\n")), 0o644)
}
