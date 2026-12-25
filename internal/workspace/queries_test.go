package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const slow = `-- name: Slow queries
-- dialect: postgres
-- connections: Prod DB, staging
-- canvas: main
-- param: s int = 5
-- anything else is just a comment
SELECT @s
`

func TestReadQueries(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "queries/db/slow.sql", slow)
	put(t, dir, "queries/pasted.sql", "SELECT 1\n-- name: not metadata down here\n")
	put(t, dir, "queries/sqlc.sql", "-- name: GetUser :one\nSELECT 2")
	put(t, dir, "queries/bad.sql", "-- dialect: oracle\nSELECT 1")
	outside := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(outside, []byte("secret"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "queries", "link.sql"))

	qs, probs := ReadQueries(dir)
	if len(qs) != 3 || len(probs) != 1 || probs[0].Path != "queries/bad.sql" {
		t.Fatalf("%+v %v", qs, probs)
	}
	q := qs[0]
	if q.Name != "Slow queries" || q.Dialect != "postgres" || len(q.Connections) != 2 || !q.Card ||
		!strings.HasPrefix(q.SQL, "-- param: s int = 5\n-- anything else") {
		t.Fatalf("slow: %+v", q)
	}
	if qs[1].Name != "pasted" || qs[1].Dialect != "duckdb" || !strings.Contains(qs[1].SQL, "down here") {
		t.Fatalf("pasted: %+v", qs[1])
	}
	if qs[2].Name != "GetUser" {
		t.Fatalf("sqlc: %+v", qs[2])
	}
}

func TestQueryFileCards(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "w")
	if err := Init(dir, "w"); err != nil {
		t.Fatal(err)
	}
	const file = "queries/db/slow.sql"
	put(t, dir, file, slow)

	read := func() (State, Node) {
		t.Helper()
		st, _, probs, err := Read(dir)
		if err != nil || len(probs) != 0 {
			t.Fatal(err, probs)
		}
		for _, n := range st.Canvases[0].Nodes {
			if n["id"] == file {
				return st, n
			}
		}
		return st, nil
	}
	write := func(st State) {
		t.Helper()
		if err := Write(dir, st, WriteOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	st, n := read()
	if n == nil || n["file"] != file || n["connection"].(map[string]any)["catalog"] != "prod_db" {
		t.Fatalf("card: %v", n)
	}
	write(st)
	if get(t, dir, file) != slow {
		t.Fatal("saving an unchanged card edited its file")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "canvases", "main", "nodes")); len(entries) != 0 {
		t.Fatal("a file's card got a node file too")
	}

	// Moving it and picking another connection stay in canvas.yml.
	n["x"], n["y"] = 400.0, 200.0
	n["connection"] = map[string]any{"catalog": "staging", "schema": ""}
	write(st)
	st, n = read()
	if get(t, dir, file) != slow || n["connection"].(map[string]any)["catalog"] != "staging" {
		t.Fatalf("pick: %v", n)
	}

	n["refreshInterval"], n["asTable"] = 30, true
	write(st)
	if st, n = read(); get(t, dir, file) != slow || n["refreshInterval"] != 30 || n["asTable"] != true {
		t.Fatalf("settings: %v", n)
	}

	n["sql"], n["name"] = "SELECT 2", "Slowest"
	write(st)
	got := get(t, dir, file)
	if !strings.Contains(got, "-- name: Slowest\n-- dialect: postgres\n") || !strings.HasSuffix(got, "SELECT 2\n") {
		t.Fatalf("written back:\n%s", got)
	}

	// Deleting the card keeps the file, and says why the card is gone.
	st, _ = read()
	before := st.Canvases[0].Nodes
	st.Canvases[0].Nodes = []Node{}
	write(st)
	if _, n := read(); n != nil || !strings.Contains(get(t, dir, file), "-- card: false\n") {
		t.Fatalf("delete:\n%s", get(t, dir, file))
	}
	st.Canvases[0].Nodes = before // undo
	write(st)
	if _, n := read(); n == nil || strings.Contains(get(t, dir, file), "card:") {
		t.Fatalf("undo:\n%s", get(t, dir, file))
	}
}

// A node can't name a file to write: only a query file's own card can.
func TestCardsCantWriteElsewhere(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "w")
	if err := Init(dir, "w"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "out")
	os.MkdirAll(outside, 0o755)
	os.MkdirAll(filepath.Join(dir, "queries"), 0o755)
	os.Symlink(outside, filepath.Join(dir, "queries", "away"))

	st, _, _, _ := Read(dir)
	for _, p := range []string{"../out/a.sql", "queries/../../out/b.sql", "queries/away/c.sql", "garden.yml"} {
		st.Canvases[0].Nodes = []Node{{"kind": "query", "id": p, "file": p, "name": "x", "sql": "SELECT 1"}}
		_ = Write(dir, st, WriteOptions{})
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Fatalf("wrote outside the folder: %v", left)
	}
	if !strings.HasPrefix(get(t, dir, "garden.yml"), "format:") {
		t.Fatal("garden.yml was overwritten")
	}
}
