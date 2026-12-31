// Package workspace reads and writes the sql.garden workspace format
// (RFC 0001): a folder of plain files that people, git and agents can edit.
//
//	my-workspace/
//	├── garden.yml                     manifest: format version, name, canvases
//	├── AGENTS.md                      generated guide for agents
//	├── canvases/<folder>/canvas.yml   canvas id, name, node order and layout
//	├── canvases/<folder>/nodes/*      one content file per node
//	├── data/<table>.parquet           saved table data
//	└── .garden/                       local-only runtime state (never shared)
//
// The in-memory form is State, the same JSON the app saves today
// (canvas_state version 2), so the conversion is lossless both ways.
package workspace

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// FormatVersion is the workspace format this package reads and writes.
// A workspace with a higher `format:` is rejected rather than misread.
const FormatVersion = 1

// State is the app's persisted canvas state (canvas_state, version 2).
type State struct {
	Version        int      `json:"version"`
	ActiveCanvasID string   `json:"activeCanvasId"`
	Canvases       []Canvas `json:"canvases"`
	// Explore is a template's starting Explore tabs; the app keeps the user's own.
	Explore []ExploreLayout `json:"explore,omitempty"`
	// ExploreTabs are the saved Explore tabs. nil says nothing about them;
	// empty says there are none.
	ExploreTabs []Node `json:"exploreTabs"`
}

// ExploreLayout is one Explore tab made of canvas cards: rows of node ids,
// each a card other than a section.
type ExploreLayout struct {
	Name      string     `json:"name"`
	Dashboard bool       `json:"dashboard,omitempty"`
	Rows      [][]string `json:"rows"`
}

// Canvas is one canvas tab.
type Canvas struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// ManualOrder says Nodes is in an order the user arranged; otherwise the
	// document view and report order cards by position.
	ManualOrder bool   `json:"manualOrder,omitempty"`
	Views       []View `json:"views,omitempty"`
	Nodes       []Node `json:"nodes"`
}

// View is a named view of a canvas: which of its cards, in what order, and how
// they show. The cards themselves stay on the canvas.
type View struct {
	ID    string   `json:"id" yaml:"id"`
	Name  string   `json:"name" yaml:"name"`
	Cards []string `json:"cards" yaml:"cards"`
	// Follows is a section whose cards are the view's, as they come and go.
	Follows string `json:"follows,omitempty" yaml:"follows,omitempty"`
	// Show is "result" or "sql" for a query card that shows only that part.
	Show map[string]string `json:"show,omitempty" yaml:"show,omitempty"`
	// Kind is "dashboard", or empty for a document.
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty"`
	// Beside lists the cards that share a row with the card before them.
	Beside []string `json:"beside,omitempty" yaml:"beside,omitempty"`
	// Widths are columns of twelve, for cards not at their usual width.
	Widths map[string]int `json:"widths,omitempty" yaml:"widths,omitempty"`
	// Every is the seconds between a dashboard's re-runs of its reads.
	Every int `json:"every,omitempty" yaml:"every,omitempty"`
}

// Node is one canvas node, exactly as the app serialises it. Kept as a map so
// fields the app adds later survive a round trip without changes here.
type Node = map[string]any

// Severity of a Problem found while reading or validating.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Problem is something wrong with a workspace, tied to a file when possible.
type Problem struct {
	Severity Severity `json:"severity"`
	Path     string   `json:"path,omitempty"` // relative to the workspace root
	Message  string   `json:"message"`
}

func (p Problem) String() string {
	if p.Path == "" {
		return fmt.Sprintf("%s: %s", p.Severity, p.Message)
	}
	return fmt.Sprintf("%s: %s: %s", p.Severity, p.Path, p.Message)
}

// ── Field mapping ────────────────────────────────────────────────────────────

// layoutField maps a node's layout fields (JSON name → canvas.yml name), in
// the order they're written. Everything else about a node is content.
var layoutFields = []struct{ json, file string }{
	{"x", "x"}, {"y", "y"}, {"w", "w"}, {"h", "h"},
	{"color", "color"}, {"viewMode", "view"}, {"autoSize", "auto_size"},
	{"hideOnCanvas", "hide_on_canvas"}, {"hideInDocument", "hide_in_document"}, {"docDisplay", "doc_view"},
}

// runtimeFields are values produced by running things, not authored. They go
// to .garden/runtime.json so running a query never changes a shared file.
var runtimeFields = map[string]bool{
	"rowCount": true, "history": true, "sqlHistory": true, "lastRunAt": true, "lastRowsAdded": true,
}

// kindSpec says how one node kind is stored.
type kindSpec struct {
	token   string            // the kind as it appears in the file name
	ext     string            // file extension
	renames map[string]string // JSON field → file field, where the RFC names it
	order   []string          // preferred field order after id and name (file names)
}

var kinds = map[string]kindSpec{
	"query":    {token: "query", ext: "sql", renames: map[string]string{"isView": "view", "refreshInterval": "refresh"}, order: []string{"view", "refresh"}},
	"markdown": {token: "note", ext: "md"},
	"chart": {token: "chart", ext: "yml",
		renames: map[string]string{"sourceId": "source", "chartType": "type", "xColumn": "x", "yColumn": "y", "colorColumn": "color", "labelColumn": "label"},
		order:   []string{"source", "sql", "type", "x", "y", "color", "label"}},
	"test": {token: "test", ext: "yml",
		renames: map[string]string{"assertionMode": "assert", "expectedValue": "expected", "interval": "schedule"},
		order:   []string{"sql", "assert", "operator", "expected", "schedule"}},
	"exercise": {token: "exercise", ext: "yml", order: []string{"prompt", "sql", "checks"}},
	"ingest":   {token: "ingest", ext: "yml", renames: map[string]string{"targetTable": "target"}, order: []string{"mode", "sql", "url", "target", "conflict_mode", "interval"}},
	"table":    {token: "table", ext: "yml", order: []string{"columns", "column_casts"}},
	"data":     {token: "data", ext: "yml", renames: map[string]string{"sourceId": "source"}, order: []string{"source", "source_sql", "columns", "column_casts", "column_renames", "dropped_columns"}},
}

// specFor returns how a kind is stored. Kinds this package doesn't know yet
// are stored generically as <slug>.<kind>.yml.
func specFor(kind string) kindSpec {
	if s, ok := kinds[kind]; ok {
		return s
	}
	return kindSpec{token: kind, ext: "yml"}
}

// kindForToken maps a file-name kind token back to the node kind.
func kindForToken(token string) string {
	for k, s := range kinds {
		if s.token == token {
			return k
		}
	}
	return token
}

func (s kindSpec) fileKey(jsonKey string) (string, error) {
	if f, ok := s.renames[jsonKey]; ok {
		return f, nil
	}
	f := camelToSnake(jsonKey)
	if snakeToCamel(f) != jsonKey {
		return "", fmt.Errorf("field %q can't be stored losslessly (it doesn't convert back from %q)", jsonKey, f)
	}
	for _, r := range s.renames {
		if r == f {
			return "", fmt.Errorf("field %q collides with a renamed field %q", jsonKey, f)
		}
	}
	return f, nil
}

func (s kindSpec) jsonKey(fileKey string) string {
	for j, f := range s.renames {
		if f == fileKey {
			return j
		}
	}
	return snakeToCamel(fileKey)
}

// sortedFileKeys orders a node file's fields: id, name, the kind's preferred
// fields, then the rest alphabetically.
func (s kindSpec) sortedFileKeys(keys []string) []string {
	rank := map[string]int{"id": 0, "name": 1}
	for i, k := range s.order {
		rank[k] = 2 + i
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, iok := rank[keys[i]]
		rj, jok := rank[keys[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok:
			return true
		case jok:
			return false
		}
		return keys[i] < keys[j]
	})
	return keys
}

func camelToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func snakeToCamel(s string) string {
	var b strings.Builder
	up := false
	for _, r := range s {
		if r == '_' {
			up = true
			continue
		}
		if up {
			b.WriteRune(unicode.ToUpper(r))
			up = false
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// slugify turns a name into a file-name-safe slug: lower case, [a-z0-9_-].
func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-_")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-_")
	}
	return s
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
