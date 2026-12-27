package main

import (
	"context"
	"encoding/json"
	"fmt"

	"sql.garden/internal/workspace"
)

// Editing and removing cards over MCP and in the in-app assistant.

// canvasNodes is every card the calling window's workspace has, by id: what's
// saved, plus what was added since the last save.
func (a *App) canvasNodes(ctx context.Context) map[string]mcpNodeEntry {
	out := map[string]mcpNodeEntry{}
	if st := a.sess(ctx).store; st != nil {
		if raw, err := st.LoadCanvasState(); err == nil && raw != "" {
			var st workspace.State
			if json.Unmarshal([]byte(raw), &st) == nil {
				for _, canvas := range st.Canvases {
					for _, n := range canvas.Nodes {
						e := mcpNodeEntry{CanvasID: canvas.ID}
						e.ID, _ = n["id"].(string)
						e.Name, _ = n["name"].(string)
						e.Kind, _ = n["kind"].(string)
						if c, ok := n["connection"].(map[string]any); ok {
							catalog, _ := c["catalog"].(string)
							schema, _ := c["schema"].(string)
							e.Connection = &workspace.Connection{Catalog: catalog, Schema: schema}
						}
						out[e.ID] = e
					}
				}
			}
		}
	}
	a.mcpNodeRegistry.Range(func(k, v any) bool {
		e := v.(mcpNodeEntry)
		if saved, ok := out[e.ID]; ok && e.CanvasID == "" {
			e.CanvasID = saved.CanvasID
		}
		out[e.ID] = e
		return true
	})
	return out
}

// nodeOfKind finds the card an edit is for.
func (a *App) nodeOfKind(ctx context.Context, input map[string]any, kind string) (mcpNodeEntry, error) {
	id, _ := input["node_id"].(string)
	if id == "" {
		return mcpNodeEntry{}, fmt.Errorf("node_id is required")
	}
	e, ok := a.canvasNodes(ctx)[id]
	if !ok {
		return e, fmt.Errorf("there's no card %q (see list_canvas_nodes)", id)
	}
	if kind != "" && e.Kind != kind {
		return e, fmt.Errorf("%q is a %s card, not a %s card", id, e.Kind, kind)
	}
	return e, nil
}

func (a *App) toolUpdateChartNode(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	e, err := a.nodeOfKind(ctx, input, "chart")
	if err != nil {
		return "error: " + err.Error()
	}
	text := func(key string) string { s, _ := input[key].(string); return s }
	action := CanvasAction{
		Type: "update_chart", NodeID: e.ID, Name: text("name"), SQL: text("sql"), SourceID: text("source_id"),
		ChartType: text("chart_type"), XColumn: text("x_column"), YColumn: text("y_column"),
		ColorColumn: text("color_column"), LabelColumn: text("label_column"), MermaidCode: text("mermaid_code"),
		MatrixColumns: parseMatrixColumns(input["matrix_columns"]), Connection: connectionArg(input),
	}
	if err := chartSettings(input, &action); err != nil {
		return "error: " + err.Error()
	}
	if action.SQL != "" && action.SourceID != "" {
		return "error: give sql or source_id, not both"
	}
	// Only the fields given are changed, so there has to be one.
	b, err := json.Marshal(action)
	if err != nil {
		return "error: " + err.Error()
	}
	var given map[string]any
	if err := json.Unmarshal(b, &given); err != nil {
		return "error: " + err.Error()
	}
	for _, always := range []string{"type", "nodeId", "name"} {
		delete(given, always)
	}
	if len(given) == 0 && action.Name == "" {
		return "error: nothing to change: give at least one setting"
	}
	*actions = append(*actions, action)
	return fmt.Sprintf("Updated chart %q", e.ID)
}

func (a *App) toolUpdateMarkdownNode(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	e, err := a.nodeOfKind(ctx, input, "markdown")
	if err != nil {
		return "error: " + err.Error()
	}
	content, _ := input["content"].(string)
	name, _ := input["name"].(string)
	if content == "" && name == "" {
		return "error: nothing to change: give content or name"
	}
	*actions = append(*actions, CanvasAction{Type: "update_markdown", NodeID: e.ID, Content: content, Name: name})
	return fmt.Sprintf("Updated note %q", e.ID)
}

func (a *App) toolRemoveNode(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	e, err := a.nodeOfKind(ctx, input, "")
	if err != nil {
		return "error: " + err.Error()
	}
	if e.Kind == "table" || e.Kind == "data" {
		return fmt.Sprintf("error: %q holds data, so it's only removed from the app", e.ID)
	}
	a.mcpNodeRegistry.Delete(e.ID)
	*actions = append(*actions, CanvasAction{Type: "remove_node", NodeID: e.ID})
	return fmt.Sprintf("Removed %s card %q", e.Kind, e.ID)
}

// editToolDefs are the three tools, for both lists.
func editToolDefs(schemaKey string) []map[string]any {
	str := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	id := str("Card id, from list_canvas_nodes")
	tool := func(name, description string, props map[string]any) map[string]any {
		props["node_id"] = id
		return map[string]any{"name": name, "description": description,
			schemaKey: map[string]any{"type": "object", "properties": props, "required": []string{"node_id"}}}
	}
	chart := chartSettingProps()
	for k, v := range map[string]any{
		"name": str("New label"), "chart_type": str("One of add_chart_node's chart_type values"),
		"sql": str("New inline SQL; the chart stops following a query card"), "source_id": str("Query or data card to chart instead"),
		"x_column": str("X column"), "y_column": str("Y column"), "color_column": str("Colour column"), "label_column": str("Label column"),
		"mermaid_code": str("Mermaid source"), "matrix_columns": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"connection": str("Attached database for the inline SQL"), "connection_schema": str("Its schema"),
	} {
		chart[k] = v
	}
	return []map[string]any{
		tool("update_chart_node", "Change an existing chart card. Only the settings you give are changed.", chart),
		tool("update_markdown_node", "Change the text or label of an existing note.", map[string]any{"content": str("New markdown, replacing the old"), "name": str("New label")}),
		tool("remove_node", "Remove one card from its canvas, when the user asked for that. Cards holding data (tables) can't be removed this way.", map[string]any{}),
	}
}
