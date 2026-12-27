package workspace

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChartSettingsSurviveAWrite(t *testing.T) {
	two := 2
	nodes := NodesFromActions([]CanvasAction{{
		Type: "chart", NodeID: "c1", Name: "c", ChartType: "table", SQL: "SELECT 1 AS v", TrueText: "Up",
		Conditions:         []ChartCondition{{Match: "*", Label: "Down", Color: "#000000"}},
		TableColumnConfigs: map[string]TableColumn{"v": {FormatType: "currency", CurrencySymbol: "€", Decimals: &two}},
	}})
	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "a", Canvases: []Canvas{{ID: "a", Name: "A", Nodes: nodes}}}
	if err := Write(dir, st, WriteOptions{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	got, _, probs, err := Read(dir)
	if err != nil || len(probs) != 0 {
		t.Fatal(err, probs)
	}
	b, _ := json.Marshal(got.Canvases[0].Nodes[0])
	for _, want := range []string{`"trueText":"Up"`, `"label":"Down"`, `"formatType":"currency"`, `"currencySymbol":"€"`, `"decimals":2`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s missing from %s", want, b)
		}
	}
}
