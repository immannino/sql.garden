package workspace

import "encoding/json"

// Chart settings an action can carry, named as the canvas stores them.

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
	DatePattern    string `json:"datePattern,omitempty"`
	Align          string `json:"align,omitempty"`
}

// asNodeValue turns a struct into the maps and lists a node holds, keyed as in JSON.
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
