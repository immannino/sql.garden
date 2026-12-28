package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exploreTab(id, name, sql string) Node {
	return Node{
		"id": id, "name": name, "dashboard": true,
		"tree": map[string]any{"kind": "split", "id": id + "-split", "dir": "row", "ratio": 0.5,
			"a": map[string]any{"kind": "pane", "id": id + "-q", "view": "query"},
			"b": map[string]any{"kind": "pane", "id": id + "-c", "view": "node"}},
		"panes": map[string]any{
			id + "-q": map[string]any{"sql": sql, "target": map[string]any{"catalog": "warehouse", "schema": ""}},
			id + "-c": map[string]any{"nodeId": "c_1"},
		},
	}
}

func TestExploreTabs(t *testing.T) {
	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "main", Canvases: []Canvas{{ID: "main", Name: "Main", Nodes: []Node{}}}}
	write := func(tabs []Node) State {
		t.Helper()
		st.ExploreTabs = tabs
		if err := Write(dir, st, WriteOptions{Name: "Test"}); err != nil {
			t.Fatal(err)
		}
		got, _, probs, err := Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range probs {
			if !strings.HasSuffix(p.Path, "broken.yml") {
				t.Fatalf("problem: %v", p)
			}
		}
		return got
	}

	got := write([]Node{exploreTab("t2", "Sales", "SELECT 1\nFROM orders"), exploreTab("t1", "Ops", "SELECT 2")})
	if len(got.ExploreTabs) != 2 || got.ExploreTabs[0]["name"] != "Sales" || got.ExploreTabs[1]["name"] != "Ops" {
		t.Fatalf("tabs in order: %v", got.ExploreTabs)
	}
	b, err := os.ReadFile(filepath.Join(dir, "explore", "sales.yml"))
	if err != nil || !strings.Contains(string(b), "sql: |-\n") {
		t.Fatalf("SQL should be a readable block: %v\n%s", err, b)
	}
	code := got.ExploreCode()
	if len(code) != 2 || code[0]["sql"] != "SELECT 1\nFROM orders" || code[0]["connection"] == nil {
		t.Fatalf("code to review: %v", code)
	}

	// Renaming keeps the file; a tab that's gone loses its file; a file the app
	// can't load is left alone.
	broken := filepath.Join(dir, "explore", "broken.yml")
	if err := os.WriteFile(broken, []byte("id: x\ntree: nonsense\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got = write([]Node{exploreTab("t2", "Revenue", "SELECT 1")})
	if len(got.ExploreTabs) != 1 || got.ExploreTabs[0]["name"] != "Revenue" {
		t.Fatalf("tabs: %v", got.ExploreTabs)
	}
	for file, want := range map[string]bool{"sales.yml": true, "ops.yml": false, "revenue.yml": false, "broken.yml": true} {
		if _, err := os.Stat(filepath.Join(dir, "explore", file)); (err == nil) != want {
			t.Errorf("%s: exists = %v, want %v", file, err == nil, want)
		}
	}

	// A state that says nothing about tabs leaves them.
	if got = write(nil); len(got.ExploreTabs) != 1 {
		t.Fatalf("nil tabs removed them: %v", got.ExploreTabs)
	}
	if m, _ := os.ReadFile(filepath.Join(dir, "garden.yml")); !strings.Contains(string(m), "explore: [sales]") {
		t.Fatalf("garden.yml lost the tab order:\n%s", m)
	}
	if got = write([]Node{}); got.ExploreTabs != nil {
		t.Fatalf("tabs left: %v", got.ExploreTabs)
	}
}
