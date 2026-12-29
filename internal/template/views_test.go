package template

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
)

func TestExportKeepsViews(t *testing.T) {
	state := workspace.State{Version: 2, ActiveCanvasID: "main", Canvases: []workspace.Canvas{{
		ID: "main", Name: "Main",
		Views: []workspace.View{
			{
				ID: "v1", Name: "Report", Kind: "dashboard", Every: 60,
				Cards:  []string{"intro", "left_out", "t_1"},
				Beside: []string{"left_out", "t_1"},
				Widths: map[string]int{"t_1": 6, "left_out": 6},
			},
			{ID: "v2", Name: "Only ingest", Cards: []string{"left_out"}},
		},
		Nodes: []workspace.Node{
			{"kind": "markdown", "id": "intro", "name": "intro", "content": "read me first"},
			{"kind": "table", "id": "t_1", "name": "orders"},
			{"kind": "ingest", "id": "left_out", "name": "left_out"},
		},
	}}}

	cf, _, omitted := buildExportCanvas(state, nil, nil)
	want := []workspace.View{{
		ID: "v1", Name: "Report", Kind: "dashboard", Every: 60,
		Cards: []string{"intro", "t_1"}, Beside: []string{"t_1"},
		Show: map[string]string{}, Widths: map[string]int{"t_1": 6},
	}}
	if !reflect.DeepEqual(cf.Views, want) {
		t.Fatalf("views = %+v", cf.Views)
	}
	if !strings.Contains(strings.Join(omitted, "\n"), `View "Only ingest"`) {
		t.Fatalf("omitted = %v", omitted)
	}

	raw, err := json.Marshal(cf)
	if err != nil {
		t.Fatal(err)
	}
	read, _, _, probs := parseCanvas(raw)
	if len(probs) != 0 || len(read.Views) != 1 || read.Views[0].Name != "Report" {
		t.Fatalf("views = %+v, problems = %v", read.Views, probs)
	}
}

func TestViewProblems(t *testing.T) {
	_, _, _, probs := parseCanvas([]byte(`{
		"nodes": [{"type": "markdown", "nodeId": "a", "name": "a", "content": "x"}],
		"views": [
			{"id": "v", "name": "", "cards": ["nope"], "kind": "slides", "every": 1, "widths": {"nope": 20}, "sql": "x"},
			{"id": "v", "name": "Two", "cards": []}
		]
	}`))
	all := ""
	for _, p := range probs {
		all += p.Message + "\n"
	}
	for _, want := range []string{`unknown field "sql"`, "name is required", "kind must be", `"nope" isn't`, "must be 3 to 12", "every must be", `duplicate id "v"`, "cards needs"} {
		if !strings.Contains(all, want) {
			t.Errorf("no problem saying %q in:\n%s", want, all)
		}
	}
}
