package template

import (
	"slices"
	"testing"

	"sql.garden/internal/workspace"
)

func TestExportKeepsAnArrangedOrder(t *testing.T) {
	state := workspace.State{Version: 2, ActiveCanvasID: "main", Canvases: []workspace.Canvas{{
		ID: "main", Name: "Main",
		Nodes: []workspace.Node{
			{"kind": "markdown", "id": "intro", "name": "intro", "content": "read me first"},
			{"kind": "table", "id": "t_1", "name": "orders"},
			{"kind": "ingest", "id": "left_out", "name": "left_out"},
		},
	}}}

	cf, _, _ := buildExportCanvas(state, nil, nil)
	if len(cf.Order) != 0 {
		t.Fatalf("a canvas that follows its layout has no order, got %v", cf.Order)
	}

	state.Canvases[0].ManualOrder = true
	cf, _, _ = buildExportCanvas(state, nil, nil)
	if !slices.Equal(cf.Order, []string{"intro", "t_1"}) {
		t.Fatalf("order = %v", cf.Order)
	}
}
