package main

import (
	"encoding/json"

	"sql.garden/internal/workspace"
)

// The display settings of add_chart_node beyond its columns.

func stringListArg(v []string) map[string]any { return map[string]any{"type": "string", "enum": v} }

// The MCP server and the in-app assistant take the same settings.
func init() {
	for schemaKey, tools := range map[string][]map[string]any{"inputSchema": mcpToolDefs, "input_schema": anthropicTools} {
		for _, t := range tools {
			if t["name"] != "add_chart_node" {
				continue
			}
			props := t[schemaKey].(map[string]any)["properties"].(map[string]any)
			for k, v := range chartSettingProps() {
				props[k] = v
			}
		}
	}
}

// chartSettingProps is what both tool lists add to add_chart_node.
func chartSettingProps() map[string]any {
	str := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	format := stringListArg(workspace.TableFormats)
	format["description"] = "How values are formatted"
	return map[string]any{
		"chart_label": str("Caption under a number chart's value"),
		"true_text":   str("boolean: badge text when the value is truthy (default True)"),
		"false_text":  str("boolean: badge text otherwise (default False)"),
		"true_color":  str("boolean: badge colour when truthy, as #rrggbb"),
		"false_color": str("boolean: badge colour otherwise, as #rrggbb"),
		"conditions": map[string]any{"type": "array", "description": "conditional: rules checked top to bottom; the first match sets the badge", "items": map[string]any{
			"type": "object", "required": []string{"match", "label"}, "properties": map[string]any{
				"match": str("A comparison (>, >=, <, <=, !=, = N), contains/starts/ends X, an exact value, or * for anything"),
				"label": str("Badge text"),
				"color": str("Badge colour as #rrggbb (default grey)"),
			},
		}},
		"table_columns": map[string]any{"type": "array", "description": "table: settings for the columns that need any; unlisted columns show as they are. number: the value column's entry sets how the big figure is formatted", "items": map[string]any{
			"type": "object", "required": []string{"column"}, "properties": map[string]any{
				"column":          str("Result column name"),
				"label":           str("Heading to show instead"),
				"hidden":          map[string]any{"type": "boolean"},
				"format":          format,
				"decimals":        map[string]any{"type": "integer", "description": "Decimal places for number, currency and percent"},
				"currency_symbol": str("Default $"),
				"compact":         map[string]any{"type": "boolean", "description": "number and currency: shorten large values (1.2M)"},
				"date_pattern":    stringListArg(workspace.TableDates),
				"align":           stringListArg(workspace.TableAligns),
			},
		}},
	}
}

// chartSettings reads those arguments into action.
func chartSettings(input map[string]any, action *CanvasAction) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	// The input has the tool's other arguments too.
	set, err := workspace.ParseChartSettings(raw, false)
	if err != nil {
		return err
	}
	action.ChartLabel, action.TrueText, action.FalseText = set.ChartLabel, set.TrueText, set.FalseText
	action.TrueColor, action.FalseColor = set.TrueColor, set.FalseColor
	action.Conditions, action.TableColumnConfigs = set.Conditions, set.TableColumnConfigs
	return nil
}
