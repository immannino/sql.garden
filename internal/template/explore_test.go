package template

import (
	"encoding/json"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
)

func TestParseExplore(t *testing.T) {
	nodes := []workspace.CanvasAction{{Type: "query", NodeID: "q"}, {Type: "chart", NodeID: "c"}, {Type: "markdown", NodeID: "m"}, {Type: "section", NodeID: "s"}}
	tabs, probs := parseExplore(json.RawMessage(`[{"name":"Dash","dashboard":true,"rows":[["q","c"]]}]`), nodes)
	if len(probs) != 0 || len(tabs) != 1 || !tabs[0].Dashboard {
		t.Fatalf("tabs %v, problems %v", tabs, probs)
	}
	for _, bad := range []string{
		`{}`,
		`[{"name":"","rows":[["q"]]}]`,
		`[{"name":"x","rows":[]}]`,
		`[{"name":"x","rows":[[]]}]`,
		`[{"name":"x","rows":[["s"]]}]`,
		`[{"name":"x","rows":[["gone"]]}]`,
		`[{"name":"x","rows":[["q"]],"sql":"SELECT 1"}]`,
		`[{"name":"x","rows":[["` + strings.Repeat(`q","`, maxExplorePanes) + `q"]]}]`,
	} {
		if _, probs := parseExplore(json.RawMessage(bad), nodes); len(probs) == 0 {
			t.Errorf("accepted %s", bad)
		}
	}
}
