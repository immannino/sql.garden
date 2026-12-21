package workspace

import (
	"slices"
	"testing"
)

func sampleFixture() []Node {
	md := func(id, name string, h float64) Node {
		return Node{"kind": "markdown", "id": id, "name": name, "x": 0.0, "y": 0.0, "content": "# x", "color": "#000", "w": 300.0, "h": h}
	}
	table := func(id string, cols int) Node {
		cs := make([]any, cols)
		for i := range cols {
			cs[i] = map[string]any{"name": "c", "type": "INT"}
		}
		return Node{"kind": "table", "id": id, "name": id, "x": 0.0, "y": 0.0, "color": "#000", "columns": cs}
	}
	query := func(id string, w, h float64) Node {
		return Node{"kind": "query", "id": id, "name": id, "x": 0.0, "y": 0.0, "sql": "SELECT 1", "color": "#000", "w": w, "h": h}
	}
	chart := func(id, sourceID string) Node {
		n := Node{"kind": "chart", "id": id, "name": id, "x": 0.0, "y": 0.0, "color": "#000", "chartType": "barY", "xColumn": "a", "yColumn": "b", "w": 440.0, "h": 240.0}
		if sourceID != "" {
			n["sourceId"] = sourceID
		} else {
			n["sql"] = "SELECT 1"
		}
		return n
	}
	return []Node{
		md("intro", "x_intro", 160), md("pl", "x_pipeline_label", 100), md("il", "x_inline_label", 80),
		table("t1", 6), table("t2", 4), table("t3", 9),
		query("q1", 720, 284), chart("c1", "q1"),
		query("q2", 500, 200), chart("c2", "q2"),
		chart("i1", ""), chart("i2", ""),
	}
}

func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func rectInsideSection(r, s Rect) bool {
	return r.X >= s.X+SectionPad-0.5 &&
		r.Y >= s.Y+SectionTop-0.5 &&
		r.X+r.W <= s.X+s.W+0.5 &&
		r.Y+r.H <= s.Y+s.H+0.5
}

func TestLayoutSampleGeometry(t *testing.T) {
	for _, style := range []SampleLayoutStyle{SampleLayoutType, SampleLayoutStory} {
		t.Run(string(style), func(t *testing.T) {
			nodes := sampleFixture()
			layout := LayoutSample(nodes, style, 0, 0)
			if len(layout.Positions) != len(nodes) {
				t.Fatalf("got %d positions, want %d", len(layout.Positions), len(nodes))
			}

			type placed struct {
				id string
				b  Rect
			}
			var ps []placed
			for _, n := range nodes {
				id := str(n["id"])
				pos := layout.Positions[id]
				cp := Node{}
				for k, v := range n {
					cp[k] = v
				}
				cp["x"], cp["y"] = pos.X, pos.Y
				ps = append(ps, placed{id: id, b: NodeCanvasBounds(cp)})
			}

			for i := 0; i < len(ps); i++ {
				for j := i + 1; j < len(ps); j++ {
					if rectsOverlap(ps[i].b, ps[j].b) {
						t.Errorf("%s %+v overlaps %s %+v", ps[i].id, ps[i].b, ps[j].id, ps[j].b)
					}
				}
			}

			secRects := make([]Rect, len(layout.Sections))
			for i, s := range layout.Sections {
				secRects[i] = Rect{X: s.X, Y: s.Y, W: s.W, H: s.H}
			}
			for _, p := range ps {
				insideCount := 0
				for _, sr := range secRects {
					if rectInsideSection(p.b, sr) {
						insideCount++
					}
				}
				if insideCount != 1 {
					t.Errorf("node %s sits inside %d sections, want 1", p.id, insideCount)
				}
			}
			for i := 0; i < len(secRects); i++ {
				for j := i + 1; j < len(secRects); j++ {
					if rectsOverlap(secRects[i], secRects[j]) {
						t.Errorf("section %q overlaps %q", layout.Sections[i].Name, layout.Sections[j].Name)
					}
				}
			}
		})
	}
}

func TestLayoutSampleSectionPlans(t *testing.T) {
	names := func(secs []LaidOutSection) []string {
		out := make([]string, len(secs))
		for i, s := range secs {
			out[i] = s.Name
		}
		return out
	}

	t.Run("type", func(t *testing.T) {
		layout := LayoutSample(sampleFixture(), SampleLayoutType, 0, 0)
		want := []string{"Overview", "Data", "Queries", "Charts"}
		if got := names(layout.Sections); !slices.Equal(got, want) {
			t.Fatalf("sections = %v, want %v", got, want)
		}
	})

	t.Run("story", func(t *testing.T) {
		layout := LayoutSample(sampleFixture(), SampleLayoutStory, 0, 0)
		want := []string{"Overview", "Data", "q1", "q2", "Inline SQL → Chart"}
		if got := names(layout.Sections); !slices.Equal(got, want) {
			t.Fatalf("sections = %v, want %v", got, want)
		}
		if layout.Positions["c1"].X <= layout.Positions["q1"].X {
			t.Errorf("c1 should sit to the right of q1: c1=%+v q1=%+v", layout.Positions["c1"], layout.Positions["q1"])
		}
		if layout.Positions["c1"].Y != layout.Positions["q1"].Y {
			t.Errorf("c1 and q1 should share y: c1=%+v q1=%+v", layout.Positions["c1"], layout.Positions["q1"])
		}
		if layout.Positions["pl"].Y >= layout.Positions["q1"].Y {
			t.Errorf("pipeline caption should sit above q1: pl=%+v q1=%+v", layout.Positions["pl"], layout.Positions["q1"])
		}
		secY := map[string]float64{}
		for _, s := range layout.Sections {
			secY[s.Name] = s.Y
		}
		if !(secY["Data"] < secY["q1"] && secY["q1"] < secY["q2"]) {
			t.Errorf("story vertical order wrong: Data=%v q1=%v q2=%v", secY["Data"], secY["q1"], secY["q2"])
		}
	})

	t.Run("tests section", func(t *testing.T) {
		testNode := Node{"kind": "test", "id": "tst", "name": "t", "x": 0.0, "y": 0.0, "color": "#000", "sql": "SELECT 1 WHERE false", "assertionMode": "no_rows", "interval": 0.0}
		layout := LayoutSample(append(sampleFixture(), testNode), SampleLayoutStory, 0, 0)
		if last := layout.Sections[len(layout.Sections)-1].Name; last != "Tests" {
			t.Fatalf("last section = %q, want Tests", last)
		}
	})

	t.Run("every built-in sample has a layout style", func(t *testing.T) {
		var keys []string
		for k := range SampleLayouts {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		want := []string{"ecommerce", "economy", "f1", "finance", "markets", "weather"}
		if !slices.Equal(keys, want) {
			t.Fatalf("SampleLayouts keys = %v, want %v", keys, want)
		}
	})
}

func TestNodeCanvasBounds(t *testing.T) {
	tableNode := Node{"kind": "table", "x": 10.0, "y": 20.0, "columns": []any{map[string]any{"name": "a", "type": "INT"}, map[string]any{"name": "b", "type": "TEXT"}}}
	if got, want := NodeCanvasBounds(tableNode), (Rect{10, 20, 240, 98}); got != want {
		t.Errorf("table bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "query", "x": 0.0, "y": 0.0}), (Rect{0, 0, 360, 214}); got != want {
		t.Errorf("query default bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "chart", "x": 0.0, "y": 0.0}), (Rect{0, 0, 340, 380}); got != want {
		t.Errorf("chart default bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "markdown", "x": 0.0, "y": 0.0}), (Rect{0, 0, 300, 234}); got != want {
		t.Errorf("markdown default bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "test", "x": 0.0, "y": 0.0}), (Rect{0, 0, 400, 320}); got != want {
		t.Errorf("test default bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "query", "x": 0.0, "y": 0.0, "viewMode": "collapsed"}), (Rect{0, 0, 280, HeaderH}); got != want {
		t.Errorf("collapsed query bounds = %+v, want %+v", got, want)
	}
	if got, want := NodeCanvasBounds(Node{"kind": "chart", "x": 0.0, "y": 0.0, "viewMode": "chart-only"}), (Rect{0, 0, 340, HeaderH + 180 + 24}); got != want {
		t.Errorf("chart-only bounds = %+v, want %+v", got, want)
	}
}

func TestApplySampleLayoutWritesSizesAndRoundTrips(t *testing.T) {
	nodes := NodesFromActions([]CanvasAction{
		{Type: "table", NodeID: "t1", Name: "orders", Columns: []CanvasColumn{{Name: "id", Type: "INT"}, {Name: "amt", Type: "DOUBLE"}}, HasPosition: true},
		{Type: "markdown", NodeID: "m1", Name: "my_intro", Content: "# Hi", HasPosition: true},
		{Type: "query", NodeID: "q1", Name: "Totals", SQL: "SELECT 1", HasPosition: true, Width: 500, Height: 120},
		{Type: "chart", NodeID: "c1", Name: "Chart", SourceID: "q1", ChartType: "barY", XColumn: "a", YColumn: "b", HasPosition: true},
	})

	laidOut := ApplySampleLayout(nodes, SampleLayoutStory)
	dir := t.TempDir()
	st := State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []Canvas{{ID: "tab_1", Name: "Main", Nodes: laidOut}}}
	if err := Write(dir, st, WriteOptions{Name: "LaidOut"}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if probs, err := Validate(dir); err != nil || len(probs) != 0 {
		t.Fatalf("Validate: err=%v probs=%v", err, probs)
	}
	got, _, probs, err := Read(dir)
	if err != nil || len(probs) != 0 {
		t.Fatalf("Read: err=%v probs=%v", err, probs)
	}

	byID := map[string]Node{}
	var sectionCount int
	for _, n := range got.Canvases[0].Nodes {
		byID[str(n["id"])] = n
		if str(n["kind"]) == "section" {
			sectionCount++
		}
	}
	if sectionCount != 3 {
		t.Fatalf("got %d sections, want 3 (Overview, Data, Totals)", sectionCount)
	}

	// Explicit w/h preserved on q1.
	if w, _ := num(byID["q1"]["w"]); w != 500 {
		t.Errorf("q1 w = %v, want 500", w)
	}
	if h, _ := num(byID["q1"]["h"]); h != 120 {
		t.Errorf("q1 h = %v, want 120", h)
	}
	// Default w/h written into layout for unset nodes.
	if w, _ := num(byID["c1"]["w"]); w != 340 {
		t.Errorf("c1 w = %v, want 340", w)
	}
	if h, _ := num(byID["c1"]["h"]); h != 180 {
		t.Errorf("c1 h = %v, want 180", h)
	}
	if w, _ := num(byID["t1"]["w"]); w != 240 {
		t.Errorf("t1 w = %v, want 240", w)
	}
	if h, _ := num(byID["t1"]["h"]); h != 98 {
		t.Errorf("t1 h = %v, want 98", h)
	}
}
