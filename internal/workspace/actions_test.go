package workspace

import (
	"reflect"
	"testing"
)

func TestNodesFromActionsPerNodeType(t *testing.T) {
	exp := 10.0
	actions := []CanvasAction{
		{
			Type:        "table",
			NodeID:      "tbl_1",
			Name:        "orders",
			Columns:     []CanvasColumn{{Name: "id", Type: "BIGINT"}, {Name: "amount", Type: "DOUBLE"}},
			RowCount:    42,
			HasPosition: true,
			X:           10,
			Y:           20,
		},
		{
			Type:        "markdown",
			NodeID:      "md_1",
			Name:        "intro",
			Content:     "# Hello\n\nWorld",
			HasPosition: true,
			X:           0,
			Y:           0,
			Width:       320,
			Height:      180,
		},
		{
			Type:        "query",
			NodeID:      "q_1",
			Name:        "Totals",
			SQL:         "SELECT SUM(amount) AS total FROM orders",
			HasPosition: true,
			X:           100,
			Y:           200,
		},
		{
			Type:        "chart",
			NodeID:      "c_linked",
			Name:        "Linked Chart",
			SourceID:    "q_1",
			ChartType:   "lineY",
			XColumn:     "id",
			YColumn:     "total",
			ColorColumn: "region",
			LabelColumn: "label",
			HasPosition: true,
			X:           460,
			Y:           200,
		},
		{
			Type:        "chart",
			NodeID:      "c_inline",
			Name:        "Inline Chart",
			SQL:         "SELECT id, amount FROM orders",
			XColumn:     "id",
			YColumn:     "amount",
			HasPosition: true,
			X:           820,
			Y:           200,
		},
		{
			Type:        "test",
			NodeID:      "t_default",
			Name:        "No negatives",
			SQL:         "SELECT * FROM orders WHERE amount < 0",
			HasPosition: true,
			X:           100,
			Y:           500,
		},
		{
			Type:          "test",
			NodeID:        "t_custom",
			Name:          "Row count",
			SQL:           "SELECT * FROM orders",
			AssertionMode: "row_count",
			Operator:      ">=",
			ExpectedValue: &exp,
			Interval:      60,
			HasPosition:   true,
			X:             500,
			Y:             500,
		},
		{
			Type:        "data",
			NodeID:      "d_1",
			Name:        "orders_clean",
			Columns:     []CanvasColumn{{Name: "id", Type: "BIGINT"}},
			RowCount:    40,
			SourceID:    "q_1",
			SQL:         "SELECT id FROM orders",
			HasPosition: true,
			X:           10,
			Y:           700,
		},
		{
			Type:         "ingest",
			NodeID:       "i_1",
			Name:         "Feed",
			Mode:         "ingestion",
			URL:          "https://example.com/data.csv",
			TargetTable:  "orders",
			ConflictMode: "replace",
			Interval:     30,
			HasPosition:  true,
			X:            400,
			Y:            700,
		},
		{
			Type:             "exercise",
			NodeID:           "e_1",
			Name:             "Ex 1",
			SQL:              "SELECT * FROM orders",
			Content:          "Write a query",
			SuccessText:      "Great!",
			Checks:           []map[string]any{{"id": "chk1", "kind": "non_empty"}},
			RevealHintsAfter: 2,
			NextID:           "e_2",
			HasPosition:      true,
			X:                800,
			Y:                700,
		},
		{
			Type:        "section",
			NodeID:      "s_1",
			Name:        "Pipeline",
			HasPosition: true,
			X:           80,
			Y:           160,
			Width:       1100,
			Height:      420,
		},
		// Non-node UI action should be ignored.
		{Type: "fit_view", Name: "fit"},
	}

	nodes := NodesFromActions(actions)
	if len(nodes) != 11 {
		t.Fatalf("got %d nodes, want 11", len(nodes))
	}

	// Section was unshifted to the front so it sits behind its member nodes.
	if nodes[0]["kind"] != "section" || nodes[0]["id"] != "s_1" {
		t.Fatalf("first node = %v %v, want section s_1", nodes[0]["kind"], nodes[0]["id"])
	}

	byID := map[string]Node{}
	for _, n := range nodes {
		byID[str(n["id"])] = n
	}

	// table
	tbl := byID["tbl_1"]
	if tbl["kind"] != "table" || tbl["name"] != "orders" || tbl["x"] != 10.0 || tbl["y"] != 20.0 || tbl["rowCount"] != int64(42) {
		t.Errorf("table node = %+v", tbl)
	}
	wantCols := []any{
		map[string]any{"name": "id", "type": "BIGINT"},
		map[string]any{"name": "amount", "type": "DOUBLE"},
	}
	if !reflect.DeepEqual(tbl["columns"], wantCols) {
		t.Errorf("table columns = %#v, want %#v", tbl["columns"], wantCols)
	}
	if tbl["color"] != nodePalette[0] {
		t.Errorf("table color = %v, want %s", tbl["color"], nodePalette[0])
	}

	// markdown (including explicit x=0, y=0 and w/h)
	md := byID["md_1"]
	if md["kind"] != "markdown" || md["content"] != "# Hello\n\nWorld" || md["x"] != 0.0 || md["y"] != 0.0 || md["w"] != 320.0 || md["h"] != 180.0 {
		t.Errorf("markdown node = %+v", md)
	}

	// query
	q := byID["q_1"]
	if q["kind"] != "query" || q["sql"] != "SELECT SUM(amount) AS total FROM orders" || q["x"] != 100.0 || q["y"] != 200.0 {
		t.Errorf("query node = %+v", q)
	}

	// linked chart
	cl := byID["c_linked"]
	if cl["kind"] != "chart" || cl["sourceId"] != "q_1" || cl["chartType"] != "lineY" ||
		cl["xColumn"] != "id" || cl["yColumn"] != "total" || cl["colorColumn"] != "region" || cl["labelColumn"] != "label" {
		t.Errorf("linked chart = %+v", cl)
	}
	if _, hasSQL := cl["sql"]; hasSQL {
		t.Errorf("linked chart shouldn't set empty sql: %+v", cl)
	}

	// inline chart defaults chartType to barY
	ci := byID["c_inline"]
	if ci["chartType"] != "barY" || ci["sql"] != "SELECT id, amount FROM orders" {
		t.Errorf("inline chart = %+v", ci)
	}
	if _, hasSrc := ci["sourceId"]; hasSrc {
		t.Errorf("inline chart shouldn't set sourceId: %+v", ci)
	}

	// test (defaults to no_rows, interval 0)
	td := byID["t_default"]
	if td["kind"] != "test" || td["assertionMode"] != "no_rows" || td["interval"] != 0.0 {
		t.Errorf("default test = %+v", td)
	}

	// test (explicit assertion)
	tc := byID["t_custom"]
	if tc["assertionMode"] != "row_count" || tc["operator"] != ">=" || tc["expectedValue"] != 10.0 || tc["interval"] != 60.0 {
		t.Errorf("custom test = %+v", tc)
	}

	// data
	dn := byID["d_1"]
	if dn["kind"] != "data" || dn["sourceId"] != "q_1" || dn["sourceSql"] != "SELECT id FROM orders" || dn["rowCount"] != int64(40) {
		t.Errorf("data node = %+v", dn)
	}

	// ingest
	ing := byID["i_1"]
	if ing["kind"] != "ingest" || ing["mode"] != "ingestion" || ing["url"] != "https://example.com/data.csv" ||
		ing["targetTable"] != "orders" || ing["conflictMode"] != "replace" || ing["interval"] != 30.0 || ing["color"] != "#6366f1" {
		t.Errorf("ingest node = %+v", ing)
	}

	// exercise
	ex := byID["e_1"]
	if ex["kind"] != "exercise" || ex["prompt"] != "Write a query" || ex["successText"] != "Great!" ||
		ex["revealHintsAfter"] != 2 || ex["nextId"] != "e_2" || ex["color"] != "#f59e0b" {
		t.Errorf("exercise node = %+v", ex)
	}

	// section
	sec := byID["s_1"]
	if sec["kind"] != "section" || sec["name"] != "Pipeline" || sec["x"] != 80.0 || sec["y"] != 160.0 || sec["w"] != 1100.0 || sec["h"] != 420.0 {
		t.Errorf("section node = %+v", sec)
	}

	// Round-trip every converted node through Write + Read + Validate.
	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []Canvas{{ID: "tab_1", Name: "Main", Nodes: nodes}}}
	if err := Write(dir, st, WriteOptions{Name: "AllTypes"}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	probs, err := Validate(dir)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(probs) != 0 {
		t.Fatalf("Validate problems: %v", probs)
	}
	got, _, readProbs, err := Read(dir)
	if err != nil || len(readProbs) != 0 {
		t.Fatalf("Read: err=%v probs=%v", err, readProbs)
	}
	if len(got.Canvases[0].Nodes) != len(nodes) {
		t.Fatalf("read back %d nodes, want %d", len(got.Canvases[0].Nodes), len(nodes))
	}
	if got.Canvases[0].Nodes[0]["kind"] != "section" || got.Canvases[0].Nodes[0]["id"] != "s_1" {
		t.Errorf("section order lost after Write/Read: first node = %+v", got.Canvases[0].Nodes[0])
	}
}

func TestNodesFromActionsMutationsAndSectionMembership(t *testing.T) {
	actions := []CanvasAction{
		{Type: "section", NodeID: "sec_1", Name: "Analysis", HasPosition: true, X: 0, Y: 0, Width: 900, Height: 500, Color: "#334155"},
		{Type: "query", NodeID: "q_1", Name: "Sales", SQL: "SELECT 1", HasPosition: true, X: 40, Y: 60},
		{Type: "set_color", NodeID: "q_1", Name: "#ef4444"},
		{Type: "resize_node", NodeID: "q_1", Width: 420, Height: 260},
		{Type: "move_node", NodeID: "q_1", X: 50, Y: 80},
		{Type: "update_query", NodeID: "q_1", SQL: "SELECT 2", Name: "Updated Sales"},
		// Section without explicit size uses handleCanvasAction defaults (400x300).
		{Type: "section", NodeID: "sec_default", Name: "Default Size", HasPosition: true, X: 1000, Y: 0},
	}

	nodes := NodesFromActions(actions)
	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []Canvas{{ID: "tab_1", Name: "Main", Nodes: nodes}}}
	if err := Write(dir, st, WriteOptions{Name: "Mut"}); err != nil {
		t.Fatal(err)
	}
	got, _, probs, err := Read(dir)
	if err != nil || len(probs) != 0 {
		t.Fatalf("Read: err=%v probs=%v", err, probs)
	}
	byID := map[string]Node{}
	for _, n := range got.Canvases[0].Nodes {
		byID[str(n["id"])] = n
	}

	sec := byID["sec_1"]
	q := byID["q_1"]
	if q["name"] != "Updated Sales" || q["sql"] != "SELECT 2" || q["color"] != "#ef4444" {
		t.Errorf("mutated query = %+v", q)
	}
	qx, _ := num(q["x"])
	qy, _ := num(q["y"])
	qw, _ := num(q["w"])
	qh, _ := num(q["h"])
	if qx != 50 || qy != 80 || qw != 420 || qh != 260 {
		t.Errorf("query geometry = (%v,%v,%v,%v), want (50,80,420,260)", qx, qy, qw, qh)
	}
	// Geometric section membership: query center falls inside sec_1's bounds.
	sx, _ := num(sec["x"])
	sy, _ := num(sec["y"])
	sw, _ := num(sec["w"])
	sh, _ := num(sec["h"])
	cx, cy := qx+qw/2, qy+qh/2
	if sec["color"] != "#334155" || cx < sx || cx > sx+sw || cy < sy || cy > sy+sh {
		t.Errorf("query center (%v,%v) not inside section (%v,%v,%v,%v) color=%v", cx, cy, sx, sy, sw, sh, sec["color"])
	}

	sd := byID["sec_default"]
	sdw, _ := num(sd["w"])
	sdh, _ := num(sd["h"])
	if sdw != 400 || sdh != 300 {
		t.Errorf("default section size = %vx%v, want 400x300", sdw, sdh)
	}
}

func TestNodesFromActionsMatrixColumns(t *testing.T) {
	actions := []CanvasAction{
		{
			Type:          "chart",
			NodeID:        "c_matrix",
			Name:          "Metric Matrix",
			SQL:           "SELECT 1 AS a, 2 AS b, 3 AS c",
			ChartType:     "scatter-matrix",
			MatrixColumns: []string{"a", "b", "c"},
			HasPosition:   true,
			X:             40,
			Y:             80,
		},
	}

	nodes := NodesFromActions(actions)
	if len(nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(nodes))
	}
	if !reflect.DeepEqual(nodes[0]["matrixColumns"], []string{"a", "b", "c"}) {
		t.Fatalf("matrixColumns = %#v, want []string{\"a\", \"b\", \"c\"}", nodes[0]["matrixColumns"])
	}

	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []Canvas{{ID: "tab_1", Name: "Main", Nodes: nodes}}}
	if err := Write(dir, st, WriteOptions{Name: "Matrix"}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	probs, err := Validate(dir)
	if err != nil || len(probs) != 0 {
		t.Fatalf("Validate: err=%v probs=%v", err, probs)
	}
	got, _, readProbs, err := Read(dir)
	if err != nil || len(readProbs) != 0 {
		t.Fatalf("Read: err=%v probs=%v", err, readProbs)
	}
	if !reflect.DeepEqual(got.Canvases[0].Nodes[0]["matrixColumns"], []any{"a", "b", "c"}) {
		t.Errorf("round-tripped matrixColumns = %#v, want [a b c]", got.Canvases[0].Nodes[0]["matrixColumns"])
	}
}
