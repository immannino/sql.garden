package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/template"
	"sql.garden/internal/workspace"
)

func TestExportAsTemplateRoundTrip(t *testing.T) {
	fs, err := openFolderStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := newSession(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	a := &App{ctx: bg}
	a.setActive(s)

	// Create a regular table and a materialized data card table in DuckDB.
	if err := a.Exec(bg, `CREATE TABLE orders (id INT, category VARCHAR, amount DOUBLE)`); err != nil {
		t.Fatal(err)
	}
	if err := a.Exec(bg, `INSERT INTO orders VALUES (1, 'Books', 25.0), (2, 'Books', 15.0), (3, 'Music', 40.0)`); err != nil {
		t.Fatal(err)
	}
	if err := a.Exec(bg, `CREATE TABLE category_totals AS SELECT category, SUM(amount) AS total FROM orders GROUP BY category`); err != nil {
		t.Fatal(err)
	}

	expectedCount := 2.0
	state := workspace.State{
		Version:        2,
		ActiveCanvasID: "main",
		Canvases: []workspace.Canvas{
			{
				ID:   "main",
				Name: "Main",
				Nodes: []workspace.Node{
					{"kind": "table", "id": "tbl_orders", "name": "orders", "x": 0.0, "y": 0.0},
					{
						"kind":             "data",
						"id":               "data_totals",
						"name":             "category_totals",
						"x":                300.0,
						"y":                0.0,
						"sourceId":         "q_summary",
						"sourceSql":        "SELECT category, SUM(amount) AS total FROM orders GROUP BY category",
						"sourceConnection": map[string]any{"catalog": "prod", "schema": ""},
					},
					{
						"kind": "query",
						"id":   "q_summary",
						"name": "Category Summary",
						"sql":  "-- param: min_total number = 10\nSELECT category, total FROM category_totals WHERE total >= @min_total ORDER BY category",
						"x":    0.0,
						"y":    240.0,
					},
					{
						"kind":      "chart",
						"id":        "c_summary",
						"name":      "Spend by Category",
						"sourceId":  "q_summary",
						"chartType": "barY",
						"xColumn":   "category",
						"yColumn":   "total",
						"x":         360.0,
						"y":         240.0,
					},
					{
						"kind":             "exercise",
						"id":               "ex_1",
						"name":             "Total Spend",
						"sql":              "SELECT SUM(amount) FROM orders",
						"prompt":           "Compute the total amount across all orders.",
						"successText":      "Correct!",
						"revealHintsAfter": 1,
						"checks": []map[string]any{
							{
								"id":             "chk_1",
								"kind":           "set_match",
								"label":          "Matches expected sum",
								"feedbackOnFail": "Sum the amount column",
								"referenceSql":   "SELECT SUM(amount) AS total FROM orders",
							},
						},
						"x": 0.0,
						"y": 540.0,
					},
					{
						"kind":          "test",
						"id":            "test_1",
						"name":          "Two categories exist",
						"sql":           "SELECT * FROM category_totals",
						"assertionMode": "row_count",
						"operator":      "==",
						"expectedValue": expectedCount,
						"x":             360.0,
						"y":             540.0,
					},
					{
						"kind":        "ingest",
						"id":          "ing_1",
						"name":        "Live Feed",
						"mode":        "ingestion",
						"url":         "https://user:secret@example.com/feed.csv",
						"targetTable": "orders",
						"x":           700.0,
						"y":           0.0,
					},
				},
			},
			{
				ID:   "scratch",
				Name: "Scratch",
				Nodes: []workspace.Node{
					{"kind": "query", "id": "q_scratch", "name": "Scratch", "sql": "SELECT 1"},
				},
			},
		},
	}
	rawState, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.SaveCanvasState(string(rawState)); err != nil {
		t.Fatal(err)
	}

	outDir := t.TempDir()
	res, err := a.exportAsTemplate(bg, outDir, ExportTemplateRequest{
		Title:       "Order Analytics",
		Description: "Orders, category totals, a linked chart, an exercise, and a test.",
		Author:      "Ada",
		License:     "CC-BY-4.0",
		ParamCards:  []string{"Category Summary"},
		Explore: []workspace.ExploreLayout{
			{Name: "Dashboard", Dashboard: true, Rows: [][]string{{"q_summary", "c_summary"}}},
		},
	})
	if err != nil {
		t.Fatalf("exportAsTemplate failed: %v", err)
	}
	if len(res.Problems) != 0 {
		t.Fatalf("template.Check reported problems: %v", res.Problems)
	}
	if res.Tables != 2 || res.Nodes != 4 || res.Explore != 1 {
		t.Fatalf("unexpected counts: %+v", res)
	}

	// Independently run template.Check with a fresh DuckDB engine.
	checkRes, err := template.Check(outDir, openExportCheckEngine)
	if err != nil {
		t.Fatal(err)
	}
	if !checkRes.Valid() {
		t.Fatalf("independent template.Check failed: %v", checkRes.Problems)
	}
	if checkRes.Summary.Tables != 2 || checkRes.Summary.Tests != 1 || checkRes.Summary.Queries < 2 {
		t.Fatalf("unexpected check summary: %+v", checkRes.Summary)
	}

	// Verify the exported template also opens cleanly in loadTemplate.
	loaded, err := loadTemplate(bg, outDir)
	if err != nil {
		t.Fatalf("loadTemplate failed on exported folder: %v", err)
	}
	defer loaded.close()

	// Ensure README.md and CSVs were created and no secret leaked.
	for _, name := range []string{"template.json", "canvas.json", "README.md", "orders.csv", "category_totals.csv"} {
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("expected file %s: %v", name, err)
		}
		if strings.Contains(string(data), "secret") || strings.Contains(string(data), "prod") {
			t.Errorf("%s leaked sensitive data:\n%s", name, data)
		}
	}
}

func TestExportAsTemplateRefusesLockedSession(t *testing.T) {
	a := openTestTemplate(t, testTemplate(t, "SELECT 1"))
	_, err := a.ExportAsTemplate(bg, ExportTemplateRequest{
		Title:       "Should Fail",
		Description: "Locked template session",
		Author:      "Ada",
		License:     "MIT",
	})
	if err != errTemplateLocked {
		t.Fatalf("ExportAsTemplate on locked session = %v, want errTemplateLocked", err)
	}
	_, err = a.exportAsTemplate(bg, t.TempDir(), ExportTemplateRequest{
		Title:       "Should Fail",
		Description: "Locked template session",
		Author:      "Ada",
		License:     "MIT",
	})
	if err != errTemplateLocked {
		t.Fatalf("exportAsTemplate on locked session = %v, want errTemplateLocked", err)
	}
}

func TestExportAsTemplateReportsCheckProblems(t *testing.T) {
	fs, err := openFolderStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := newSession(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	a := &App{ctx: bg}
	a.setActive(s)

	state := workspace.State{
		Version:        2,
		ActiveCanvasID: "main",
		Canvases: []workspace.Canvas{{
			ID:   "main",
			Name: "Main",
			Nodes: []workspace.Node{
				{"kind": "query", "id": "q_broken", "name": "Broken", "sql": "SELECT * FROM nonexistent_table"},
			},
		}},
	}
	raw, _ := json.Marshal(state)
	if err := fs.SaveCanvasState(string(raw)); err != nil {
		t.Fatal(err)
	}

	res, err := a.exportAsTemplate(bg, t.TempDir(), ExportTemplateRequest{
		Title:       "Broken SQL",
		Description: "References a missing table",
		Author:      "Ada",
		License:     "MIT",
	})
	if err != nil {
		t.Fatalf("exportAsTemplate failed: %v", err)
	}
	if len(res.Problems) == 0 || !strings.Contains(strings.Join(res.Problems, "\n"), "nonexistent_table") {
		t.Fatalf("expected template.Check problem about nonexistent_table, got %v", res.Problems)
	}
}
