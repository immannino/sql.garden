package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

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

func (a *App) toolRenameColumn(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	table, _ := input["table"].(string)
	column, _ := input["column"].(string)
	newName, _ := input["new_name"].(string)
	newName = strings.TrimSpace(newName)
	if table == "" || column == "" || newName == "" {
		return "error: table, column and new_name are required"
	}
	if !a.tableExists(ctx, table) {
		return fmt.Sprintf("error: no table %q; only tables inside sql.garden can be changed", table)
	}
	cols, err := a.GetTableInfo(ctx, table)
	if err != nil {
		return "error: " + err.Error()
	}
	if !slices.ContainsFunc(cols, func(c ColumnInfo) bool { return strings.EqualFold(c.Name, column) }) {
		return fmt.Sprintf("error: table %q has no column %q", table, column)
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	if err := a.Exec(ctx, "ALTER TABLE "+quote(table)+" RENAME COLUMN "+quote(column)+" TO "+quote(newName)); err != nil {
		return "error: " + err.Error()
	}
	*actions = append(*actions, CanvasAction{Type: "rename_column", TargetTable: table, Column: column, NewName: newName})
	return fmt.Sprintf("Renamed column %q of %q to %q. SQL in cards isn't changed; update any that uses the old name.", column, table, newName)
}

var columnTypes = []string{"VARCHAR", "DOUBLE", "DECIMAL(18,2)", "BIGINT", "DATE", "TIMESTAMP", "BOOLEAN"}

func (a *App) toolSetColumnType(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	table, _ := input["table"].(string)
	column, _ := input["column"].(string)
	newType, _ := input["type"].(string)
	if !slices.Contains(columnTypes, newType) {
		return "error: type must be one of " + strings.Join(columnTypes, ", ")
	}
	if !a.tableExists(ctx, table) {
		return fmt.Sprintf("error: no table %q; only tables inside sql.garden can be changed", table)
	}
	cols, err := a.GetTableInfo(ctx, table)
	if err != nil {
		return "error: " + err.Error()
	}
	i := slices.IndexFunc(cols, func(c ColumnInfo) bool { return c.Name == column })
	if i < 0 {
		return fmt.Sprintf("error: table %q has no column %q", table, column)
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	// The same expression as lib/columns.ts defaultCastExpr.
	expr, using := "", ""
	if cols[i].Type == "VARCHAR" && (newType == "DOUBLE" || newType == "BIGINT" || strings.HasPrefix(newType, "DECIMAL")) {
		expr = "regexp_replace(" + quote(column) + `, '[$€£¥%,\s]', '', 'g')::` + newType
		using = " USING (" + expr + ")"
	}
	if err := a.Exec(ctx, "ALTER TABLE "+quote(table)+" ALTER COLUMN "+quote(column)+" TYPE "+newType+using); err != nil {
		return "error: " + err.Error()
	}
	*actions = append(*actions, CanvasAction{Type: "set_column_type", TargetTable: table, Column: column, NewType: newType, Expr: expr})
	return fmt.Sprintf("Column %q of %q is now %s.", column, table, newType)
}

// editToolDefs are the editing tools, for both lists.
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
		{"name": "rename_column", "description": "Rename a column of a table inside sql.garden. SQL in cards isn't changed, so update any that uses the old name.",
			schemaKey: map[string]any{"type": "object", "required": []string{"table", "column", "new_name"}, "properties": map[string]any{
				"table": str("Table name, from list_tables"), "column": str("The column's current name"), "new_name": str("Its new name")}}},
		{"name": "set_column_type", "description": "Change the type of a column of a table inside sql.garden. Text read as a number loses currency signs and commas; a value that still isn't one is an error.",
			schemaKey: map[string]any{"type": "object", "required": []string{"table", "column", "type"}, "properties": map[string]any{
				"table": str("Table name, from list_tables"), "column": str("Column name"),
				"type": map[string]any{"type": "string", "enum": columnTypes}}}},
		tool("remove_node", "Remove one card from its canvas, when the user asked for that. Cards holding data (tables) can't be removed this way.", map[string]any{}),
	}
}
