package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func findToolDef(defs []map[string]any, name string) map[string]any {
	for _, d := range defs {
		if d["name"] == name {
			return d
		}
	}
	return nil
}

func TestAddChartNodeSchemaSynced(t *testing.T) {
	mcpTool := findToolDef(mcpToolDefs, "add_chart_node")
	aiTool := findToolDef(anthropicTools, "add_chart_node")
	if mcpTool == nil || aiTool == nil {
		t.Fatal("add_chart_node missing from mcpToolDefs or anthropicTools")
	}

	mcpSchema := mcpTool["inputSchema"].(map[string]any)
	aiSchema := aiTool["input_schema"].(map[string]any)

	mcpProps := mcpSchema["properties"].(map[string]any)
	aiProps := aiSchema["properties"].(map[string]any)

	mcpCT := mcpProps["chart_type"].(map[string]any)
	aiCT := aiProps["chart_type"].(map[string]any)

	if !reflect.DeepEqual(mcpCT["enum"], aiCT["enum"]) {
		t.Fatalf("chart_type enum mismatch:\nmcp: %v\nai:  %v", mcpCT["enum"], aiCT["enum"])
	}
	if mcpCT["description"] != aiCT["description"] {
		t.Fatalf("chart_type description mismatch:\nmcp: %q\nai:  %q", mcpCT["description"], aiCT["description"])
	}

	enumVals := mcpCT["enum"].([]string)
	wantTypes := []string{
		"barY", "barX", "lineY", "areaY", "dot", "cell", "pie", "donut",
		"histogram", "boxplot", "sankey", "waterfall", "heatmap", "scatter-matrix",
		"number", "boolean", "conditional", "mermaid", "table",
	}
	if !reflect.DeepEqual(enumVals, wantTypes) {
		t.Fatalf("chart_type enum = %v, want %v", enumVals, wantTypes)
	}

	for label, props := range map[string]map[string]any{"mcp": mcpProps, "ai": aiProps} {
		if _, ok := props["mermaid_code"]; !ok {
			t.Errorf("%s add_chart_node missing mermaid_code property", label)
		}
		if _, ok := props["matrix_columns"]; !ok {
			t.Errorf("%s add_chart_node missing matrix_columns property", label)
		}
	}
	if !reflect.DeepEqual(mcpProps["matrix_columns"], aiProps["matrix_columns"]) {
		t.Fatalf("matrix_columns schema mismatch:\nmcp: %#v\nai:  %#v", mcpProps["matrix_columns"], aiProps["matrix_columns"])
	}

	wantRequired := []string{"name", "chart_type"}
	if !reflect.DeepEqual(mcpSchema["required"], wantRequired) {
		t.Errorf("mcp required = %v, want %v", mcpSchema["required"], wantRequired)
	}
	if !reflect.DeepEqual(aiSchema["required"], wantRequired) {
		t.Errorf("ai required = %v, want %v", aiSchema["required"], wantRequired)
	}
}

func TestExecToolAddChartNodeNewTypes(t *testing.T) {
	ctx := context.Background()

	t.Run("histogram requires x_column", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":       "Bad Hist",
			"sql":        "SELECT 1 AS v",
			"chart_type": "histogram",
		}, &actions)
		if !strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("expected error, got %q", resp)
		}
		if len(actions) != 0 {
			t.Fatalf("expected 0 actions on error, got %d", len(actions))
		}

		resp = a.execTool(ctx, "add_chart_node", map[string]any{
			"name":       "Good Hist",
			"sql":        "SELECT 1 AS v",
			"chart_type": "histogram",
			"x_column":   "v",
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		if len(actions) != 1 || actions[0].ChartType != "histogram" || actions[0].XColumn != "v" {
			t.Fatalf("unexpected action: %+v", actions)
		}
	})

	t.Run("boxplot requires y_column, optional x_column", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":       "Bad Box",
			"sql":        "SELECT 'a' AS grp, 1 AS val",
			"chart_type": "boxplot",
			"x_column":   "grp",
		}, &actions)
		if !strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("expected error, got %q", resp)
		}
		if len(actions) != 0 {
			t.Fatalf("expected 0 actions on error, got %d", len(actions))
		}

		resp = a.execTool(ctx, "add_chart_node", map[string]any{
			"name":       "Single Box",
			"sql":        "SELECT 1 AS val",
			"chart_type": "boxplot",
			"y_column":   "val",
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		if len(actions) != 1 || actions[0].ChartType != "boxplot" || actions[0].YColumn != "val" || actions[0].XColumn != "" {
			t.Fatalf("unexpected action: %+v", actions)
		}
	})

	t.Run("sankey requires x_column and y_column", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		for _, tc := range []map[string]any{
			{"name": "No Y", "sql": "SELECT 'a' s, 'b' t, 5 w", "chart_type": "sankey", "x_column": "s"},
			{"name": "No X", "sql": "SELECT 'a' s, 'b' t, 5 w", "chart_type": "sankey", "y_column": "t"},
		} {
			resp := a.execTool(ctx, "add_chart_node", tc, &actions)
			if !strings.Contains(strings.ToLower(resp), "error") {
				t.Fatalf("case %v: expected error, got %q", tc["name"], resp)
			}
		}
		if len(actions) != 0 {
			t.Fatalf("expected 0 actions on error, got %d", len(actions))
		}

		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":         "Funnel",
			"sql":          "SELECT 'a' AS src, 'b' AS dst, 10 AS weight",
			"chart_type":   "sankey",
			"x_column":     "src",
			"y_column":     "dst",
			"color_column": "weight",
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		if len(actions) != 1 || actions[0].ChartType != "sankey" || actions[0].ColorColumn != "weight" {
			t.Fatalf("unexpected action: %+v", actions)
		}
	})

	t.Run("table requires no columns", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":       "Summary Table",
			"sql":        "SELECT 1 AS a, 2 AS b",
			"chart_type": "table",
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		if len(actions) != 1 || actions[0].ChartType != "table" {
			t.Fatalf("unexpected action: %+v", actions)
		}
	})

	t.Run("mermaid requires mermaid_code and omits sql/source_id", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		for _, tc := range []map[string]any{
			{"name": "Missing", "chart_type": "mermaid"},
			{"name": "Blank", "chart_type": "mermaid", "mermaid_code": "   \n  "},
		} {
			resp := a.execTool(ctx, "add_chart_node", tc, &actions)
			if !strings.Contains(strings.ToLower(resp), "error") {
				t.Fatalf("case %v: expected error, got %q", tc["name"], resp)
			}
		}
		if len(actions) != 0 {
			t.Fatalf("expected 0 actions on error, got %d", len(actions))
		}

		code := "graph LR\n  A --> B"
		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":         "Pipeline",
			"chart_type":   "mermaid",
			"mermaid_code": code,
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		if len(actions) != 1 || actions[0].ChartType != "mermaid" || actions[0].MermaidCode != code {
			t.Fatalf("unexpected action: %+v", actions)
		}

		raw, err := json.Marshal(actions[0])
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if m["mermaidCode"] != code {
			t.Fatalf("expected json key mermaidCode=%q, got %v", code, m["mermaidCode"])
		}
	})

	t.Run("scatter-matrix requires at least 2 distinct matrix_columns", func(t *testing.T) {
		a := &App{}
		var actions []CanvasAction
		for _, tc := range []map[string]any{
			{"name": "Missing", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix"},
			{"name": "Empty", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix", "matrix_columns": []any{}},
			{"name": "One", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix", "matrix_columns": []any{"a"}},
			{"name": "Duplicates", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix", "matrix_columns": []any{"a", "a"}},
			{"name": "Trimmed Duplicates", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix", "matrix_columns": []any{"a", " a "}},
			{"name": "Blank Second", "sql": "SELECT 1 AS a, 2 AS b", "chart_type": "scatter-matrix", "matrix_columns": []any{"a", "   "}},
		} {
			resp := a.execTool(ctx, "add_chart_node", tc, &actions)
			if !strings.Contains(strings.ToLower(resp), "error") || !strings.Contains(resp, "matrix_columns") {
				t.Fatalf("case %v: expected error naming matrix_columns, got %q", tc["name"], resp)
			}
		}
		if len(actions) != 0 {
			t.Fatalf("expected 0 actions on error, got %d", len(actions))
		}

		resp := a.execTool(ctx, "add_chart_node", map[string]any{
			"name":           "Metric Matrix",
			"sql":            "SELECT 1 AS a, 2 AS b, 3 AS c",
			"chart_type":     "scatter-matrix",
			"matrix_columns": []any{"a", "b", "c"},
		}, &actions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error: %q", resp)
		}
		wantCols := []string{"a", "b", "c"}
		if len(actions) != 1 || actions[0].ChartType != "scatter-matrix" || !reflect.DeepEqual(actions[0].MatrixColumns, wantCols) {
			t.Fatalf("unexpected action: %+v", actions)
		}

		raw, err := json.Marshal(actions[0])
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(m["matrixColumns"], []any{"a", "b", "c"}) {
			t.Fatalf("expected json key matrixColumns=[a b c], got %#v", m["matrixColumns"])
		}

		// Other chart types ignore matrix_columns.
		var otherActions []CanvasAction
		resp = a.execTool(ctx, "add_chart_node", map[string]any{
			"name":           "Bar Ignoring Matrix",
			"sql":            "SELECT 'x' AS k, 1 AS v",
			"chart_type":     "barY",
			"x_column":       "k",
			"y_column":       "v",
			"matrix_columns": []any{"only_one"},
		}, &otherActions)
		if strings.Contains(strings.ToLower(resp), "error") {
			t.Fatalf("unexpected error for barY with matrix_columns: %q", resp)
		}
		if len(otherActions) != 1 || len(otherActions[0].MatrixColumns) != 0 {
			t.Fatalf("expected barY to ignore matrix_columns, got %+v", otherActions)
		}
	})
}

// The schema can't say which columns each chart type needs, so execTool does:
// a chart without them would show an empty card.
func TestAddChartNodeRequiresColumnsPerType(t *testing.T) {
	a := newTestApp(t)
	for _, c := range []struct {
		chartType, x, y string
		ok              bool
	}{
		{"barY", "k", "v", true}, {"barY", "k", "", false}, {"lineY", "", "v", false}, {"pie", "k", "", false},
		{"number", "", "v", true}, {"number", "v", "", false},
		{"boolean", "", "v", true}, {"boolean", "v", "", false},
		{"conditional", "", "v", true}, {"conditional", "v", "", false},
		{"scatter-matrix", "", "", false}, {"table", "", "", true},
	} {
		var actions []CanvasAction
		resp := a.execTool(bg, "add_chart_node", map[string]any{
			"name": "c", "sql": "SELECT 1", "chart_type": c.chartType, "x_column": c.x, "y_column": c.y,
		}, &actions)
		if ok := len(actions) == 1; ok != c.ok {
			t.Errorf("%s x=%q y=%q: added=%v, want %v (%s)", c.chartType, c.x, c.y, ok, c.ok, resp)
		}
	}
}
