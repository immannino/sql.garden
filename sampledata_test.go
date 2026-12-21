package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The web sandbox serves frontend/public/sampledata; it must match the
// embedded copy, or desktop and web show different samples.
func TestWebSampleDataMatchesDesktop(t *testing.T) {
	err := fs.WalkDir(sampleDataFS, "sampledata", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, _ := sampleDataFS.ReadFile(path)
		got, err := os.ReadFile(filepath.Join("frontend", "public", path))
		if err != nil {
			t.Errorf("%s: missing from frontend/public: %v", path, err)
		} else if !bytes.Equal(got, want) {
			t.Errorf("%s: frontend/public copy differs", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Every canvas-file sample loads, its SQL runs, charts point at its queries,
// and its tests pass on the sample data.
func TestSampleCanvasesLoadAndRun(t *testing.T) {
	for _, ds := range sampleDatasets {
		if _, err := sampleDataFS.ReadFile("sampledata/" + ds.ID + "/canvas.json"); err != nil {
			continue // a hand-built sample
		}
		t.Run(ds.ID, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", home)
			a := newTestApp(t) // no persistence: tables aren't saved to disk
			actions, err := a.LoadSampleDataset(bg, ds.ID)
			if err != nil {
				t.Fatal(err)
			}
			ids := map[string]string{}
			var tables []string
			var rows int64
			for _, ac := range actions {
				if ac.NodeID == "" || ids[ac.NodeID] != "" {
					t.Fatalf("missing or duplicate node id %q", ac.NodeID)
				}
				ids[ac.NodeID] = ac.Type
				if ac.Type == "table" {
					tables = append(tables, ac.Name)
					rows += ac.RowCount
				}
			}
			if !slices.Equal(tables, ds.Tables) || rows != int64(ds.RowCount) {
				t.Fatalf("tables %v (%d rows), listed as %v (%d rows)", tables, rows, ds.Tables, ds.RowCount)
			}
			for _, ac := range actions {
				if ac.SourceID != "" && ids[ac.SourceID] != "query" {
					t.Errorf("%s: source %q is not a query in the sample", ac.Name, ac.SourceID)
				}
				if ac.SQL == "" {
					continue
				}
				res, err := a.Query(bg, ac.SQL)
				if err != nil {
					t.Errorf("%s: %v", ac.Name, err)
					continue
				}
				if ac.Type == "test" && len(res.Rows) != 0 {
					t.Errorf("test %s fails on the sample data: %d rows", ac.Name, len(res.Rows))
				}
				if ac.Type != "test" && len(res.Rows) == 0 {
					t.Errorf("%s returns no rows", ac.Name)
				}
			}
		})
	}
}

// A second rule matching the same transactions must not count them twice:
// each transaction takes its longest matching pattern.
func TestFinanceOverlappingRulesDontDoubleCount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	a := newTestApp(t)
	actions, err := a.LoadSampleDataset(bg, "finance")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() map[string]string {
		out := map[string]string{}
		for _, ac := range actions {
			if ac.SQL == "" {
				continue
			}
			res, err := a.Query(bg, ac.SQL)
			if err != nil {
				t.Fatalf("%s: %v", ac.Name, err)
			}
			out[ac.Name] = fmt.Sprint(res.Rows)
		}
		return out
	}
	before := snapshot()
	if _, err := a.sess(bg).duck.Exec(`INSERT INTO fin_rules VALUES ('%BLUE BOTTLE%', 'Coffee', 'Dining')`); err != nil {
		t.Fatal(err)
	}
	after := snapshot()
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed after adding an overlapping rule", name)
		}
	}
}
