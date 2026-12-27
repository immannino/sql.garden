package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcboeker/go-duckdb"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"

	"sql.garden/internal/params"
	"sql.garden/internal/workspace"
)

// ── new ──────────────────────────────────────────────────────────────────────

func newCommand() *cli.Command {
	canvasFlag := &cli.StringFlag{Name: "canvas", Usage: "the canvas `folder` to add it to (default: the one you're in, else the workspace's active canvas)"}
	node := func(name, usage string, flags []cli.Flag, build func(*cli.Command, string) (workspace.Node, error)) *cli.Command {
		return &cli.Command{
			Name:      name,
			Usage:     usage,
			ArgsUsage: "<name>",
			Flags:     append([]cli.Flag{canvasFlag}, flags...),
			Action: func(_ context.Context, cmd *cli.Command) error {
				if cmd.NArg() != 1 {
					return exit(exitUsage, "usage: sqlgarden new %s <name>", name)
				}
				dir, err := workspaceDir(cmd, "")
				if err != nil {
					return err
				}
				canvas, err := targetCanvas(cmd, dir)
				if err != nil {
					return err
				}
				n, err := build(cmd, cmd.Args().First())
				if err != nil {
					return exit(exitUsage, "%v", err)
				}
				path, id, err := workspace.AddNode(dir, canvas, n)
				if err != nil {
					return exit(exitFailed, "%v", err)
				}
				rel, _ := filepath.Rel(dir, path)
				fmt.Fprintf(out(cmd), "created %s (id %s)\n", rel, id)
				return nil
			},
		}
	}
	return &cli.Command{
		Name:  "new",
		Usage: "Add a query, note, test, chart or canvas to the workspace",
		Description: "New nodes are files in the canvas's nodes/ folder. sql.garden places them on the canvas\n" +
			"(below the other nodes) the next time it reads the folder, within a second if it's open.",
		Commands: []*cli.Command{
			node("query", "Add a query node", []cli.Flag{
				&cli.StringFlag{Name: "sql", Usage: "the query", Value: "SELECT 1"},
				&cli.BoolFlag{Name: "view", Usage: "make it a view other queries can select from"},
			}, func(cmd *cli.Command, name string) (workspace.Node, error) {
				n := workspace.Node{"kind": "query", "name": name, "sql": cmd.String("sql")}
				if cmd.Bool("view") {
					n["isView"] = true
				}
				return n, nil
			}),
			node("note", "Add a Markdown note", []cli.Flag{
				&cli.StringFlag{Name: "text", Usage: "the note's Markdown"},
			}, func(cmd *cli.Command, name string) (workspace.Node, error) {
				text := cmd.String("text")
				if text == "" {
					text = "# " + name + "\n"
				}
				return workspace.Node{"kind": "markdown", "name": name, "content": text}, nil
			}),
			node("test", "Add a test node (run them with sqlgarden test)", []cli.Flag{
				&cli.StringFlag{Name: "sql", Usage: "the query to check", Required: true},
				&cli.StringFlag{Name: "assert", Usage: "no_rows, row_count or scalar_equals", Value: "no_rows"},
				&cli.StringFlag{Name: "operator", Usage: "==, >=, <=, > or < (row_count and scalar_equals)", Value: "=="},
				&cli.FloatFlag{Name: "expected", Usage: "the expected number (row_count and scalar_equals)"},
			}, func(cmd *cli.Command, name string) (workspace.Node, error) {
				mode := cmd.String("assert")
				if !slices.Contains([]string{"no_rows", "row_count", "scalar_equals"}, mode) {
					return nil, fmt.Errorf("--assert must be no_rows, row_count or scalar_equals")
				}
				op := cmd.String("operator")
				if !slices.Contains([]string{"==", ">=", "<=", ">", "<"}, op) {
					return nil, fmt.Errorf("--operator must be ==, >=, <=, > or <")
				}
				n := workspace.Node{"kind": "test", "name": name, "sql": cmd.String("sql"), "assertionMode": mode}
				if mode != "no_rows" {
					n["operator"], n["expectedValue"] = op, cmd.Float("expected")
				}
				return n, nil
			}),
			node("chart", "Add a chart of a query's results", []cli.Flag{
				&cli.StringFlag{Name: "source", Usage: "the query `name or id` to chart (every type but mermaid)"},
				&cli.StringFlag{Name: "type", Usage: "barY, lineY, areaY, dot, pie, table, …", Value: "barY"},
				&cli.StringFlag{Name: "x", Usage: "the x `column`"},
				&cli.StringFlag{Name: "y", Usage: "the y `column`"},
				&cli.StringFlag{Name: "color-column", Usage: "the `column` to colour by"},
				&cli.StringFlag{Name: "label-column", Usage: "the `column` to label points with"},
				&cli.StringSliceFlag{Name: "matrix", Usage: "a numeric `column` of a scatter-matrix; give two or more"},
				&cli.StringFlag{Name: "mermaid", Usage: "Mermaid `source` for a mermaid chart"},
				&cli.StringFlag{Name: "settings", Usage: "other display settings as `JSON`, such as conditions or table_columns"},
			}, func(cmd *cli.Command, name string) (workspace.Node, error) {
				typ := cmd.String("type")
				if !slices.Contains(workspace.ChartTypes, typ) {
					return nil, fmt.Errorf("--type must be one of %s", strings.Join(workspace.ChartTypes, ", "))
				}
				n := workspace.Node{"kind": "chart", "name": name, "chartType": typ}
				for flag, key := range map[string]string{"x": "xColumn", "y": "yColumn", "color-column": "colorColumn", "label-column": "labelColumn", "mermaid": "mermaidCode"} {
					if v := cmd.String(flag); v != "" {
						n[key] = v
					}
				}
				if m := cmd.StringSlice("matrix"); len(m) > 0 {
					if len(m) < 2 {
						return nil, fmt.Errorf("--matrix needs two or more columns")
					}
					n["matrixColumns"] = m
				}
				if raw := cmd.String("settings"); raw != "" {
					set, err := workspace.ParseChartSettings([]byte(raw), true)
					if err != nil {
						return nil, fmt.Errorf("--settings: %w", err)
					}
					set.Apply(n)
				}
				// A Mermaid chart is drawn from its own source.
				if typ == "mermaid" {
					if cmd.String("mermaid") == "" {
						return nil, fmt.Errorf("a mermaid chart needs --mermaid")
					}
					return n, nil
				}
				if cmd.String("source") == "" {
					return nil, fmt.Errorf("--source is required: the query to chart")
				}
				dir, _ := workspaceDir(cmd, "")
				st, m, _, err := workspace.Read(dir)
				if err != nil {
					return nil, err
				}
				canvas, err := targetCanvas(cmd, dir)
				if err != nil {
					return nil, err
				}
				// A chart only reads a query on its own canvas.
				here := st
				if i := slices.Index(m.Canvases, canvas); i >= 0 && i < len(st.Canvases) {
					here.Canvases = st.Canvases[i : i+1]
				}
				src, err := findQuery(here, cmd.String("source"), nil)
				if err != nil {
					if _, elsewhere := findQuery(st, cmd.String("source"), nil); elsewhere == nil {
						return nil, fmt.Errorf("%q is on another canvas than %s; add the chart there with --canvas", cmd.String("source"), canvas)
					}
					return nil, err
				}
				n["sourceId"] = src.id
				return n, nil
			}),
			{
				Name:      "canvas",
				Usage:     "Add a canvas (a tab in the app)",
				ArgsUsage: "<name>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() != 1 {
						return exit(exitUsage, "usage: sqlgarden new canvas <name>")
					}
					dir, err := workspaceDir(cmd, "")
					if err != nil {
						return err
					}
					folder, err := workspace.AddCanvas(dir, cmd.Args().First())
					if err != nil {
						return exit(exitFailed, "%v", err)
					}
					fmt.Fprintf(out(cmd), "created canvases/%s\n", folder)
					return nil
				},
			},
		},
	}
}

// targetCanvas picks the canvas folder for a new node: --canvas, else the
// canvas folder the current directory is in, else the active canvas.
func targetCanvas(cmd *cli.Command, dir string) (string, error) {
	_, m, _, err := workspace.Read(dir)
	if err != nil {
		return "", exit(exitBroken, "%v", err)
	}
	if c := cmd.String("canvas"); c != "" {
		if !slices.Contains(m.Canvases, c) {
			return "", exit(exitUsage, "no canvas folder %q (have: %s)", c, strings.Join(m.Canvases, ", "))
		}
		return c, nil
	}
	if wd, err := os.Getwd(); err == nil {
		absDir, _ := filepath.Abs(dir)
		if real, err := filepath.EvalSymlinks(absDir); err == nil {
			absDir = real
		}
		if real, err := filepath.EvalSymlinks(wd); err == nil {
			wd = real
		}
		if rel, err := filepath.Rel(filepath.Join(absDir, "canvases"), wd); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			if f := strings.Split(rel, string(filepath.Separator))[0]; slices.Contains(m.Canvases, f) {
				return f, nil
			}
		}
	}
	if m.Active != "" {
		return m.Active, nil
	}
	if len(m.Canvases) == 0 {
		return "", exit(exitBroken, "the workspace has no canvases")
	}
	return m.Canvases[0], nil
}

type queryRef struct {
	id, name, sql, connection string
	server                    bool // its SQL is sent to the server as written
}

func queryFiles(dir string) []workspace.QueryFile {
	files, _ := workspace.ReadQueries(dir) // Read reported any problems
	return files
}

// findQuery finds a query node by id, or by name ignoring case. With files,
// it looks in queries/ too, where a file's id is its path, with or without
// queries/ and .sql.
func findQuery(st workspace.State, ref string, files []workspace.QueryFile) (queryRef, error) {
	var byName []queryRef
	for _, f := range files {
		// What the file says, not what its card was last pointed at.
		q := queryRef{id: f.Path, name: f.Name, sql: f.SQL, server: f.Dialect == "postgres"}
		if q.server {
			q.connection = firstOr(strings.Join(f.Connections, ", "), "postgres")
		}
		if ref == f.Path || ref == strings.TrimSuffix(strings.TrimPrefix(f.Path, workspace.QueriesDir+"/"), ".sql") {
			return q, nil
		}
		if strings.EqualFold(q.name, ref) {
			byName = append(byName, q)
		}
	}
	for _, c := range st.Canvases {
		for _, n := range c.Nodes {
			// A file's card was already looked at, as its file.
			if n["kind"] != "query" || (files != nil && workspace.IsQueryPath(str(n["id"]))) {
				continue
			}
			on, _ := n["connection"].(map[string]any)
			server := str(on["catalog"]) != "" && str(on["schema"]) == ""
			q := queryRef{str(n["id"]), str(n["name"]), str(n["sql"]), connectionOf(n), server}
			if q.id == ref {
				return q, nil
			}
			if strings.EqualFold(q.name, ref) {
				byName = append(byName, q)
			}
		}
	}
	switch len(byName) {
	case 1:
		return byName[0], nil
	case 0:
		return queryRef{}, fmt.Errorf("no query named or with id %q", ref)
	}
	var ids []string
	for _, q := range byName {
		ids = append(ids, q.id)
	}
	return queryRef{}, fmt.Errorf("%d queries are named %q; use an id: %s", len(byName), ref, strings.Join(ids, ", "))
}

// connectionOf names the connection a card runs against, or "" for local
// tables. Anything set counts: a card must not fall back to a local table.
func connectionOf(n workspace.Node) string {
	v, ok := n["connection"]
	if !ok || v == nil {
		return ""
	}
	if c, ok := v.(map[string]any); ok {
		if name := strings.Trim(str(c["catalog"])+"."+str(c["schema"]), "."); name != "" {
			return name
		}
	}
	return fmt.Sprint(v)
}

func str(v any) string { s, _ := v.(string); return s }

// ── run ──────────────────────────────────────────────────────────────────────

func runCommand() *cli.Command {
	return &cli.Command{
		Name:      "run",
		Usage:     "Run a query node, or SQL with -e, against the workspace's tables or a Postgres server",
		ArgsUsage: "<query name or id>",
		// A value may hold commas: one --param is one variable.
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: "param", Aliases: []string{"p"}, Usage: "set a query variable, as `name=value` (repeatable)"},
			&cli.StringFlag{Name: "execute", Aliases: []string{"e"}, Usage: "run this `SQL` instead of a query node"},
			&cli.StringFlag{Name: "format", Aliases: []string{"f"}, Usage: "table, csv or json", Value: "table"},
			&cli.IntFlag{Name: "limit", Usage: "print at most this many rows (0: all; the table format defaults to 100)", Value: -1},
			&cli.StringFlag{Name: "on", Usage: "send the SQL to this saved Postgres `connection`, read-only"},
			appDirFlag,
		},
		Action: runAction,
	}
}

func runAction(ctx context.Context, cmd *cli.Command) error {
	sqlText := cmd.String("execute")
	if (sqlText == "") == (cmd.NArg() != 1) {
		return exit(exitUsage, "usage: sqlgarden run <query name or id>, or sqlgarden run -e 'SQL'")
	}
	format := cmd.String("format")
	if !slices.Contains([]string{"table", "csv", "json"}, format) {
		return exit(exitUsage, "--format must be table, csv or json")
	}
	limit := int(cmd.Int("limit"))
	if limit < 0 {
		limit = 0
		if format == "table" {
			limit = 100
		}
	}
	on := cmd.String("on")
	// SQL sent to a server needs no workspace.
	var dir string
	var st workspace.State
	if sqlText == "" || on == "" {
		var err error
		if dir, err = workspaceDir(cmd, ""); err != nil {
			return err
		}
		if st, _, _, err = workspace.Read(dir); err != nil {
			return exit(exitBroken, "%v", err)
		}
	}
	if sqlText == "" {
		q, err := findQuery(st, cmd.Args().First(), queryFiles(dir))
		if err != nil {
			return exit(exitUsage, "%v", err)
		}
		switch {
		case q.connection == "" && on != "":
			return exit(exitUsage, "%q runs on the workspace's own tables; leave out --on", q.name)
		case q.connection != "" && !q.server:
			return exit(exitFailed, "%q runs against the connection %s through DuckDB, which sqlgarden doesn't connect; run it in the app", q.name, q.connection)
		case q.connection != "" && on == "":
			return exit(exitFailed, "%q runs on a server (%s); choose one of your saved connections with --on", q.name, q.connection)
		}
		sqlText = q.sql
	}
	dialect := params.DuckDB
	if on != "" {
		dialect = params.Postgres
	}
	sqlText, err := bindArgs(sqlText, cmd.StringSlice("param"), dialect)
	if err != nil {
		return exit(exitUsage, "%v", err)
	}
	if on != "" {
		return runServer(ctx, cmd, on, sqlText, format, limit)
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return exit(exitBroken, "opening DuckDB: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, w := range loadWorkspace(db, dir, st) {
		fmt.Fprintln(errw(cmd), "warning:", w)
	}
	cols, rows, total, err := queryTable(db, sqlText, limit)
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	return printRows(out(cmd), errw(cmd), format, cols, rows, total)
}

// bindArgs fills in a query's variables from --param name=value.
func bindArgs(q string, args []string, dialect params.Dialect) (string, error) {
	declared := map[string]bool{}
	for _, p := range params.List(q) {
		declared[p.Name] = true
	}
	values := map[string]string{}
	for _, a := range args {
		name, value, ok := strings.Cut(a, "=")
		if !ok {
			return "", fmt.Errorf("--param takes name=value, not %q", a)
		}
		// 1 means $1, which is awkward to type in a shell.
		if !declared[name] && declared["$"+name] {
			name = "$" + name
		}
		if !declared[name] {
			return "", fmt.Errorf("the query has no variable %q", name)
		}
		values[name] = value
	}
	return params.Bind(q, values, dialect)
}

// queryTable runs q and returns its columns and up to limit rows (0: all),
// with the total row count.
func queryTable(db *sql.DB, q string, limit int) ([]string, [][]any, int, error) {
	rows, err := db.Query(q)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, 0, err
	}
	var out [][]any
	total := 0
	for rows.Next() {
		total++
		if limit > 0 && total > limit {
			continue
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, 0, err
		}
		out = append(out, vals)
	}
	return cols, out, total, rows.Err()
}

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return string(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case duckdb.Decimal:
		return x.String()
	case time.Time:
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 && x.Nanosecond() == 0 {
			return x.Format(time.DateOnly)
		}
		return x.Format(time.RFC3339Nano)
	}
	return fmt.Sprint(v)
}

// jsonValue makes a scanned value JSON-friendly.
func jsonValue(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case duckdb.Decimal:
		return x.Float64()
	case time.Time:
		return cell(x)
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return strconv.FormatFloat(f, 'g', -1, 64)
		}
		return x
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return strconv.FormatFloat(x, 'g', -1, 64)
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = jsonValue(x[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = jsonValue(val)
		}
		return out
	}
	return v
}

func printRows(w, ew io.Writer, format string, cols []string, rows [][]any, total int) error {
	switch format {
	case "csv":
		cw := csv.NewWriter(w)
		_ = cw.Write(cols)
		for _, r := range rows {
			rec := make([]string, len(r))
			for i, v := range r {
				rec[i] = cell(v)
				if v == nil {
					rec[i] = ""
				}
			}
			_ = cw.Write(rec)
		}
		cw.Flush()
	case "json":
		objs := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			o := make(map[string]any, len(cols))
			for i, c := range cols {
				o[c] = jsonValue(r[i])
			}
			objs = append(objs, o)
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		if err := enc.Encode(objs); err != nil {
			return exit(exitFailed, "%v", err)
		}
	default:
		widths := make([]int, len(cols))
		cells := make([][]string, len(rows))
		for i, c := range cols {
			widths[i] = utf8.RuneCountInString(c)
		}
		for ri, r := range rows {
			cells[ri] = make([]string, len(r))
			for i, v := range r {
				s := strings.ReplaceAll(cell(v), "\n", " ")
				if runes := []rune(s); len(runes) > 60 {
					s = string(runes[:57]) + "..."
				}
				cells[ri][i] = s
				widths[i] = max(widths[i], utf8.RuneCountInString(s))
			}
		}
		line := func(vals []string) {
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprintf("%-*s", widths[i], v)
			}
			fmt.Fprintln(w, strings.TrimRight(strings.Join(parts, "  "), " "))
		}
		line(cols)
		seps := make([]string, len(cols))
		for i := range cols {
			seps[i] = strings.Repeat("-", widths[i])
		}
		line(seps)
		for _, r := range cells {
			line(r)
		}
	}
	if total > len(rows) {
		fmt.Fprintf(ew, "showing %d of %d rows (--limit 0 prints all)\n", len(rows), total)
	}
	return nil
}

// ── info ─────────────────────────────────────────────────────────────────────

type infoCanvas struct {
	Folder string         `json:"folder"`
	Name   string         `json:"name"`
	Nodes  map[string]int `json:"nodes"`
}

type infoTable struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func infoCommand() *cli.Command {
	return &cli.Command{
		Name:      "info",
		Usage:     "Summarize the workspace: canvases, nodes, tables and connections",
		ArgsUsage: "[folder]",
		Flags:     []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print as JSON"}},
		Action: func(_ context.Context, cmd *cli.Command) error {
			arg, err := oneArg(cmd)
			if err != nil {
				return err
			}
			dir, err := workspaceDir(cmd, arg)
			if err != nil {
				return err
			}
			st, m, _, err := workspace.Read(dir)
			if err != nil {
				return exit(exitBroken, "%v", err)
			}
			abs, _ := filepath.Abs(dir)
			var canvases []infoCanvas
			for i, c := range st.Canvases {
				counts := map[string]int{}
				for _, n := range c.Nodes {
					k := str(n["kind"])
					if k == "markdown" {
						k = "note"
					}
					counts[k]++
				}
				canvases = append(canvases, infoCanvas{m.Canvases[i], c.Name, counts})
			}
			tables := dataTables(dir)
			conns := connectionAliases(dir)
			if cmd.Bool("json") {
				enc := json.NewEncoder(out(cmd))
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"name": m.Name, "path": abs, "format": workspace.FormatVersion,
					"canvases": canvases, "tables": tables, "connections": conns,
				})
			}
			w := out(cmd)
			fmt.Fprintf(w, "%s\n%s\n\n", m.Name, abs)
			fmt.Fprintln(w, "Canvases")
			for _, c := range canvases {
				fmt.Fprintf(w, "  %-20s %s\n", c.Name, countSummary(c.Nodes))
			}
			fmt.Fprintln(w, "\nTables (data/)")
			if len(tables) == 0 {
				fmt.Fprintln(w, "  none")
			}
			for _, t := range tables {
				fmt.Fprintf(w, "  %-20s %s\n", t.Name, humanBytes(t.Bytes))
			}
			fmt.Fprintln(w, "\nConnections (connections.yml)")
			if len(conns) == 0 {
				fmt.Fprintln(w, "  none")
			}
			for _, c := range conns {
				fmt.Fprintf(w, "  %s\n", c)
			}
			return nil
		},
	}
}

func countSummary(counts map[string]int) string {
	if len(counts) == 0 {
		return "empty"
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%d %s", counts[k], k)
	}
	return strings.Join(parts, ", ")
}

func dataTables(dir string) []infoTable {
	files, _ := filepath.Glob(filepath.Join(dir, "data", "*.parquet"))
	tables := []infoTable{}
	for _, f := range files {
		var size int64
		if fi, err := os.Stat(f); err == nil {
			size = fi.Size()
		}
		tables = append(tables, infoTable{strings.TrimSuffix(filepath.Base(f), ".parquet"), size})
	}
	return tables
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// connectionEntries reads connections.yml loosely (nil if absent).
func connectionEntries(dir string) []map[string]any {
	b, err := os.ReadFile(filepath.Join(dir, workspace.ConnectionsFile))
	if err != nil {
		return nil
	}
	var f struct {
		Connections []map[string]any `yaml:"connections"`
	}
	_ = yaml.Unmarshal(b, &f)
	return f.Connections
}

func connectionAliases(dir string) []string {
	out := []string{}
	for _, c := range connectionEntries(dir) {
		alias := str(c["alias"])
		if alias == "" {
			alias = workspace.Alias(str(c["name"]))
		}
		out = append(out, fmt.Sprintf("%s (%s)", alias, str(c["type"])))
	}
	return out
}

// ── audit ────────────────────────────────────────────────────────────────────

type finding struct {
	Level   string `json:"level"` // error | warning
	File    string `json:"file,omitempty"`
	Message string `json:"message"`
}

// Text that is almost certainly a secret (errors), and text that may be one
// (warnings: SQL often mentions password columns).
var (
	secretPatterns = []struct {
		re   *regexp.Regexp
		what string
	}{
		{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), "an AWS access key id"},
		{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), "a private key"},
		{regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^/\s:@'"]+:[^/\s@'"]+@`), "a URL with a password in it"},
		{regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{20,}|ghp_[A-Za-z0-9]{30,}|xox[bap]-[A-Za-z0-9-]{10,})`), "an API token"},
	}
	maybeSecret = regexp.MustCompile(`(?i)\b(password|passwd|secret|api[_-]?key|token)\s*[:=]\s*['"][^'"\s]{6,}['"]`)
	envRef      = regexp.MustCompile(`\{\s*env:\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}`)
)

const bigDataFile = 50 << 20

func auditCommand() *cli.Command {
	return &cli.Command{
		Name:      "audit",
		Usage:     "Look for secrets, missing environment variables, data problems and git hygiene; exits with 1 on errors",
		ArgsUsage: "[folder]",
		Flags:     []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print findings as JSON"}},
		Action: func(_ context.Context, cmd *cli.Command) error {
			arg, err := oneArg(cmd)
			if err != nil {
				return err
			}
			dir, err := workspaceDir(cmd, arg)
			if err != nil {
				return err
			}
			findings, err := audit(dir)
			if err != nil {
				return exit(exitBroken, "%v", err)
			}
			errs := 0
			for _, f := range findings {
				if f.Level == "error" {
					errs++
				}
			}
			if cmd.Bool("json") {
				enc := json.NewEncoder(out(cmd))
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]any{"errors": errs, "warnings": len(findings) - errs, "findings": findings})
			} else {
				for _, f := range findings {
					loc := ""
					if f.File != "" {
						loc = f.File + ": "
					}
					fmt.Fprintf(out(cmd), "%-7s %s%s\n", strings.ToUpper(f.Level), loc, f.Message)
				}
				fmt.Fprintf(out(cmd), "%d error(s), %d warning(s)\n", errs, len(findings)-errs)
			}
			if errs > 0 {
				return exit(exitFailed, "")
			}
			return nil
		},
	}
}

func audit(dir string) ([]finding, error) {
	var fs []finding
	add := func(level, file, format string, a ...any) {
		fs = append(fs, finding{level, file, fmt.Sprintf(format, a...)})
	}

	// Everything lint reports.
	probs, err := workspace.Validate(dir)
	if err != nil {
		return nil, err
	}
	for _, p := range probs {
		level := "warning"
		if p.Severity == workspace.Error {
			level = "error"
		}
		add(level, p.Path, "%s", p.Message)
	}

	// Secrets in any shared file.
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			if rel == ".garden" || rel == "data" || rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if fi, err := d.Info(); err != nil || fi.Size() > 1<<20 {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		text := string(b)
		for _, p := range secretPatterns {
			if p.re.MatchString(text) {
				add("error", rel, "contains what looks like %s; keep secrets out of the folder", p.what)
			}
		}
		if m := maybeSecret.FindString(text); m != "" {
			add("warning", rel, "may contain a secret (%s…)", m[:min(len(m), 12)])
		}
		return nil
	})

	// Environment variables connections.yml refers to.
	if b, err := os.ReadFile(filepath.Join(dir, workspace.ConnectionsFile)); err == nil {
		seen := map[string]bool{}
		for _, m := range envRef.FindAllStringSubmatch(string(b), -1) {
			if name := m[1]; !seen[name] {
				seen[name] = true
				if _, ok := os.LookupEnv(name); !ok {
					add("warning", workspace.ConnectionsFile, "$%s isn't set in this shell (an environment in the app can set it: sqlgarden env)", name)
				}
			}
		}
	}

	// Tables: nodes without data, data without nodes, big files in git.
	st, _, _, err := workspace.Read(dir)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, t := range dataTables(dir) {
		have[t.Name] = true
	}
	for _, c := range st.Canvases {
		for _, n := range c.Nodes {
			if k := str(n["kind"]); k == "table" || k == "data" {
				name := str(n["name"])
				if name != "" && !have[name] {
					add("warning", "", "table %q has no data/%s.parquet: queries and tests that use it will fail", name, name)
				}
			}
		}
	}
	gitignore, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	ignored := func(entry string) bool {
		for _, l := range strings.Split(string(gitignore), "\n") {
			if l = strings.TrimSpace(l); l == entry || l == "/"+entry {
				return true
			}
		}
		return false
	}
	dataIgnored := ignored("data/") || ignored("data")
	for _, t := range dataTables(dir) {
		if !dataIgnored && t.Bytes > bigDataFile {
			add("warning", "data/"+t.Name+".parquet", "is %s and will be committed to git (data/ isn't in .gitignore)", humanBytes(t.Bytes))
		}
	}
	if !ignored(".garden/") && !ignored(".garden") {
		add("warning", ".gitignore", ".garden/ (local cache and history) isn't ignored")
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Level == "error" && fs[j].Level != "error" })
	return fs, nil
}
