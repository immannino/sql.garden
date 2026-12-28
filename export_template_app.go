package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"sql.garden/internal/template"
	"sql.garden/internal/workspace"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ExportTemplateRequest holds the metadata and Explore tabs supplied by the
// Export as Template dialog.
type ExportTemplateRequest struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Author      string                    `json:"author"`
	License     string                    `json:"license"`
	Explore     []workspace.ExploreLayout `json:"explore,omitempty"`
	// ParamCards names cards on the active canvas that have user-entered
	// query-variable values; the values themselves are never sent or written.
	ParamCards []string `json:"paramCards,omitempty"`
}

// ExportTemplateResult reports what ExportAsTemplate wrote and what
// template.Check found. Path is "" when the user cancelled the folder dialog.
type ExportTemplateResult struct {
	Path     string   `json:"path"`
	Tables   int      `json:"tables"`
	Nodes    int      `json:"nodes"`
	Explore  int      `json:"explore"`
	Omitted  []string `json:"omitted"`
	Problems []string `json:"problems"`
}

// ExportAsTemplate writes the active canvas, its tables and data cards, and
// its Explore tabs into a new empty folder chosen by the user, then validates
// the folder with template.Check.
func (a *App) ExportAsTemplate(ctx context.Context, req ExportTemplateRequest) (ExportTemplateResult, error) {
	if a.locked(ctx) {
		return ExportTemplateResult{}, errTemplateLocked
	}
	if err := template.ValidateExportMeta(req.Title, req.Description, req.Author, req.License); err != nil {
		return ExportTemplateResult{}, err
	}
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Export as Template").
		SetMessage("Choose an empty folder for the template").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return ExportTemplateResult{}, err
	}
	return a.exportAsTemplate(ctx, dir, req)
}

func (a *App) exportAsTemplate(ctx context.Context, dir string, req ExportTemplateRequest) (ExportTemplateResult, error) {
	if a.locked(ctx) {
		return ExportTemplateResult{}, errTemplateLocked
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s := a.sess(ctx)
	raw, err := s.store.LoadCanvasState()
	if err != nil {
		return ExportTemplateResult{}, fmt.Errorf("reading the current canvas: %w", err)
	}
	state, err := parseSavedCanvasState(raw)
	if err != nil {
		return ExportTemplateResult{}, fmt.Errorf("parsing saved canvas state: %w", err)
	}

	writeCSV := func(tableName, destPath string) error {
		q := fmt.Sprintf(`COPY "%s" TO '%s' (FORMAT CSV, HEADER true)`,
			escapeDoubleQuote(tableName), escapeSingleQuote(destPath))
		_, err := s.duck.ExecContext(ctx, q)
		return err
	}

	res, err := template.Export(dir, template.ExportOptions{
		Title:       req.Title,
		Description: req.Description,
		Author:      req.Author,
		License:     req.License,
		State:       state,
		Explore:     req.Explore,
		ParamCards:  req.ParamCards,
	}, writeCSV, openExportCheckEngine)
	if err != nil {
		return ExportTemplateResult{}, err
	}

	omitted := res.Omitted
	if omitted == nil {
		omitted = []string{}
	}
	problems := make([]string, 0, len(res.Check.Problems))
	for _, p := range res.Check.Problems {
		problems = append(problems, p.String())
	}

	return ExportTemplateResult{
		Path:     res.Dir,
		Tables:   res.Tables,
		Nodes:    res.Nodes,
		Explore:  res.Explore,
		Omitted:  omitted,
		Problems: problems,
	}, nil
}

func parseSavedCanvasState(raw string) (workspace.State, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return workspace.State{Version: 2}, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var nodes []workspace.Node
		if err := json.Unmarshal([]byte(trimmed), &nodes); err != nil {
			return workspace.State{}, err
		}
		return workspace.State{
			Version:        2,
			ActiveCanvasID: "main",
			Canvases:       []workspace.Canvas{{ID: "main", Name: "Main", Nodes: nodes}},
		}, nil
	}
	var st workspace.State
	if err := json.Unmarshal([]byte(trimmed), &st); err != nil {
		return workspace.State{}, err
	}
	return st, nil
}

// exportCheckEngine implements template.Engine using a fresh in-memory DuckDB
// instance locked down with lockEngine so ExportAsTemplate runs the same SQL
// and test validation as `sqlgarden template check`.
type exportCheckEngine struct {
	db *sql.DB
}

func openExportCheckEngine() (template.Engine, error) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("opening DuckDB: %w", err)
	}
	db.SetMaxOpenConns(1)
	return &exportCheckEngine{db: db}, nil
}

func (e *exportCheckEngine) LoadCSV(tableName, csvPath string) error {
	q := fmt.Sprintf(`CREATE TABLE "%s" AS SELECT * FROM read_csv_auto('%s', header=true)`,
		escapeDoubleQuote(tableName), escapeSingleQuote(csvPath))
	if _, err := e.db.Exec(q); err != nil {
		return fmt.Errorf("loading table %s: %w", tableName, err)
	}
	return nil
}

func (e *exportCheckEngine) LockDown() error {
	return lockEngine(context.Background(), e.db)
}

func (e *exportCheckEngine) Query(q string) ([][]any, error) {
	rows, err := e.db.Query(q)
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

func (e *exportCheckEngine) Close() error {
	return e.db.Close()
}
