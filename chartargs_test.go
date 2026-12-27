package main

import (
	"encoding/json"
	"testing"

	"sql.garden/internal/workspace"
)

// Settings an agent gives must reach the saved workspace, not just the window.
func TestChartSettingsReachTheWorkspace(t *testing.T) {
	var action CanvasAction
	action.Type, action.NodeID, action.Name, action.ChartType = "chart", "c1", "status", "conditional"
	err := chartSettings(map[string]any{
		"true_text":     "Up",
		"conditions":    []any{map[string]any{"match": "*", "label": "Down"}},
		"table_columns": []any{map[string]any{"column": "v", "hidden": true}},
	}, &action)
	if err != nil {
		t.Fatal(err)
	}
	// Sample and template files hold actions in the same shape.
	b, err := json.Marshal(action)
	if err != nil {
		t.Fatal(err)
	}
	var stored workspace.CanvasAction
	if err := json.Unmarshal(b, &stored); err != nil {
		t.Fatal(err)
	}
	n := workspace.NodesFromActions([]workspace.CanvasAction{stored})[0]
	if n["trueText"] != "Up" || len(n["conditions"].([]any)) != 1 || n["tableColumnConfigs"].(map[string]any)["v"].(map[string]any)["hidden"] != true {
		t.Fatalf("%#v", n)
	}
}
