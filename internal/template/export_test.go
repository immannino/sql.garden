package template

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

func TestExportSanitizesNamesAndStripsSensitiveData(t *testing.T) {
	dir := t.TempDir()
	state := workspace.State{
		Version:        2,
		ActiveCanvasID: "active",
		Canvases: []workspace.Canvas{
			{
				ID:   "other",
				Name: "Other",
				Nodes: []workspace.Node{
					{"kind": "query", "id": "q_other", "name": "Other Query", "sql": "SELECT 99"},
				},
			},
			{
				ID:   "active",
				Name: "Main",
				Nodes: []workspace.Node{
					{"kind": "table", "id": "t_1", "name": "../dir/sales", "x": 10.0, "y": 20.0},
					{
						"kind":             "data",
						"id":               "d_1",
						"name":             "clean_orders",
						"x":                300.0,
						"y":                20.0,
						"sourceId":         "q_1",
						"sourceSql":        "SELECT * FROM secret_prod.orders",
						"sourceConnection": map[string]any{"catalog": "prod_pg", "schema": ""},
					},
					{
						"kind":       "query",
						"id":         "q_1",
						"name":       "Revenue",
						"sql":        "SELECT sum(amount) AS total FROM clean_orders",
						"connection": map[string]any{"catalog": "prod_pg", "schema": "public"},
						"asTable":    true,
						"file":       "queries/revenue.sql",
						"x":          10.0,
						"y":          200.0,
					},
					{
						"kind":       "chart",
						"id":         "c_1",
						"name":       "Revenue Chart",
						"sourceId":   "q_1",
						"sql":        "SELECT 'stale'",
						"chartType":  "barY",
						"xColumn":    "total",
						"yColumn":    "total",
						"connection": map[string]any{"catalog": "prod_pg", "schema": ""},
						"x":          400.0,
						"y":          200.0,
						"w":          360.0,
						"h":          240.0,
						"chartLabel": "Total",
						"conditions": []map[string]any{{"match": ">0", "label": "Up", "color": "#10b981"}},
						"tableColumnConfigs": map[string]any{
							"total": map[string]any{"formatType": "currency", "currencySymbol": "$", "decimals": 2},
						},
					},
					{
						"kind":          "test",
						"id":            "test_1",
						"name":          "No negative amounts",
						"sql":           "SELECT * FROM clean_orders WHERE amount < 0",
						"assertionMode": "no_rows",
						"connection":    map[string]any{"catalog": "prod_pg", "schema": ""},
						"x":             10.0,
						"y":             500.0,
					},
					{
						"kind":             "exercise",
						"id":               "ex_1",
						"name":             "First Exercise",
						"sql":              "SELECT 1",
						"prompt":           "Count the rows in clean_orders.",
						"successText":      "Well done!",
						"revealHintsAfter": 2,
						"checks": []map[string]any{
							{"id": "chk1", "kind": "set_match", "label": "Matches", "feedbackOnFail": "Try again", "referenceSql": "SELECT count(*) FROM clean_orders"},
						},
						"x": 400.0,
						"y": 500.0,
					},
					{
						"kind":        "ingest",
						"id":          "ing_1",
						"name":        "Secret Feed",
						"mode":        "ingestion",
						"url":         "https://secret-token@internal.corp/feed.csv",
						"targetTable": "clean_orders",
						"x":           700.0,
						"y":           20.0,
					},
					{
						"kind":    "markdown",
						"id":      "md_1",
						"name":    "Notes",
						"content": "# Welcome",
						"x":       0.0,
						"y":       0.0,
					},
					{
						"kind":  "section",
						"id":    "sec_1",
						"name":  "Overview",
						"x":     -20.0,
						"y":     -20.0,
						"w":     800.0,
						"h":     600.0,
						"color": "#6366f1",
					},
				},
			},
		},
	}

	var exportedRawTables []string
	writeCSV := func(tableName, destPath string) error {
		exportedRawTables = append(exportedRawTables, tableName)
		return os.WriteFile(destPath, []byte("id,amount\n1,100\n"), 0o644)
	}

	res, err := Export(dir, ExportOptions{
		Title:       "Sales Overview",
		Description: "Monthly sales and order totals.",
		Author:      "Ada Lovelace",
		License:     "CC-BY-4.0",
		State:       state,
		ParamCards:  []string{"Revenue"},
		Explore: []workspace.ExploreLayout{
			{Name: "Dashboard", Dashboard: true, Rows: [][]string{{"q_1", "c_1", "md_1", "q_other"}, {"ing_1"}}},
			{Name: "Only Non-Exported", Rows: [][]string{{"ing_1", "q_other"}}},
		},
	}, writeCSV, nil)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if !res.Check.Valid() {
		t.Fatalf("template.Check failed: %v", res.Check.Problems)
	}
	if res.Tables != 2 {
		t.Fatalf("got %d tables, want 2 (table + data card)", res.Tables)
	}
	if res.Nodes != 6 {
		t.Fatalf("got %d nodes, want 6 (query, chart, test, exercise, markdown, section)", res.Nodes)
	}
	if res.Explore != 1 {
		t.Fatalf("got %d explore tabs, want 1", res.Explore)
	}

	// Verify raw table names were passed to writeCSV so DuckDB finds them.
	if len(exportedRawTables) != 2 || exportedRawTables[0] != "../dir/sales" || exportedRawTables[1] != "clean_orders" {
		t.Fatalf("exportedRawTables = %v", exportedRawTables)
	}

	// Read canvas.json and check sanitization and stripped fields.
	rawCanvas, err := os.ReadFile(filepath.Join(dir, "canvas.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(rawCanvas)
	for _, forbidden := range []string{"secret-token", "internal.corp", "prod_pg", "queries/revenue.sql", "../dir/sales", "secret_prod", "stale", "q_other"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("canvas.json leaked forbidden string %q:\n%s", forbidden, text)
		}
	}

	var cf sampledata.CanvasFile
	if err := json.Unmarshal(rawCanvas, &cf); err != nil {
		t.Fatal(err)
	}
	if cf.Tables[0].Name != "dir_sales" || cf.Tables[0].File != "dir_sales.csv" {
		t.Errorf("table[0] = %+v, want sanitized name dir_sales / dir_sales.csv", cf.Tables[0])
	}
	if cf.Tables[1].Name != "clean_orders" || cf.Tables[1].File != "clean_orders.csv" || cf.Tables[1].NodeID != "d_1" {
		t.Errorf("table[1] = %+v, want data card converted to ordinary table", cf.Tables[1])
	}
	if len(cf.Explore) != 1 || cf.Explore[0].Name != "Dashboard" || !cf.Explore[0].Dashboard ||
		len(cf.Explore[0].Rows) != 1 || len(cf.Explore[0].Rows[0]) != 3 ||
		cf.Explore[0].Rows[0][0] != "q_1" || cf.Explore[0].Rows[0][1] != "c_1" || cf.Explore[0].Rows[0][2] != "md_1" {
		t.Errorf("explore = %+v", cf.Explore)
	}

	// Verify README.md exists and has no secrets/paths.
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "# Sales Overview") || !strings.Contains(string(readme), "Ada Lovelace") {
		t.Errorf("unexpected README.md:\n%s", readme)
	}
	if strings.Contains(string(readme), "../dir/sales") || strings.Contains(string(readme), "prod_pg") {
		t.Errorf("README.md leaked unsafe content:\n%s", readme)
	}

	// Verify Omitted lists every category of omitted items.
	omittedJoined := strings.Join(res.Omitted, "\n")
	for _, want := range []string{
		"1 other canvas tab",
		`Server connection on data card "clean_orders"`,
		`Server connection on query "Revenue"`,
		`Server connection on chart "Revenue Chart"`,
		`Server connection on test "No negative amounts"`,
		`Ingest card "Secret Feed"`,
		`Query-variable values on "Revenue"`,
	} {
		if !strings.Contains(omittedJoined, want) {
			t.Errorf("omitted missing %q; got:\n%s", want, omittedJoined)
		}
	}
}

func TestExportRejectsNonEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "existing.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Export(dir, ExportOptions{
		Title:       "T",
		Description: "D",
		Author:      "A",
		License:     "MIT",
	}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "empty folder") {
		t.Fatalf("got err=%v, want empty folder error", err)
	}
}

func TestExportEnforcesSizeLimitAndReportsTable(t *testing.T) {
	t.Run("single table over 5 MB", func(t *testing.T) {
		dir := t.TempDir()
		state := workspace.State{
			Version:        2,
			ActiveCanvasID: "main",
			Canvases: []workspace.Canvas{{
				ID:   "main",
				Name: "Main",
				Nodes: []workspace.Node{
					{"kind": "table", "id": "t1", "name": "huge_events", "x": 0.0, "y": 0.0},
				},
			}},
		}
		writeCSV := func(_ string, dest string) error {
			return os.WriteFile(dest, make([]byte, MaxTotalBytes+10), 0o644)
		}
		_, err := Export(dir, ExportOptions{
			Title:       "Big",
			Description: "Too big",
			Author:      "Ada",
			License:     "MIT",
			State:       state,
		}, writeCSV, nil)
		if err == nil || !strings.Contains(err.Error(), `"huge_events"`) || !strings.Contains(err.Error(), "5 MB") {
			t.Fatalf("got err=%v, want error naming huge_events and 5 MB limit", err)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Errorf("expected cleanup to leave folder empty, got %v", entries)
		}
	})

	t.Run("combined tables over 5 MB", func(t *testing.T) {
		dir := t.TempDir()
		state := workspace.State{
			Version:        2,
			ActiveCanvasID: "main",
			Canvases: []workspace.Canvas{{
				ID:   "main",
				Name: "Main",
				Nodes: []workspace.Node{
					{"kind": "table", "id": "t1", "name": "alpha", "x": 0.0, "y": 0.0},
					{"kind": "table", "id": "t2", "name": "beta", "x": 100.0, "y": 0.0},
				},
			}},
		}
		writeCSV := func(name, dest string) error {
			sz := 3 << 20 // 3 MB each -> 6 MB total
			if name == "alpha" {
				sz = 3<<20 + 500
			}
			return os.WriteFile(dest, make([]byte, sz), 0o644)
		}
		_, err := Export(dir, ExportOptions{
			Title:       "Big",
			Description: "Too big combined",
			Author:      "Ada",
			License:     "MIT",
			State:       state,
		}, writeCSV, nil)
		if err == nil || !strings.Contains(err.Error(), `"beta"`) || !strings.Contains(err.Error(), `"alpha"`) {
			t.Fatalf("got err=%v, want error naming tables", err)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Errorf("expected cleanup to leave folder empty, got %v", entries)
		}
	})
}

func TestExportExploreLimits(t *testing.T) {
	dir := t.TempDir()
	var nodes []workspace.Node
	var manyIDs []string
	for i := 0; i < 30; i++ {
		id := "q_" + string(rune('a'+i%26)) + "_" + string(rune('0'+i/26))
		nodes = append(nodes, workspace.Node{"kind": "query", "id": id, "name": id, "sql": "SELECT 1"})
		manyIDs = append(manyIDs, id)
	}
	var tabs []workspace.ExploreLayout
	for i := 0; i < 10; i++ {
		tabs = append(tabs, workspace.ExploreLayout{
			Name: "Tab",
			Rows: [][]string{manyIDs},
		})
	}
	res, err := Export(dir, ExportOptions{
		Title:       "Many Explore",
		Description: "Tests Explore limits",
		Author:      "Ada",
		License:     "MIT",
		State:       workspace.State{Version: 2, ActiveCanvasID: "main", Canvases: []workspace.Canvas{{ID: "main", Name: "Main", Nodes: nodes}}},
		Explore:     tabs,
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Check.Valid() {
		t.Fatalf("Check failed: %v", res.Check.Problems)
	}
	if res.Explore != maxExploreTabs {
		t.Fatalf("got %d explore tabs, want %d", res.Explore, maxExploreTabs)
	}
	if len(res.Check.Canvas.Explore[0].Rows[0]) != maxExplorePanes {
		t.Fatalf("got %d panes, want %d", len(res.Check.Canvas.Explore[0].Rows[0]), maxExplorePanes)
	}
}
