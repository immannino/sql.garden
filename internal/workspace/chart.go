package workspace

// A chart's display settings, as agents and the CLI give them (snake_case) and
// as a node stores them.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ChartTypes are the values a chart node's chartType takes.
var ChartTypes = []string{"barY", "barX", "lineY", "areaY", "dot", "cell", "pie", "donut", "histogram", "boxplot", "sankey", "waterfall", "heatmap", "scatter-matrix", "number", "boolean", "conditional", "mermaid", "table"}

// ChartCondition is one rule of a conditional (status) chart.
type ChartCondition struct {
	Match string `json:"match"`
	Label string `json:"label"`
	Color string `json:"color"`
}

// TableColumn is how a table chart shows one column.
type TableColumn struct {
	Label          string `json:"label,omitempty"`
	Hidden         bool   `json:"hidden,omitempty"`
	FormatType     string `json:"formatType,omitempty"`
	Decimals       *int   `json:"decimals,omitempty"`
	CurrencySymbol string `json:"currencySymbol,omitempty"`
	Compact        bool   `json:"compact,omitempty"`
	DatePattern    string `json:"datePattern,omitempty"`
	Align          string `json:"align,omitempty"`
}

// ChartSettings are what a chart can set beyond its source and columns.
type ChartSettings struct {
	ChartLabel         string
	TrueText           string
	FalseText          string
	TrueColor          string
	FalseColor         string
	Conditions         []ChartCondition
	TableColumnConfigs map[string]TableColumn
}

// The values a table column's settings take.
var (
	TableFormats = []string{"auto", "number", "currency", "percent", "date", "text"}
	TableAligns  = []string{"left", "center", "right"}
	TableDates   = []string{"date", "datetime", "iso", "us", "eu", "relative"}
)

var hexColor = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

const defaultConditionColor = "#6b7280"

type chartSettingArgs struct {
	ChartLabel string           `json:"chart_label"`
	TrueText   string           `json:"true_text"`
	FalseText  string           `json:"false_text"`
	TrueColor  string           `json:"true_color"`
	FalseColor string           `json:"false_color"`
	Conditions []ChartCondition `json:"conditions"`
	Columns    []struct {
		Column         string `json:"column"`
		Label          string `json:"label"`
		Hidden         bool   `json:"hidden"`
		Format         string `json:"format"`
		Decimals       *int   `json:"decimals"`
		CurrencySymbol string `json:"currency_symbol"`
		Compact        bool   `json:"compact"`
		DatePattern    string `json:"date_pattern"`
		Align          string `json:"align"`
	} `json:"table_columns"`
}

// ParseChartSettings reads and checks settings given as a JSON object. With
// strict, a key it doesn't know is an error.
func ParseChartSettings(raw []byte, strict bool) (ChartSettings, error) {
	var args chartSettingArgs
	dec := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&args); err != nil {
		return ChartSettings{}, fmt.Errorf("chart settings: %v", err)
	}
	out := ChartSettings{ChartLabel: args.ChartLabel, TrueText: args.TrueText, FalseText: args.FalseText,
		TrueColor: args.TrueColor, FalseColor: args.FalseColor}
	for key, c := range map[string]string{"true_color": out.TrueColor, "false_color": out.FalseColor} {
		if c != "" && !hexColor.MatchString(c) {
			return out, fmt.Errorf("%s must be a colour like #10b981", key)
		}
	}
	for i, c := range args.Conditions {
		if strings.TrimSpace(c.Match) == "" {
			return out, fmt.Errorf("conditions[%d] needs a match", i)
		}
		if c.Color == "" {
			args.Conditions[i].Color = defaultConditionColor
		} else if !hexColor.MatchString(c.Color) {
			return out, fmt.Errorf("conditions[%d].color must be a colour like #10b981", i)
		}
	}
	out.Conditions = args.Conditions

	for i, c := range args.Columns {
		if c.Column == "" {
			return out, fmt.Errorf("table_columns[%d] needs a column", i)
		}
		for _, v := range []struct {
			key, value string
			allowed    []string
		}{{"format", c.Format, TableFormats}, {"align", c.Align, TableAligns}, {"date_pattern", c.DatePattern, TableDates}} {
			if v.value != "" && !slices.Contains(v.allowed, v.value) {
				return out, fmt.Errorf("table_columns[%d].%s must be one of %s", i, v.key, strings.Join(v.allowed, ", "))
			}
		}
		if c.Decimals != nil && (*c.Decimals < 0 || *c.Decimals > 20) {
			return out, fmt.Errorf("table_columns[%d].decimals must be 0 to 20", i)
		}
		if out.TableColumnConfigs == nil {
			out.TableColumnConfigs = map[string]TableColumn{}
		}
		out.TableColumnConfigs[c.Column] = TableColumn{
			Label: c.Label, Hidden: c.Hidden, FormatType: c.Format, Decimals: c.Decimals,
			CurrencySymbol: c.CurrencySymbol, Compact: c.Compact, DatePattern: c.DatePattern, Align: c.Align,
		}
	}
	return out, nil
}

// Apply sets on a chart node the settings that were given.
func (s ChartSettings) Apply(n Node) {
	for key, v := range map[string]string{
		"chartLabel": s.ChartLabel, "trueText": s.TrueText, "falseText": s.FalseText,
		"trueColor": s.TrueColor, "falseColor": s.FalseColor,
	} {
		if v != "" {
			n[key] = v
		}
	}
	if len(s.Conditions) > 0 {
		n["conditions"] = asNodeValue(s.Conditions)
	}
	if len(s.TableColumnConfigs) > 0 {
		n["tableColumnConfigs"] = asNodeValue(s.TableColumnConfigs)
	}
}

// asNodeValue turns a struct into the maps and lists a node holds, keyed as in
// JSON.
func asNodeValue(v any) any {
	var out any
	b, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		return nil // these types always marshal
	}
	return out
}
