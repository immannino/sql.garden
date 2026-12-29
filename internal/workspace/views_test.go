package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestViewsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	views := []View{
		{ID: "view_1", Name: "On-call", Cards: []string{"md_b", "md_a"}, Show: map[string]string{"md_a": "result"}},
		{ID: "view_2", Name: "Empty", Cards: []string{}},
		{ID: "view_3", Name: "Board", Cards: []string{"md_a", "md_b"}, Kind: "dashboard", Beside: []string{"md_b"}, Widths: map[string]int{"md_a": 8, "md_b": 4}, Every: 60},
	}
	st := State{Version: 2, ActiveCanvasID: "main", Canvases: []Canvas{{
		ID: "main", Name: "Main", Views: views,
		Nodes: []Node{
			{"kind": "markdown", "id": "md_a", "name": "a", "x": 0.0, "y": 0.0, "content": "a"},
			{"kind": "markdown", "id": "md_b", "name": "b", "x": 0.0, "y": 900.0, "content": "b"},
		},
	}}}
	if err := Write(dir, st, WriteOptions{Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	got, _, probs, err := Read(dir)
	if err != nil || len(probs) != 0 {
		t.Fatal(err, probs)
	}
	if !reflect.DeepEqual(got.Canvases[0].Views, views) {
		t.Errorf("views = %#v", got.Canvases[0].Views)
	}

	// A view with no name is reported and left out.
	path := filepath.Join(dir, "canvases", "main", "canvas.yml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), "name: On-call", "name: \"\"", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, probs, err = Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Canvases[0].Views) != 2 || len(probs) != 1 {
		t.Errorf("views = %#v, problems = %v", got.Canvases[0].Views, probs)
	}
}
