package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

// Templates for sqlgarden init --template.
var templates = map[string]func(dir string) error{
	"blank":  func(string) error { return nil },
	"sample": sampleTemplate,
	"ci":     ciTemplate,
}

var templateNames = func() string {
	names := []string{"blank", "sample", "ci"}
	for _, ds := range sampledata.Datasets {
		id := ds.ID
		templates[id] = func(dir string) error { return sampleDatasetTemplate(dir, id) }
		names = append(names, id)
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}()

// sampleDatasetTemplate populates dir from one of the built-in samples in
// sampledata/<id>/: each table CSV becomes data/<name>.parquet plus a table
// node, and the canvas.json nodes are written with their positions and colors.
func sampleDatasetTemplate(dir, id string) error {
	sc, err := sampledata.ReadCanvas(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "sqg-sample-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	db, err := sql.Open("duckdb", "")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	actions := make([]workspace.CanvasAction, 0, len(sc.Tables)+len(sc.Nodes))
	for _, t := range sc.Tables {
		raw, err := sampledata.FS.ReadFile(id + "/" + t.File)
		if err != nil {
			return fmt.Errorf("reading %s/%s: %w", id, t.File, err)
		}
		csvPath := filepath.Join(tmpDir, t.File)
		if err := os.WriteFile(csvPath, raw, 0o600); err != nil {
			return err
		}
		cols, count, err := loadCSVTable(db, t.Name, csvPath)
		if err != nil {
			return err
		}
		parquetPath := filepath.Join(dir, "data", t.Name+".parquet")
		if _, err := db.Exec(fmt.Sprintf(
			`COPY %s TO %s (FORMAT PARQUET)`,
			ident(t.Name), literal(parquetPath),
		)); err != nil {
			return fmt.Errorf("writing %s: %w", parquetPath, err)
		}
		actions = append(actions, workspace.CanvasAction{
			Type:        "table",
			NodeID:      t.NodeID,
			Name:        t.Name,
			Columns:     cols,
			RowCount:    count,
			HasPosition: true,
			X:           t.X,
			Y:           t.Y,
		})
	}
	for _, n := range sc.Nodes {
		n.HasPosition = true
		actions = append(actions, n)
	}

	st, m, _, err := workspace.Read(dir)
	if err != nil {
		return err
	}
	nodes := workspace.NodesFromActions(actions)
	if style, ok := workspace.SampleLayouts[id]; ok {
		nodes = workspace.ApplySampleLayout(nodes, style)
	}
	st.Canvases[0].Nodes = nodes
	return workspace.Write(dir, st, workspace.WriteOptions{Name: m.Name})
}

// loadCSVTable loads csvPath into db as tableName using read_csv_auto,
// returning its inferred columns and row count.
func loadCSVTable(db *sql.DB, tableName, csvPath string) ([]workspace.CanvasColumn, int64, error) {
	if _, err := db.Exec(fmt.Sprintf(
		`CREATE TABLE %s AS SELECT * FROM read_csv_auto(%s, header=true)`,
		ident(tableName), literal(csvPath),
	)); err != nil {
		return nil, 0, fmt.Errorf("loading table %s: %w", tableName, err)
	}
	cols, err := tableColumns(db, tableName)
	if err != nil {
		return nil, 0, fmt.Errorf("reading schema for %s: %w", tableName, err)
	}
	var count int64
	if err := db.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %s`, ident(tableName))).Scan(&count); err != nil {
		return nil, 0, fmt.Errorf("counting rows for %s: %w", tableName, err)
	}
	return cols, count, nil
}

func tableColumns(db *sql.DB, tableName string) ([]workspace.CanvasColumn, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", literal(tableName)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []workspace.CanvasColumn
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull bool
		var dflt any
		var pk bool
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, workspace.CanvasColumn{Name: name, Type: typ})
	}
	return cols, rows.Err()
}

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
        run: curl -sSL https://github.com/immannino/sql.garden/releases/latest/download/sqlgarden-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin sqlgarden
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
