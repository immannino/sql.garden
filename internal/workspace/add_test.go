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
