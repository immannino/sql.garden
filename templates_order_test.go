package main

import (
	"testing"

	"sql.garden/internal/workspace"
)

func TestArrangeActions(t *testing.T) {
	actions := []workspace.CanvasAction{{NodeID: "table"}, {NodeID: "unlisted"}, {NodeID: "intro"}}
	if arrangeActions(actions, nil) {
		t.Fatal("no order means the layout decides")
	}
	if !arrangeActions(actions, []string{"intro", "table"}) {
		t.Fatal("an order should be reported")
	}
	got := []string{actions[0].NodeID, actions[1].NodeID, actions[2].NodeID}
	if got[0] != "intro" || got[1] != "table" || got[2] != "unlisted" {
		t.Fatalf("order = %v", got)
	}
}
