package workspace

import (
	"reflect"
	"testing"
)

// A card's connection has to survive a save to a folder: losing it would run
// the SQL against local tables.
func TestCardConnectionRoundTrip(t *testing.T) {
	on := &Connection{Catalog: "prod", Schema: "public"}
	nodes := NodesFromActions([]CanvasAction{
		{Type: "query", NodeID: "q", Name: "q", SQL: "SELECT 1", Connection: on},
		{Type: "chart", NodeID: "c", Name: "c", SQL: "SELECT 1", Connection: on},
		{Type: "test", NodeID: "t", Name: "t", SQL: "SELECT 1", Connection: on},
	})
	dir := t.TempDir()
	if err := Write(dir, State{Version: 2, ActiveCanvasID: "a", Canvases: []Canvas{{ID: "a", Name: "A", Nodes: nodes}}}, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	st, _, _, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"catalog": "prod", "schema": "public"}
	for _, n := range st.Canvases[0].Nodes {
		if !reflect.DeepEqual(n["connection"], want) {
			t.Errorf("%s: connection = %#v", n["kind"], n["connection"])
		}
	}
	if len(st.Canvases[0].Nodes) != 3 {
		t.Fatalf("nodes = %d", len(st.Canvases[0].Nodes))
	}
}

func TestCardConnectionCountsAsUse(t *testing.T) {
	nodes := NodesFromActions([]CanvasAction{{Type: "query", NodeID: "q", Name: "q", SQL: "SELECT * FROM sales", Connection: &Connection{Catalog: "warehouse", Schema: "public"}}})
	text := StateText(State{Canvases: []Canvas{{Nodes: nodes}}})
	if !(SavedConnection{Name: "warehouse", Type: "postgres"}).UsedBy(text) {
		t.Fatalf("not counted: %q", text)
	}
}
