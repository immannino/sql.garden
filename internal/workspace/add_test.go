package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddNodeAndCanvas(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "Ops"); err != nil {
		t.Fatal(err)
	}
	hand := filepath.Join(dir, "canvases", "main", "nodes", "daily.query.sql")
	os.WriteFile(hand, []byte("-- id: q_hand\n-- name: Daily\nSELECT 1\n"), 0o644)

	path, id, err := AddNode(dir, "main", Node{"kind": "query", "name": "Daily", "sql": "SELECT 2"})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "daily-2.query.sql" || !strings.HasPrefix(id, "q_") {
		t.Fatalf("path %s id %s", path, id)
	}
	if _, _, err := AddNode(dir, "main", Node{"kind": "test", "name": "No negatives", "sql": "SELECT 1 WHERE false", "assertionMode": "no_rows"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := AddNode(dir, "nope", Node{"kind": "query", "name": "x"}); err == nil || !strings.Contains(err.Error(), "no canvas folder") {
		t.Fatalf("unknown canvas: %v", err)
	}
	if _, _, err := AddNode(dir, "main", Node{"kind": "query", "name": "x", "id": "q_hand"}); err == nil {
		t.Fatal("duplicate id accepted")
	}

	folder, err := AddCanvas(dir, "Recon checks")
	if err != nil {
		t.Fatal(err)
	}
	st, m, probs, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range probs {
		if p.Severity == Error {
			t.Fatalf("problem: %v", p)
		}
	}
	if len(m.Canvases) != 2 || m.Canvases[1] != folder || st.Canvases[1].Name != "Recon checks" {
		t.Fatalf("canvases: %v %+v", m.Canvases, st.Canvases)
	}
	got := map[string]Node{}
	for _, n := range st.Canvases[0].Nodes {
		got[str(n["id"])] = n
	}
	if got[id]["sql"] != "SELECT 2" || got["q_hand"]["sql"] != "SELECT 1" {
		t.Fatalf("nodes: %v", got)
	}
	var test Node
	for _, n := range got {
		if n["kind"] == "test" {
			test = n
		}
	}
	if test == nil || test["assertionMode"] != "no_rows" {
		t.Fatalf("test node: %v", test)
	}
	garden, _ := os.ReadFile(filepath.Join(dir, "garden.yml"))
	if !strings.Contains(string(garden), "canvases: [main, recon-checks]") {
		t.Fatalf("garden.yml:\n%s", garden)
	}
	if b, _ := os.ReadFile(hand); string(b) != "-- id: q_hand\n-- name: Daily\nSELECT 1\n" {
		t.Fatalf("hand-written file changed: %q", b)
	}
}

func TestAddNodeKeepsOrder(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "Ops"); err != nil {
		t.Fatal(err)
	}
	// File names sort z, m, a; the canvas should keep the order they were added in.
	var want []string
	for _, name := range []string{"Zebra note", "Middle query", "Alpha test"} {
		kind := map[string]string{"Zebra note": "markdown", "Middle query": "query", "Alpha test": "test"}[name]
		_, id, err := AddNode(dir, "main", Node{"kind": kind, "name": name, "sql": "SELECT 1", "content": "x"})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, id)
	}
	st, _, _, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range st.Canvases[0].Nodes {
		got = append(got, str(n["id"]))
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order %v, want %v", got, want)
	}
	// Unpositioned nodes stack top to bottom in that order.
	ys := []float64{}
	for _, n := range st.Canvases[0].Nodes {
		y, _ := num(n["y"])
		ys = append(ys, y)
	}
	if !(ys[0] < ys[1] && ys[1] < ys[2]) {
		t.Fatalf("y %v", ys)
	}
	// A canvas.yml whose order is empty ("order:") still takes the new id.
	cy := filepath.Join(dir, "canvases", "main", "canvas.yml")
	b, _ := os.ReadFile(cy)
	empty := "id: tab_1\nname: Main\norder:\nlayout: {}\n"
	if !strings.Contains(string(b), "id: tab_1") {
		t.Fatalf("canvas.yml: %s", b)
	}
	os.WriteFile(cy, []byte(empty), 0o644)
	_, last, err := AddNode(dir, "main", Node{"kind": "query", "name": "Last", "sql": "SELECT 2"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(cy)
	if !strings.Contains(string(b), "order:\n  - "+last) || strings.Count(string(b), "order:") != 1 {
		t.Fatalf("canvas.yml after add: %s", b)
	}
}
