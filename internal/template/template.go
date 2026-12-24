// Package template reads and validates community template folders.
//
// A template folder contains template.json, canvas.json, an optional
// README.md, and the CSV files referenced by canvas.json tables and
// template.json webData samples. Validation checks the folder layout,
// metadata, canvas structure, and—when a SQL Engine is supplied—loads the
// tables, locks the engine against external access, runs every query, inline
// chart, and exercise reference query, and checks that every test passes.
package template

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sql.garden/internal/params"
	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

const (
	FormatVersion = 1
	MaxTitleLen   = 80
	MaxDescLen    = 300
	MaxTags       = 8
	MaxTotalBytes = 5 << 20 // 5 MB
)

// Manifest is the shape of template.json.
type Manifest struct {
	Version     int       `json:"version"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Author      string    `json:"author"`
	License     string    `json:"license"`
	Tags        []string  `json:"tags,omitempty"`
	WebData     []WebData `json:"webData,omitempty"`
}

// WebData declares a remote dataset table and the local sample CSV used to
// check the template without using the network.
type WebData struct {
	Table           string `json:"table"`
	URL             string `json:"url"`
	Format          string `json:"format"`
	Sample          string `json:"sample"`
	sampleTypeError bool
}

// TableSource is one table to load from a local CSV in the template folder.
type TableSource struct {
	Name    string
	File    string
	CSVPath string
	FromWeb bool
}

// Problem is one validation error found in a template folder.
type Problem struct {
	File    string `json:"file,omitempty"`
	Message string `json:"message"`
}

func (p Problem) String() string {
	if p.File != "" {
		return p.File + ": " + p.Message
	}
	return p.Message
}

// Summary counts the checked elements of a template.
type Summary struct {
	Tables  int `json:"tables"`
	Nodes   int `json:"nodes"`
	Queries int `json:"queries"`
	Tests   int `json:"tests"`
}

// Result is returned by Check.
type Result struct {
	Dir      string                `json:"path"`
	Manifest Manifest              `json:"-"`
	Canvas   sampledata.CanvasFile `json:"-"`
	Summary  Summary               `json:"summary"`
	Problems []Problem             `json:"problems"`
}

// Valid reports whether the template has no problems.
func (r Result) Valid() bool { return len(r.Problems) == 0 }

// Engine loads a template's CSV tables into a fresh SQL engine, locks the
// engine against external access and configuration changes, and runs SQL
// queries against it.
type Engine interface {
	LoadCSV(tableName, csvPath string) error
	LockDown() error
	Query(sql string) ([][]any, error)
	Close() error
}

// Check reads and validates the template folder at dir. Every problem found is
// collected in Result.Problems rather than stopping at the first.
//
// A non-nil error is returned only when dir itself cannot be inspected (for
// example it does not exist or is not a directory) or when opening/locking the
// SQL engine fails. If openEngine is nil, only static checks run.
func Check(dir string, openEngine func() (Engine, error)) (Result, error) {
	res := Result{Dir: dir, Problems: []Problem{}}
	add := func(file, format string, a ...any) {
		res.Problems = append(res.Problems, Problem{File: file, Message: fmt.Sprintf(format, a...)})
	}

	fi, err := os.Lstat(dir)
	if err != nil {
		return Result{}, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		add("", "template folder must not be a symlink")
		return res, nil
	}
	if !fi.IsDir() {
		return Result{}, fmt.Errorf("%s is not a directory", dir)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return Result{}, err
	}

	regularFiles := map[string]int64{}
	symlinkFiles := map[string]bool{}
	dirEntries := map[string]bool{}
	var totalSize int64

	for _, e := range entries {
		name := e.Name()
		typ := e.Type()
		switch {
		case typ&os.ModeSymlink != 0:
			symlinkFiles[name] = true
			add(name, "symlinks are not allowed in a template")
		case e.IsDir():
			dirEntries[name] = true
			add(name, "subfolders are not allowed in a template")
		case !typ.IsRegular():
			add(name, "only regular files are allowed in a template")
		default:
			info, err := e.Info()
			if err != nil {
				add(name, "reading file info: %v", err)
				continue
			}
			regularFiles[name] = info.Size()
			totalSize += info.Size()
		}
	}

	if totalSize > MaxTotalBytes {
		add("", "total size is %s (max 5 MB)", formatBytes(totalSize))
	}

	// Check 1a: template.json
	var (
		manifest       Manifest
		manifestParsed bool
	)
	if symlinkFiles["template.json"] || dirEntries["template.json"] {
		// Already reported above; never follow symlinks or read directories.
	} else if _, ok := regularFiles["template.json"]; !ok {
		add("template.json", "required file is missing")
	} else {
		raw, err := os.ReadFile(filepath.Join(dir, "template.json"))
		if err != nil {
			add("template.json", "reading file: %v", err)
		} else {
			var probs []Problem
			manifest, manifestParsed, probs = parseManifest(raw)
			res.Problems = append(res.Problems, probs...)
		}
	}

	// Check 1b: canvas.json
	var (
		canvas       sampledata.CanvasFile
		canvasParsed bool
		validNodes   []workspace.CanvasAction
	)
	if symlinkFiles["canvas.json"] || dirEntries["canvas.json"] {
		// Already reported above.
	} else if _, ok := regularFiles["canvas.json"]; !ok {
		add("canvas.json", "required file is missing")
	} else {
		raw, err := os.ReadFile(filepath.Join(dir, "canvas.json"))
		if err != nil {
			add("canvas.json", "reading file: %v", err)
		} else {
			var probs []Problem
			canvas, validNodes, canvasParsed, probs = parseCanvas(raw)
			res.Problems = append(res.Problems, probs...)
		}
	}

	res.Manifest = manifest
	res.Canvas = canvas

	// Validate table file references, uniqueness, and overlap between
	// canvas.json tables and template.json webData.
	allowedFiles := map[string]bool{
		"template.json": true,
		"canvas.json":   true,
		"README.md":     true,
	}
	canvasTableNames := map[string]string{} // lower -> original
	webTableNames := map[string]string{}    // lower -> original
	var tableSources []TableSource
	loadedTableNames := map[string]bool{}

	checkTableCSV := func(fileField, sourceFile, fieldLabel string) (string, bool) {
		if msg := validateCSVFilename(fileField); msg != "" {
			add(sourceFile, "%s: %s", fieldLabel, msg)
			return "", false
		}
		allowedFiles[fileField] = true
		if symlinkFiles[fileField] {
			// Symlink already reported on the entry itself; do not load it.
			return "", false
		}
		if dirEntries[fileField] {
			add(sourceFile, "%s (%q) is a folder, not a CSV file", fieldLabel, fileField)
			return "", false
		}
		if _, ok := regularFiles[fileField]; !ok {
			add(sourceFile, "%s (%q) does not exist in template folder", fieldLabel, fileField)
			return "", false
		}
		return filepath.Join(dir, fileField), true
	}

	if canvasParsed {
		for i, t := range canvas.Tables {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				add("canvas.json", "tables[%d]: name is required", i)
			} else {
				key := strings.ToLower(name)
				if prev, dup := canvasTableNames[key]; dup {
					add("canvas.json", "tables[%d]: duplicate table name %q (matches %q)", i, name, prev)
				} else {
					canvasTableNames[key] = name
				}
			}
			csvPath, csvOK := checkTableCSV(t.File, "canvas.json", fmt.Sprintf("tables[%d].file", i))
			if name != "" && csvOK {
				key := strings.ToLower(name)
				if !loadedTableNames[key] {
					loadedTableNames[key] = true
					tableSources = append(tableSources, TableSource{
						Name:    name,
						File:    t.File,
						CSVPath: csvPath,
					})
				}
			}
		}
	}

	if manifestParsed {
		for i, w := range manifest.WebData {
			name := strings.TrimSpace(w.Table)
			if name != "" {
				key := strings.ToLower(name)
				if prev, dup := webTableNames[key]; dup {
					add("template.json", "webData[%d]: duplicate table name %q (matches %q)", i, name, prev)
				} else {
					webTableNames[key] = name
				}
				if canvasParsed {
					if _, both := canvasTableNames[key]; both {
						add("template.json", "webData[%d]: table %q is listed in both webData and canvas.json tables", i, name)
					}
				}
			}
			if w.sampleTypeError {
				continue
			}
			csvPath, csvOK := checkTableCSV(w.Sample, "template.json", fmt.Sprintf("webData[%d].sample", i))
			if name != "" && csvOK {
				key := strings.ToLower(name)
				if !loadedTableNames[key] {
					loadedTableNames[key] = true
					tableSources = append(tableSources, TableSource{
						Name:    name,
						File:    w.Sample,
						CSVPath: csvPath,
						FromWeb: true,
					})
				}
			}
		}
	}

	// Check 2: no unexpected files in the folder.
	names := make([]string, 0, len(regularFiles))
	for name := range regularFiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if allowedFiles[name] {
			continue
		}
		// If either JSON failed to parse, avoid falsely flagging .csv files that
		// might be referenced by the unparseable file.
		if strings.HasSuffix(strings.ToLower(name), ".csv") && (!manifestParsed || !canvasParsed) {
			continue
		}
		add(name, "unexpected file (only template.json, canvas.json, README.md, and CSVs named by a table or webData sample are allowed)")
	}

	// Node-level static validation (IDs, references, test assertions, exercise checks).
	if canvasParsed {
		res.Problems = append(res.Problems, validateCanvasNodes(canvas.Tables, validNodes)...)
	}

	res.Summary.Tables = len(tableSources)
	res.Summary.Nodes = len(validNodes)

	// Check 4: load tables, lock down external access, run SQL and tests.
	if canvasParsed && openEngine != nil {
		nodes := workspace.NodesFromActions(validNodes)
		probs, queries, tests, err := runSQLChecks(openEngine, tableSources, nodes)
		if err != nil {
			return Result{}, err
		}
		res.Summary.Queries = queries
		res.Summary.Tests = tests
		res.Problems = append(res.Problems, probs...)
	}

	return res, nil
}

func runSQLChecks(openEngine func() (Engine, error), tables []TableSource, nodes []workspace.Node) ([]Problem, int, int, error) {
	eng, err := openEngine()
	if err != nil {
		return nil, 0, 0, err
	}
	defer eng.Close()

	var probs []Problem
	for _, t := range tables {
		if err := eng.LoadCSV(t.Name, t.CSVPath); err != nil {
			probs = append(probs, Problem{
				File:    t.File,
				Message: fmt.Sprintf("loading table %q: %v", t.Name, err),
			})
		}
	}

	if err := eng.LockDown(); err != nil {
		return nil, 0, 0, fmt.Errorf("locking down DuckDB: %w", err)
	}

	queries, tests := 0, 0
	eng = withDefaults{eng}
	for _, n := range nodes {
		kind, _ := n["kind"].(string)
		label := workspaceNodeLabel(n)

		switch kind {
		case "query":
			q, _ := n["sql"].(string)
			if strings.TrimSpace(q) == "" {
				continue // already reported statically
			}
			queries++
			if _, err := eng.Query(q); err != nil {
				probs = append(probs, Problem{
					File:    "canvas.json",
					Message: fmt.Sprintf("%s: %v", label, err),
				})
			}

		case "chart":
			q, _ := n["sql"].(string)
			if strings.TrimSpace(q) == "" {
				continue // linked chart; its source query runs in its own case
			}
			queries++
			if _, err := eng.Query(q); err != nil {
				probs = append(probs, Problem{
					File:    "canvas.json",
					Message: fmt.Sprintf("%s: %v", label, err),
				})
			}

		case "exercise":
			checks, _ := n["checks"].([]map[string]any)
			for ci, chk := range checks {
				ref, ok := chk["referenceSql"].(string)
				if !ok || strings.TrimSpace(ref) == "" {
					continue
				}
				queries++
				if _, err := eng.Query(ref); err != nil {
					probs = append(probs, Problem{
						File:    "canvas.json",
						Message: fmt.Sprintf("%s check[%d] referenceSql: %v", label, ci, err),
					})
				}
			}

		case "test":
			q, _ := n["sql"].(string)
			if strings.TrimSpace(q) == "" {
				continue // already reported statically
			}
			tests++
			rows, err := eng.Query(q)
			if err != nil {
				probs = append(probs, Problem{
					File:    "canvas.json",
					Message: fmt.Sprintf("%s: %v", label, err),
				})
				continue
			}
			spec := workspace.TestSpecOf(n)
			if !assertModes[spec.Mode] || !operators[spec.Operator] {
				continue // already reported statically
			}
			if !spec.Passes(rows) {
				probs = append(probs, Problem{
					File:    "canvas.json",
					Message: fmt.Sprintf("%s failed: %s", label, testFailureDetail(spec, rows)),
				})
			}
		}
	}

	return probs, queries, tests, nil
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// withDefaults runs SQL the way a card without typed values does: its variables
// take their defaults.
type withDefaults struct{ Engine }

func (e withDefaults) Query(q string) ([][]any, error) {
	q, err := params.Bind(q, nil, params.DuckDB)
	if err != nil {
		return nil, err
	}
	return e.Engine.Query(q)
}
