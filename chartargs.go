package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"sql.garden/internal/workspace"
)

// The display settings of add_chart_node beyond its columns.

var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

const defaultConditionColor = "#6b7280"

var (
	tableFormats = []string{"auto", "number", "currency", "percent", "date", "text"}
	tableAligns  = []string{"left", "center", "right"}
	tableDates   = []string{"date", "datetime", "iso", "us", "eu", "relative"}
)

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
	format := stringListArg(tableFormats)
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
		"table_columns": map[string]any{"type": "array", "description": "table: settings for the columns that need any; unlisted columns show as they are", "items": map[string]any{
			"type": "object", "required": []string{"column"}, "properties": map[string]any{
				"column":          str("Result column name"),
				"label":           str("Heading to show instead"),
				"hidden":          map[string]any{"type": "boolean"},
				"format":          format,
				"decimals":        map[string]any{"type": "integer", "description": "Decimal places for number, currency and percent"},
				"currency_symbol": str("Default $"),
				"date_pattern":    stringListArg(tableDates),
				"align":           stringListArg(tableAligns),
			},
		}},
	}
}

// chartSettings reads those arguments into action.
func chartSettings(input map[string]any, action *CanvasAction) error {
	text := func(key string) string { s, _ := input[key].(string); return s }
	action.ChartLabel, action.TrueText, action.FalseText = text("chart_label"), text("true_text"), text("false_text")
	action.TrueColor, action.FalseColor = text("true_color"), text("false_color")
	for key, c := range map[string]string{"true_color": action.TrueColor, "false_color": action.FalseColor} {
		if c != "" && !hexColor.MatchString(c) {
			return fmt.Errorf("%s must be a colour like #10b981", key)
		}
	}

	var args struct {
		Conditions []workspace.ChartCondition `json:"conditions"`
		Columns    []struct {
			Column         string `json:"column"`
			Label          string `json:"label"`
			Hidden         bool   `json:"hidden"`
			Format         string `json:"format"`
			Decimals       *int   `json:"decimals"`
			CurrencySymbol string `json:"currency_symbol"`
			DatePattern    string `json:"date_pattern"`
			Align          string `json:"align"`
		} `json:"table_columns"`
	}
	b, err := json.Marshal(map[string]any{"conditions": input["conditions"], "table_columns": input["table_columns"]})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &args); err != nil {
		return fmt.Errorf("conditions and table_columns must be lists of objects: %v", err)
	}
	for i, c := range args.Conditions {
		if strings.TrimSpace(c.Match) == "" {
			return fmt.Errorf("conditions[%d] needs a match", i)
		}
		if c.Color == "" {
			args.Conditions[i].Color = defaultConditionColor
		} else if !hexColor.MatchString(c.Color) {
			return fmt.Errorf("conditions[%d].color must be a colour like #10b981", i)
		}
	}
	action.Conditions = args.Conditions

	for i, c := range args.Columns {
		if c.Column == "" {
			return fmt.Errorf("table_columns[%d] needs a column", i)
		}
		for _, v := range []struct {
			key, value string
			allowed    []string
		}{{"format", c.Format, tableFormats}, {"align", c.Align, tableAligns}, {"date_pattern", c.DatePattern, tableDates}} {
			if v.value != "" && !slices.Contains(v.allowed, v.value) {
				return fmt.Errorf("table_columns[%d].%s must be one of %s", i, v.key, strings.Join(v.allowed, ", "))
			}
		}
		if c.Decimals != nil && (*c.Decimals < 0 || *c.Decimals > 20) {
			return fmt.Errorf("table_columns[%d].decimals must be 0 to 20", i)
		}
		if action.TableColumnConfigs == nil {
			action.TableColumnConfigs = map[string]workspace.TableColumn{}
		}
		action.TableColumnConfigs[c.Column] = workspace.TableColumn{
			Label: c.Label, Hidden: c.Hidden, FormatType: c.Format, Decimals: c.Decimals,
			CurrencySymbol: c.CurrencySymbol, DatePattern: c.DatePattern, Align: c.Align,
		}
	}
	return nil
}
