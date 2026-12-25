package workspace

// queries/*.sql: plain SQL files with optional comment metadata. The file is
// the source of truth. A `canvas:` line also shows the query as a card, whose
// id is the file's path.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// QueriesDir holds the query files, in any subfolders.
const QueriesDir = "queries"

// QueryFile is one file under queries/.
type QueryFile struct {
	Path        string   `json:"path"` // relative, with slashes: queries/db/slow.sql
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Dialect     string   `json:"dialect"` // duckdb or postgres
	Connections []string `json:"connections,omitempty"`
	Canvas      string   `json:"canvas,omitempty"`
	Card        bool     `json:"card"`
	Tags        []string `json:"tags,omitempty"`
	SQL         string   `json:"sql"` // without the metadata; `-- param:` lines stay

	meta []string // the metadata lines, as written
}

var metaLine = regexp.MustCompile(`^--\s*(name|description|dialect|connections?|canvas|tags|card)\s*:\s*(.*?)\s*$`)

// sqlc writes `-- name: GetUser :one`; the suffix isn't part of the name.
var sqlcSuffix = regexp.MustCompile(`\s+:[a-z]+$`)

// IsQueryPath says whether p names a query file inside the workspace. A card
// is only ever written to such a path.
func IsQueryPath(p string) bool {
	return strings.HasPrefix(p, QueriesDir+"/") && strings.HasSuffix(p, ".sql") &&
		path.Clean(p) == p && filepath.IsLocal(filepath.FromSlash(p)) && !strings.Contains(p, `\`)
}

func list(v string) []string {
	var out []string
	for _, s := range strings.Split(strings.Trim(v, "[]"), ",") {
		if s = strings.Trim(strings.TrimSpace(s), `"'`); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// parseQueryFile splits a file into its metadata and SQL. Metadata is read
// from the comment lines at the top; any other comment stays in the SQL.
func parseQueryFile(rel, text string) QueryFile {
	q := QueryFile{Path: rel, Name: strings.TrimSuffix(path.Base(rel), ".sql"), Dialect: "duckdb", Card: true}
	lines := strings.SplitAfter(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var rest []string
	i := 0
	for ; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line != "" && !strings.HasPrefix(line, "--") {
			break
		}
		m := metaLine.FindStringSubmatch(line)
		if m == nil {
			rest = append(rest, lines[i])
			continue
		}
		q.meta = append(q.meta, line)
		switch key, v := m[1], m[2]; key {
		case "name":
			if v = sqlcSuffix.ReplaceAllString(v, ""); v != "" {
				q.Name = v
			}
		case "description":
			q.Description = v
		case "dialect":
			q.Dialect = strings.ToLower(v)
		case "connection", "connections":
			q.Connections = list(v)
		case "canvas":
			q.Canvas = v
		case "tags":
			q.Tags = list(v)
		case "card":
			q.Card = !strings.EqualFold(v, "false")
		}
	}
	q.SQL = strings.TrimSpace(strings.Join(append(rest, lines[i:]...), ""))
	return q
}

// set replaces a metadata line, adds it, or (with "") removes it.
func (q *QueryFile) set(key, value string) {
	at := slices.IndexFunc(q.meta, func(line string) bool {
		m := metaLine.FindStringSubmatch(line)
		return m != nil && m[1] == key
	})
	switch {
	case value == "" && at >= 0:
		q.meta = slices.Delete(q.meta, at, at+1)
	case value == "":
	case at >= 0:
		q.meta[at] = "-- " + key + ": " + value
	default:
		q.meta = append(q.meta, "-- "+key+": "+value)
	}
}

func (q QueryFile) encode() []byte {
	var b strings.Builder
	for _, line := range q.meta {
		b.WriteString(line + "\n")
	}
	b.WriteString(q.SQL + "\n")
	return []byte(b.String())
}

// CardConnection is where a file's SQL runs until the user picks otherwise,
// as the fields of a connection; nil for the workspace's own tables.
func (q QueryFile) CardConnection() map[string]any { return q.cardConnection() }

// ErrQueryChanged: the file no longer says what the app loaded.
var ErrQueryChanged = errors.New("the file changed since you opened it")

// SaveQuerySQL writes new SQL to an existing query file, keeping its header.
// base is the SQL the app loaded; a file that says something else now isn't
// overwritten. It returns the file's content as it is afterwards.
func SaveQuerySQL(dir, rel, base, sql string) ([]byte, error) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if !IsQueryPath(rel) || !inFolder(dir, p) {
		return nil, fmt.Errorf("%s isn't a query file in this folder", rel)
	}
	if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is gone", ErrQueryChanged, rel)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	q := parseQueryFile(rel, string(b))
	switch sql = strings.TrimSpace(sql); q.SQL {
	case sql:
		return b, nil // saved already, by the file's card perhaps
	case strings.TrimSpace(base):
	default:
		return nil, fmt.Errorf("%w: %s", ErrQueryChanged, rel)
	}
	q.SQL = sql
	b = q.encode()
	return b, writeFileAtomic(p, b)
}

// CreateQuery writes sql to a new query file named name, which may have
// folders ("db/slow queries"). postgres is the connection whose server the SQL
// is for, or "". An existing file is never overwritten.
func CreateQuery(dir, name, sql, postgres string) (string, []byte, error) {
	name = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(name), QueriesDir+"/"), ".sql")
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if parts[i] = slugify(part); parts[i] == "" {
			return "", nil, errors.New("name the file with letters or numbers, with / between folders")
		}
	}
	rel := QueriesDir + "/" + strings.Join(parts, "/") + ".sql"
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if !IsQueryPath(rel) || !inFolder(dir, p) {
		return "", nil, fmt.Errorf("%s would be outside the folder", rel)
	}
	q := parseQueryFile(rel, sql) // pasted SQL may bring its own header
	if q.SQL == "" {
		return "", nil, errors.New("there's no SQL to save")
	}
	if title := strings.TrimSpace(path.Base(name)); title != parts[len(parts)-1] {
		q.set("name", strings.Join(strings.Fields(title), " "))
	}
	if postgres != "" {
		q.set("dialect", "postgres")
		q.set("connections", postgres)
	} else if q.Dialect != "duckdb" && q.Dialect != "postgres" {
		return "", nil, fmt.Errorf("dialect must be duckdb or postgres, not %s", q.Dialect)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", nil, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return "", nil, fmt.Errorf("%s already exists", rel)
	}
	if err != nil {
		return "", nil, err
	}
	b := q.encode()
	_, err = f.Write(b)
	return rel, b, errors.Join(err, f.Close())
}

// ReadQueries reads every query file, in path order. Links are skipped: a file
// must live in the folder to be shown.
func ReadQueries(dir string) ([]QueryFile, []Problem) {
	var out []QueryFile
	var probs []Problem
	root := filepath.Join(dir, QueriesDir)
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return nil, nil
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".sql") {
			return nil
		}
		r, _ := filepath.Rel(dir, p)
		rel := filepath.ToSlash(r)
		b, err := os.ReadFile(p)
		if err != nil {
			probs = append(probs, Problem{Error, rel, err.Error()})
			return nil
		}
		q := parseQueryFile(rel, string(b))
		if q.Dialect != "duckdb" && q.Dialect != "postgres" {
			probs = append(probs, Problem{Error, rel, "dialect must be duckdb or postgres, not " + q.Dialect})
			return nil
		}
		out = append(out, q)
		return nil
	})
	return out, probs
}

// cardConnection is where a file's card runs until the user picks otherwise.
// Postgres SQL never falls back to local tables: with no connection named, the
// card asks for one.
func (q QueryFile) cardConnection() map[string]any {
	if q.Dialect != "postgres" {
		return nil
	}
	alias := "postgres"
	if len(q.Connections) > 0 {
		alias = Alias(q.Connections[0])
	}
	return map[string]any{"catalog": alias, "schema": ""}
}

func (q QueryFile) node() Node {
	n := Node{"kind": "query", "id": q.Path, "file": q.Path, "name": q.Name, "sql": q.SQL}
	if c := q.cardConnection(); c != nil {
		n["connection"] = c
	}
	return n
}

// isFileNode says whether a node is the card of a query file.
func isFileNode(n Node) bool {
	p := str(n["file"])
	return p != "" && p == str(n["id"]) && str(n["kind"]) == "query" && IsQueryPath(p)
}

// inFolder says whether p's folder really is inside dir, links followed.
func inFolder(dir, p string) bool {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	parent := filepath.Dir(p)
	for {
		real, err := filepath.EvalSymlinks(parent)
		if err == nil {
			rel, err := filepath.Rel(root, real)
			return err == nil && filepath.IsLocal(rel)
		}
		if !os.IsNotExist(err) || parent == filepath.Dir(parent) {
			return false
		}
		parent = filepath.Dir(parent)
	}
}

// writeQueryCard writes a card's name and SQL back to its file, and keeps the
// file's canvas line pointing at the canvas the card is on. A file that says
// the same already isn't touched.
func writeQueryCard(dir string, n Node, canvasFolder, canvasName string) error {
	rel := str(n["file"])
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if !inFolder(dir, p) {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	q := parseQueryFile(rel, string(b))
	missing := err != nil
	changed := missing

	if sql := strings.TrimSpace(str(n["sql"])); sql != q.SQL {
		q.SQL, changed = sql, true
	}
	if name := strings.Join(strings.Fields(str(n["name"])), " "); name != "" && name != q.Name {
		q.set("name", name)
		changed = true
	}
	if !strings.EqualFold(q.Canvas, canvasFolder) && !strings.EqualFold(q.Canvas, canvasName) {
		q.set("canvas", canvasFolder)
		changed = true
	}
	if !q.Card {
		q.set("card", "") // the card is back, say after an undo
		changed = true
	}
	// A new file (a card saved into another folder) says where it runs.
	if c, ok := n["connection"].(map[string]any); missing && ok && str(c["schema"]) == "" && str(c["catalog"]) != "" {
		q.set("dialect", "postgres")
		q.set("connections", str(c["catalog"]))
	}
	if !changed {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(p, q.encode())
}

// dropQueryCard marks a file whose card was deleted. The file stays.
func dropQueryCard(dir, rel string) error {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if !IsQueryPath(rel) || !inFolder(dir, p) {
		return nil
	}
	if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	q := parseQueryFile(rel, string(b))
	if q.Canvas == "" || !q.Card {
		return nil
	}
	q.set("card", "false")
	return writeFileAtomic(p, q.encode())
}
