// Command sqlgarden works with sql.garden workspace folders without the
// app: create them, lint them, run their test nodes, and import the app's
// saved state into a folder. The command tree is in cli.go.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	_ "github.com/marcboeker/go-duckdb"
	"github.com/urfave/cli/v3"
	_ "modernc.org/sqlite"

	"sql.garden/internal/params"
	"sql.garden/internal/pg"
	"sql.garden/internal/workspace"
)

func lintAction(_ context.Context, cmd *cli.Command) error {
	arg, err := oneArg(cmd)
	if err != nil {
		return err
	}
	dir, err := workspaceDir(cmd, arg)
	if err != nil {
		return err
	}
	probs, err := workspace.Validate(dir)
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	stdout := out(cmd)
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
		fmt.Fprintf(stdout, "%s: %d error(s), %d warning(s)\n", dir, errs, warns)
		return exit(exitFailed, "")
	}
	fmt.Fprintf(stdout, "%s: valid (%d warning(s))\n", dir, warns)
	return nil
}

// ── test ─────────────────────────────────────────────────────────────────────

type testResult struct {
	Canvas string `json:"canvas"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // pass | fail | error
	Detail string `json:"detail,omitempty"`
}

func testAction(ctx context.Context, cmd *cli.Command) error {
	arg, err := oneArg(cmd)
	if err != nil {
		return err
	}
	dir, err := workspaceDir(cmd, arg)
	if err != nil {
		return err
	}
	stdout, stderr := out(cmd), errw(cmd)
	only := cmd.String("canvas")
	asJSON := cmd.Bool("json")
	st, m, probs, err := workspace.Read(dir)
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	for _, p := range probs {
		fmt.Fprintln(stderr, p)
	}
	if only != "" && !contains(m.Canvases, only) {
		return exit(exitUsage, "no canvas folder %q (have: %s)", only, strings.Join(m.Canvases, ", "))
	}

	// With --on, tests set to run on a Postgres server go to that one saved
	// connection. One can't stand in for several.
	var server *pgx.Conn
	if on := cmd.String("on"); on != "" {
		var named []string
		for ci, c := range st.Canvases {
			if only != "" && m.Canvases[ci] != only {
				continue
			}
			for _, n := range c.Nodes {
				if name, ok := serverOf(n); ok && n["kind"] == "test" && !slices.Contains(named, name) {
					named = append(named, name)
				}
			}
		}
		if len(named) > 1 {
			slices.Sort(named)
			return exit(exitUsage, "the tests name several connections (%s) and --on is one database; run them a canvas at a time with --canvas", strings.Join(named, ", "))
		}
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		var closeServer func()
		if server, closeServer, err = connectServer(ctx, cmd, on); err != nil {
			return err
		}
		defer closeServer()
		if len(named) == 0 {
			fmt.Fprintln(stderr, "warning: no test is set to run on a server, so --on isn't used")
		}
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		return exit(exitBroken, "opening DuckDB: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // views must be visible to every query: one connection
	for _, w := range loadWorkspace(db, dir, st) {
		fmt.Fprintln(stderr, "warning:", w)
	}

	results := []testResult{}
	for ci, c := range st.Canvases {
		folder := m.Canvases[ci]
		if only != "" && folder != only {
			continue
		}
		for _, n := range c.Nodes {
			if n["kind"] != "test" {
				continue
			}
			if _, ok := serverOf(n); ok && server != nil {
				results = append(results, runTest(folder, n, params.Postgres, serverRows(ctx, server)))
				continue
			}
			results = append(results, localTest(db, folder, n))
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
	// A file that didn't load may hold a test, or a view that one reads, so
	// the run can't pass without it.
	broken := []workspace.Problem{}
	for _, p := range probs {
		if p.Severity == workspace.Error && inScope(p.Path, only) {
			broken = append(broken, p)
		}
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(map[string]any{"passed": passed, "failed": failed, "results": results, "errors": broken}); err != nil {
			return exit(exitFailed, "%v", err)
		}
	} else {
		for _, r := range results {
			line := fmt.Sprintf("%-5s %s / %s", strings.ToUpper(r.Status), r.Canvas, r.Name)
			if r.Detail != "" {
				line += "  (" + r.Detail + ")"
			}
			fmt.Fprintln(stdout, line)
		}
		fmt.Fprintf(stdout, "%d test(s): %d passed, %d failed\n", len(results), passed, failed)
		if len(broken) > 0 {
			fmt.Fprintf(stdout, "%d workspace error(s), listed above: run `sqlgarden lint`\n", len(broken))
		}
	}
	if failed > 0 || len(broken) > 0 {
		return exit(exitFailed, "")
	}
	return nil
}

// inScope reports whether a problem's file matters to a run of one canvas
// folder ("" runs them all).
func inScope(path, canvas string) bool {
	path = filepath.ToSlash(path)
	return canvas == "" || !strings.HasPrefix(path, "canvases/") || strings.HasPrefix(path, "canvases/"+canvas+"/")
}

// loadWorkspace makes the workspace's tables and views queryable, like the
// app after a restore: every saved table in data/*.parquet (whether or not a
// canvas shows it), then every query marked as a view.
func loadWorkspace(db *sql.DB, dir string, st workspace.State) []string {
	var warns []string
	loaded := map[string]bool{}
	dataDir := filepath.Join(dir, "data")
	entries, err := os.ReadDir(dataDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		warns = append(warns, fmt.Sprintf("reading data/: %v", err))
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".parquet") {
			continue
		}
		path := filepath.Join(dataDir, entry.Name())
		name := strings.TrimSuffix(entry.Name(), ".parquet")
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
			q, err := params.Bind(v.sql, nil, params.DuckDB)
			if err == nil {
				_, err = db.Exec(fmt.Sprintf(`CREATE OR REPLACE VIEW %s AS %s`, ident(v.name), q))
			}
			if err != nil {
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

// serverOf names the Postgres server a node is set to run on, if it is: a
// connection with no schema.
func serverOf(n workspace.Node) (string, bool) {
	c, _ := n["connection"].(map[string]any)
	name := str(c["catalog"])
	return name, name != "" && str(c["schema"]) == ""
}

// serverRows runs a test's SQL on the server. Only the first row is kept:
// that and the number of rows are all an assertion reads.
func serverRows(ctx context.Context, conn *pgx.Conn) func(string) ([][]any, error) {
	return func(q string) ([][]any, error) {
		var rows [][]any
		_, _, err := readServer(ctx, conn, q, func(vals []any) bool {
			var first []any
			if len(rows) == 0 {
				for _, v := range vals {
					first = append(first, pg.Value(v))
				}
			}
			rows = append(rows, first)
			return true
		})
		return rows, err
	}
}

func localTest(db *sql.DB, canvas string, n workspace.Node) testResult {
	if on := connectionOf(n); on != "" {
		why := "runs against the connection " + on + ", which sqlgarden doesn't connect; run it in the app"
		if _, ok := serverOf(n); ok {
			why = "runs on a server (" + on + "); choose one of your saved connections with --on"
		}
		r := testResult{Canvas: canvas, Status: "error", Detail: why}
		r.ID, _ = n["id"].(string)
		r.Name, _ = n["name"].(string)
		return r
	}
	return runTest(canvas, n, params.DuckDB, func(q string) ([][]any, error) { return queryRows(db, q) })
}

func runTest(canvas string, n workspace.Node, dialect params.Dialect, query func(string) ([][]any, error)) testResult {
	r := testResult{Canvas: canvas}
	r.ID, _ = n["id"].(string)
	r.Name, _ = n["name"].(string)
	q, _ := n["sql"].(string)
	if strings.TrimSpace(q) == "" {
		r.Status, r.Detail = "error", "no SQL configured"
		return r
	}
	q, err := params.Bind(q, nil, dialect) // variables take their defaults
	if err != nil {
		r.Status, r.Detail = "error", err.Error()
		return r
	}
	rows, err := query(q)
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

func importAction(_ context.Context, cmd *cli.Command) error {
	if cmd.NArg() < 1 || cmd.NArg() > 2 {
		return exit(exitUsage, "usage: sqlgarden import <state.db> [folder]")
	}
	stdout, stderr := out(cmd), errw(cmd)
	src := cmd.Args().Get(0)
	dir := targetDir(cmd, cmd.Args().Get(1))
	if _, err := os.Stat(filepath.Join(dir, "garden.yml")); err == nil && !cmd.Bool("force") {
		return exit(exitUsage, "%s is already a workspace; pass --force to write into it", dir)
	}

	st, tables, conns, err := readStateDB(src)
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	if err := workspace.Write(dir, st, workspace.WriteOptions{Name: cmd.String("name")}); err != nil {
		return exit(exitBroken, "writing %s: %v", dir, err)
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
	return nil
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
	// Escaped, so a "?" or "#" in the path stays part of it.
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/"), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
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

func initAction(_ context.Context, cmd *cli.Command) error {
	arg, err := oneArg(cmd)
	if err != nil {
		return err
	}
	tmpl, ok := templates[cmd.String("template")]
	if !ok {
		return exit(exitUsage, "--template must be %s", templateNames)
	}
	abs, err := filepath.Abs(targetDir(cmd, arg))
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	_, statErr := os.Stat(abs)
	fresh := os.IsNotExist(statErr) // init creates the folder
	if err := workspace.Init(abs, cmd.String("name")); err != nil {
		return exit(exitUsage, "%v", err)
	}
	if err := tmpl(abs); err != nil {
		if fresh {
			os.RemoveAll(abs) // don't leave half a workspace behind
		}
		return exit(exitFailed, "applying the %s template: %v", cmd.String("template"), err)
	}
	fmt.Fprintf(out(cmd), "created a workspace in %s\n", abs)
	if cmd.Bool("open") {
		return openInApp(cmd, abs)
	}
	fmt.Fprintln(out(cmd), "open it in sql.garden with: sqlgarden open "+shellQuote(abs))
	return nil
}

// shellQuote quotes p for a POSIX shell when it needs it.
func shellQuote(p string) string {
	if p != "" && !strings.ContainsAny(p, " \t'\"$`\\!*?[]{}()<>|&;#~") {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// targetDir is where a command that creates a workspace writes: the folder
// given, else --workspace, else the current folder.
func targetDir(cmd *cli.Command, arg string) string {
	if arg != "" {
		return arg
	}
	if w := cmd.String("workspace"); w != "" {
		return w
	}
	return "."
}
