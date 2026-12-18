// Command sqlgarden works with sql.garden workspace folders (RFC 0001)
// without the app: validate them, run their test nodes, and import the
// app's saved state into a folder.
//
//	sqlgarden validate <workspace>
//	sqlgarden check    <workspace> [--canvas <folder>] [--json]
//	sqlgarden import   <state.db> <workspace> [--name <name>] [--force]
package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/marcboeker/go-duckdb"
	_ "modernc.org/sqlite"

	"sql.garden/internal/workspace"
)

const usage = `sqlgarden: work with sql.garden workspace folders

Usage:
  sqlgarden init [<folder>] [--name <name>]
      Make the folder (default: the current one) an empty workspace,
      creating it if needed. Files already there are left alone.

  sqlgarden validate <workspace>
      Check the folder: file format, references between nodes, test
      settings, and that connections.yml holds no plain-text secrets.
      Exit 0 if valid, 1 if there are errors.

  sqlgarden check <workspace> [--canvas <folder>] [--json]
      Run every test node against the workspace's saved tables
      (data/*.parquet) and views. Exit 0 if all pass, 1 if any fail.

  sqlgarden import <state.db> <workspace> [--name <name>] [--force]
      Write the desktop app's saved canvases, table data and the
      connections its queries use (to connections.yml, without secrets)
      (~/Library/Application Support/sql.garden/state.db on macOS)
      into a workspace folder. The state.db is only read.

  sqlgarden version
      Print the version.
`

// version is set at release build time (-ldflags "-X main.version=v1.2.3").
var version = "dev"

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // validation errors, or tests failed
	exitUsage  = 2
	exitBroken = 3 // the workspace couldn't be read at all
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return exitOK
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "sqlgarden %s (workspace format %d)\n", version, workspace.FormatVersion)
		return exitOK
	case "init":
		return cmdInit(args[1:], stdout, stderr)
	case "validate":
		return cmdValidate(args[1:], stdout, stderr)
	case "check":
		return cmdCheck(args[1:], stdout, stderr)
	case "import":
		return cmdImport(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "sqlgarden: unknown command %q\n\n%s", args[0], usage)
	return exitUsage
}

// parse splits positional arguments from flags, wherever the flags appear.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	return pos, nil
}

func cmdValidate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		fmt.Fprintln(stderr, "usage: sqlgarden validate <workspace>")
		return exitUsage
	}
	probs, err := workspace.Validate(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "sqlgarden: %v\n", err)
		return exitBroken
	}
	errs, warns := 0, 0
	for _, p := range probs {
		fmt.Fprintln(stdout, p)
		if p.Severity == workspace.Error {
			errs++
		} else {
			warns++
		}
	}
	if errs > 0 {
		fmt.Fprintf(stdout, "%s: %d error(s), %d warning(s)\n", pos[0], errs, warns)
		return exitFailed
	}
	fmt.Fprintf(stdout, "%s: valid (%d warning(s))\n", pos[0], warns)
	return exitOK
}

// ── check ────────────────────────────────────────────────────────────────────

type testResult struct {
	Canvas string `json:"canvas"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // pass | fail | error
	Detail string `json:"detail,omitempty"`
}

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	only := fs.String("canvas", "", "only run tests on this canvas folder")
	asJSON := fs.Bool("json", false, "print results as JSON")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		fmt.Fprintln(stderr, "usage: sqlgarden check <workspace> [--canvas <folder>] [--json]")
		return exitUsage
	}
	dir := pos[0]
	st, m, probs, err := workspace.Read(dir)
	if err != nil {
		fmt.Fprintf(stderr, "sqlgarden: %v\n", err)
		return exitBroken
	}
	for _, p := range probs {
		fmt.Fprintln(stderr, p)
	}
	if *only != "" && !contains(m.Canvases, *only) {
		fmt.Fprintf(stderr, "sqlgarden: no canvas folder %q (have: %s)\n", *only, strings.Join(m.Canvases, ", "))
		return exitUsage
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		fmt.Fprintf(stderr, "sqlgarden: opening DuckDB: %v\n", err)
		return exitBroken
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // views must be visible to every query: one connection
	for _, w := range loadWorkspace(db, dir, st) {
		fmt.Fprintln(stderr, "warning:", w)
	}

	var results []testResult
	for ci, c := range st.Canvases {
		folder := m.Canvases[ci]
		if *only != "" && folder != *only {
			continue
		}
		for _, n := range c.Nodes {
			if n["kind"] != "test" {
				continue
			}
			results = append(results, runTest(db, folder, n))
		}
	}

	passed, failed := 0, 0
	for _, r := range results {
		if r.Status == "pass" {
			passed++
		} else {
			failed++
		}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"passed": passed, "failed": failed, "results": results})
	} else {
		for _, r := range results {
			line := fmt.Sprintf("%-5s %s / %s", strings.ToUpper(r.Status), r.Canvas, r.Name)
			if r.Detail != "" {
				line += "  (" + r.Detail + ")"
			}
			fmt.Fprintln(stdout, line)
		}
		fmt.Fprintf(stdout, "%d test(s): %d passed, %d failed\n", len(results), passed, failed)
	}
	if failed > 0 {
		return exitFailed
	}
	return exitOK
}

// loadWorkspace makes the workspace's tables and views queryable, like the
// app after a restore: every saved table in data/*.parquet (whether or not a
// canvas shows it), then every query marked as a view.
func loadWorkspace(db *sql.DB, dir string, st workspace.State) []string {
	var warns []string
	loaded := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(dir, "data", "*.parquet"))
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".parquet")
		q := fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS SELECT * FROM read_parquet(%s)`, ident(name), literal(path))
		if _, err := db.Exec(q); err != nil {
			warns = append(warns, fmt.Sprintf("table %q: %v", name, err))
			continue
		}
		loaded[name] = true
	}
	for _, c := range st.Canvases {
		for _, n := range c.Nodes {
			kind, _ := n["kind"].(string)
			name, _ := n["name"].(string)
			if (kind == "table" || kind == "data") && name != "" && !loaded[name] {
				warns = append(warns, fmt.Sprintf("table %q: no data/%s.parquet; tests that use it will error", name, name))
			}
		}
	}

	// Views can depend on each other: retry until no more succeed.
	type view struct{ name, sql string }
	var pending []view
	for _, c := range st.Canvases {
		for _, n := range c.Nodes {
			if n["kind"] == "query" && n["isView"] == true {
				name, _ := n["name"].(string)
				q, _ := n["sql"].(string)
				if name != "" && strings.TrimSpace(q) != "" {
					pending = append(pending, view{name, strings.TrimRight(strings.TrimSpace(q), ";")})
				}
			}
		}
	}
	for len(pending) > 0 {
		var next []view
		var lastErr = map[string]error{}
		for _, v := range pending {
			if _, err := db.Exec(fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS %s`, ident(v.name), v.sql)); err != nil {
				next = append(next, v)
				lastErr[v.name] = err
			}
		}
		if len(next) == len(pending) {
			for _, v := range next {
				warns = append(warns, fmt.Sprintf("view %q: %v", v.name, lastErr[v.name]))
			}
			break
		}
		pending = next
	}
	return warns
}

func runTest(db *sql.DB, canvas string, n workspace.Node) testResult {
	r := testResult{Canvas: canvas}
	r.ID, _ = n["id"].(string)
	r.Name, _ = n["name"].(string)
	q, _ := n["sql"].(string)
	if strings.TrimSpace(q) == "" {
		r.Status, r.Detail = "error", "no SQL configured"
		return r
	}
	rows, err := queryRows(db, q)
	if err != nil {
		r.Status, r.Detail = "error", err.Error()
		return r
	}
	spec := workspace.TestSpecOf(n)
	if spec.Passes(rows) {
		r.Status = "pass"
		return r
	}
	r.Status = "fail"
	switch spec.Mode {
	case "no_rows":
		r.Detail = fmt.Sprintf("returned %d row(s), expected none", len(rows))
	case "row_count":
		r.Detail = fmt.Sprintf("%d row(s), expected %s %s", len(rows), spec.Operator, number(spec.Expected))
	case "scalar_equals":
		if len(rows) == 0 || len(rows[0]) == 0 {
			r.Detail = "no rows, expected a value"
		} else {
			r.Detail = fmt.Sprintf("first cell %v, expected %s %s", rows[0][0], spec.Operator, number(spec.Expected))
		}
	default:
		r.Detail = fmt.Sprintf("unknown assertion %q", spec.Mode)
	}
	return r
}

func queryRows(db *sql.DB, q string) ([][]any, error) {
	rows, err := db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

// ── import ───────────────────────────────────────────────────────────────────

func cmdImport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("name", "", "workspace name (default: the folder name)")
	force := fs.Bool("force", false, "write into a folder that is already a workspace")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 2 {
		fmt.Fprintln(stderr, "usage: sqlgarden import <state.db> <workspace> [--name <name>] [--force]")
		return exitUsage
	}
	src, dir := pos[0], pos[1]
	if _, err := os.Stat(filepath.Join(dir, "garden.yml")); err == nil && !*force {
		fmt.Fprintf(stderr, "sqlgarden: %s is already a workspace; pass --force to write into it\n", dir)
		return exitUsage
	}

	st, tables, conns, err := readStateDB(src)
	if err != nil {
		fmt.Fprintf(stderr, "sqlgarden: %v\n", err)
		return exitBroken
	}
	if err := workspace.Write(dir, st, workspace.WriteOptions{Name: *name}); err != nil {
		fmt.Fprintf(stderr, "sqlgarden: writing %s: %v\n", dir, err)
		return exitBroken
	}

	copied := 0
	for table, path := range tables {
		if strings.ContainsAny(table, `/\`) || table == "" || strings.HasPrefix(table, ".") {
			fmt.Fprintf(stderr, "warning: table %q: name can't be a file name; data not copied\n", table)
			continue
		}
		if err := copyFile(path, filepath.Join(dir, "data", table+".parquet")); err != nil {
			fmt.Fprintf(stderr, "warning: table %q: %v\n", table, err)
			continue
		}
		copied++
	}
	text := workspace.StateText(st)
	var used []workspace.SavedConnection
	for _, c := range conns {
		if c.UsedBy(text) {
			used = append(used, c)
		}
	}
	listed, err := workspace.AddConnections(dir, used)
	if err != nil {
		fmt.Fprintf(stderr, "warning: %s: %v\n", workspace.ConnectionsFile, err)
	}
	nodes := 0
	for _, c := range st.Canvases {
		nodes += len(c.Nodes)
	}
	fmt.Fprintf(stdout, "imported %d canvas(es), %d node(s), %d table(s) and %d connection(s) into %s\n", len(st.Canvases), nodes, copied, len(listed), dir)
	return exitOK
}

// readStateDB reads the app's saved canvases, table snapshot paths and saved
// connections, opening the database read-only. A connection string kept in
// the credential store isn't read: the connection refers to it instead.
func readStateDB(path string) (workspace.State, map[string]string, []workspace.SavedConnection, error) {
	if _, err := os.Stat(path); err != nil {
		return workspace.State{}, nil, nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return workspace.State{}, nil, nil, err
	}
	db, err := sql.Open("sqlite", "file:"+abs+"?mode=ro")
	if err != nil {
		return workspace.State{}, nil, nil, err
	}
	defer db.Close()

	var js string
	if err := db.QueryRow(`SELECT nodes_json FROM canvas_state WHERE key = 'v1'`).Scan(&js); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return workspace.State{}, nil, nil, fmt.Errorf("%s has no saved canvases", path)
		}
		return workspace.State{}, nil, nil, fmt.Errorf("%s: reading canvases: %w", path, err)
	}
	var st workspace.State
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		return workspace.State{}, nil, nil, fmt.Errorf("%s: canvas JSON: %w", path, err)
	}
	if st.Version != 2 {
		return workspace.State{}, nil, nil, fmt.Errorf("%s: canvas state version %d isn't supported (expected 2); open it in the app once to upgrade", path, st.Version)
	}

	tables := map[string]string{}
	rows, err := db.Query(`SELECT table_name, parquet_path FROM table_data`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t, p string
			if rows.Scan(&t, &p) == nil {
				tables[t] = p
			}
		}
	}
	return st, tables, readConnections(db), nil
}

func readConnections(db *sql.DB) []workspace.SavedConnection {
	q := `SELECT id, name, type, COALESCE(dsn, ''), dsn_in_keyring, read_only FROM saved_connections`
	rows, err := db.Query(q)
	if err != nil { // older state.db, from before the credential store
		rows, err = db.Query(`SELECT id, name, type, COALESCE(dsn, ''), 0, read_only FROM saved_connections`)
		if err != nil {
			return nil
		}
	}
	defer rows.Close()
	var out []workspace.SavedConnection
	for rows.Next() {
		var c workspace.SavedConnection
		var inKeyring, readOnly int
		if rows.Scan(&c.ID, &c.Name, &c.Type, &c.DSN, &inKeyring, &readOnly) != nil {
			continue
		}
		c.ReadOnly = readOnly != 0
		if inKeyring != 0 {
			c.DSN = ""
			c.DSNKeychain = "sql.garden/connection:" + c.ID // the app's credential-store entry
		}
		out = append(out, c)
	}
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func number(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func ident(s string) string   { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func literal(s string) string { return `'` + strings.ReplaceAll(s, `'`, `''`) + `'` }

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("name", "", "workspace name (default: the folder name)")
	pos, err := parse(fs, args)
	if err != nil || len(pos) > 1 {
		fmt.Fprintln(stderr, "usage: sqlgarden init [<folder>] [--name <name>]")
		return exitUsage
	}
	dir := "."
	if len(pos) == 1 {
		dir = pos[0]
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintf(stderr, "sqlgarden: %v\n", err)
		return exitBroken
	}
	if err := workspace.Init(abs, *name); err != nil {
		fmt.Fprintf(stderr, "sqlgarden: %v\n", err)
		return exitUsage
	}
	fmt.Fprintf(stdout, "created a workspace in %s\nopen it in sql.garden with File → Open Workspace Folder\n", abs)
	return exitOK
}
