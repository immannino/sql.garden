package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"sql.garden/internal/template"
	"sql.garden/internal/workspace"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A template is someone else's canvas, so it opens in its own window on a
// DuckDB engine that can't reach files or the network (see lockEngine). Its
// data is loaded before the lock, its canvas lives in memory, and nothing it
// does is written to the app's storage.

// templateStore holds an open template's canvas in memory.
type templateStore struct {
	dir    string
	title  string
	author string
	tables []templateTable

	mu     sync.Mutex
	canvas string
}

type templateTable struct{ name, csv string }

func (s *templateStore) Folder() string { return "" }

func (s *templateStore) SaveCanvasState(js string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canvas = js
	return nil
}

func (s *templateStore) LoadCanvasState() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.canvas, nil
}

// No table is ever saved: a locked engine can't write files.
func (s *templateStore) ParquetPath(string) string              { return "" }
func (s *templateStore) RecordTableData(string, string) error   { return nil }
func (s *templateStore) TableDataPath(string) (string, error)   { return "", nil }
func (s *templateStore) ListTableData() ([]savedTable, error)   { return nil, nil }
func (s *templateStore) RemoveTableData(string) (string, error) { return "", nil }

func (s *templateStore) tableNames() []string {
	out := make([]string, len(s.tables))
	for i, t := range s.tables {
		out[i] = t.name
	}
	return out
}

// errTemplateLocked is why a locked session refuses to fetch or connect.
var errTemplateLocked = errors.New("this is a template, so file and network access is off; save it as a workspace folder first")

// locked reports whether the call's session is a template. DuckDB enforces
// the lock itself; this is for the things Go does before DuckDB is involved.
func (a *App) locked(ctx context.Context) bool {
	_, ok := a.sess(ctx).store.(*templateStore)
	return ok
}

// lockEngine turns off a DuckDB engine's access to files, the network and
// extensions, for good: the settings can't be changed back.
func lockEngine(ctx context.Context, db *sql.DB) error {
	for _, q := range []string{
		`SET autoinstall_known_extensions=false`,
		`SET autoload_known_extensions=false`,
		`SET enable_external_access=false`,
		`SET lock_configuration=true`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("locking the database (%s): %w", q, err)
		}
	}
	return nil
}

// loadTemplate reads the template in dir and returns a locked session for it.
func loadTemplate(ctx context.Context, dir string) (*session, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// The format only: the SQL runs once the template is open and locked.
	res, err := template.Check(abs, nil)
	if err != nil {
		return nil, err
	}
	if !res.Valid() {
		var b strings.Builder
		for i, p := range res.Problems {
			if i == 5 {
				fmt.Fprintf(&b, "\n…and %d more. Run sqlgarden template check to see them all.", len(res.Problems)-i)
				break
			}
			fmt.Fprintf(&b, "\n%s", p)
		}
		return nil, fmt.Errorf("%s isn't a valid template:%s", dir, b.String())
	}
	if len(res.Manifest.WebData) > 0 {
		return nil, errors.New("this template downloads data from the web, which the app can't do yet")
	}

	st := &templateStore{dir: abs, title: res.Manifest.Title, author: res.Manifest.Author}
	for _, t := range res.Canvas.Tables {
		st.tables = append(st.tables, templateTable{name: t.Name, csv: filepath.Join(abs, t.File)})
	}
	s, err := newSession(st)
	if err != nil {
		return nil, err
	}
	actions, err := loadTemplateTables(ctx, s.duck, st.tables)
	if err == nil {
		err = lockEngine(ctx, s.duck)
	}
	if err != nil {
		s.close()
		return nil, err
	}
	for i, t := range res.Canvas.Tables {
		actions[i].NodeID, actions[i].X, actions[i].Y = t.NodeID, t.X, t.Y
	}
	for _, n := range res.Canvas.Nodes {
		n.HasPosition = true
		actions = append(actions, n)
	}
	manual := arrangeActions(actions, res.Canvas.Order)
	b, err := json.Marshal(workspace.State{
		Version:        2,
		ActiveCanvasID: "main",
		Canvases:       []workspace.Canvas{{ID: "main", Name: st.title, ManualOrder: manual, Views: res.Canvas.Views, Nodes: workspace.NodesFromActions(actions)}},
		Explore:        res.Canvas.Explore,
	})
	if err != nil {
		s.close()
		return nil, err
	}
	st.canvas = string(b)
	return s, nil
}

// arrangeActions sorts cards into a template's sidebar order, with any card it
// doesn't list after the others. It reports whether there was an order.
func arrangeActions(actions []workspace.CanvasAction, order []string) bool {
	if len(order) == 0 {
		return false
	}
	at := map[string]int{}
	for i, id := range order {
		at[id] = i
	}
	rank := func(a workspace.CanvasAction) int {
		if i, ok := at[a.NodeID]; ok {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(actions, func(a, b workspace.CanvasAction) int { return rank(a) - rank(b) })
	return true
}

// loadTemplateTables loads each CSV and returns a table action for it.
func loadTemplateTables(ctx context.Context, db *sql.DB, tables []templateTable) ([]workspace.CanvasAction, error) {
	var out []workspace.CanvasAction
	for _, t := range tables {
		name := escapeDoubleQuote(t.name)
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE TABLE "%s" AS SELECT * FROM read_csv_auto('%s', header=true)`,
			name, escapeSingleQuote(t.csv))); err != nil {
			return nil, fmt.Errorf("loading table %q: %w", t.name, err)
		}
		act := workspace.CanvasAction{Type: "table", Name: t.name, HasPosition: true}
		rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT column_name, column_type FROM (DESCRIBE "%s")`, name))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var c workspace.CanvasColumn
			if err := rows.Scan(&c.Name, &c.Type); err != nil {
				rows.Close()
				return nil, err
			}
			act.Columns = append(act.Columns, c)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
		if err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s"`, name)).Scan(&act.RowCount); err != nil {
			return nil, err
		}
		out = append(out, act)
	}
	return out, nil
}

// menuOpenTemplate (File → Open Template Folder) opens a template in a new
// window, leaving the current one as it is.
func (a *App) menuOpenTemplate() {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Open Template Folder").
		SetMessage("Choose a template folder. It opens with file and network access off.").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		a.reportErr(err)
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		a.reportErr(err)
		return
	}
	if focusWindowShowing(a, storeKey(&templateStore{dir: abs})) {
		return
	}
	s, err := loadTemplate(a.ctx, abs)
	if err != nil {
		a.reportErr(err)
		return
	}
	a.newWindow(application.Get(), s)
	a.refreshMenu()
}

// writeTemplateTables writes a template's tables, as the template has them,
// into a workspace folder. It uses its own unlocked engine, which runs
// nothing from the template.
func writeTemplateTables(ctx context.Context, st *templateStore, fs *folderStore) error {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := loadTemplateTables(ctx, db, st.tables); err != nil {
		return err
	}
	for _, t := range st.tables {
		path := fs.ParquetPath(t.name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`COPY "%s" TO '%s' (FORMAT PARQUET)`,
			escapeDoubleQuote(t.name), escapeSingleQuote(path))); err != nil {
			return fmt.Errorf("writing table %q: %w", t.name, err)
		}
	}
	return nil
}
