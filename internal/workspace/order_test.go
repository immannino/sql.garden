package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManualOrderRoundTrip(t *testing.T) {
	for _, manual := range []bool{true, false} {
		dir := t.TempDir()
		st := State{Version: 2, ActiveCanvasID: "main", Canvases: []Canvas{{
			ID: "main", Name: "Main", ManualOrder: manual,
			Nodes: []Node{
				{"kind": "markdown", "id": "md_z", "name": "z", "x": 0.0, "y": 900.0, "content": "last on the canvas"},
				{"kind": "markdown", "id": "md_a", "name": "a", "x": 0.0, "y": 0.0, "content": "first on the canvas"},
			},
		}}}
		if err := Write(dir, st, WriteOptions{Name: "Test"}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "canvases", "main", "canvas.yml"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(b), "manual_order: true"); got != manual {
			t.Fatalf("manual=%v, canvas.yml:\n%s", manual, b)
		}
		back, _, _, err := Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		c := back.Canvases[0]
		if c.ManualOrder != manual || c.Nodes[0]["id"] != "md_z" {
			t.Fatalf("read back manual=%v, first %v", c.ManualOrder, c.Nodes[0]["id"])
		}
	}
}
