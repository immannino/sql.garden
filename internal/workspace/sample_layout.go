package workspace

// Section layouts and card geometry for built-in samples.
//
// Port of frontend/src/lib/sampleLayout.ts (and the card bounds from
// frontend/src/lib/canvasGeometry.ts). Keep both in step when changing
// section grouping, spacing constants, card defaults, or SAMPLE_LAYOUTS.

import (
	"maps"
	"math"
	"regexp"
	"strings"
)

// SampleLayoutStyle selects how a sample's nodes are grouped into sections.
type SampleLayoutStyle string

const (
	SampleLayoutType  SampleLayoutStyle = "type"
	SampleLayoutStory SampleLayoutStyle = "story"
)

// Layout constants — must match frontend/src/lib/sampleLayout.ts and
// frontend/src/lib/canvasGeometry.ts.
const (
	SectionPad = 20.0
	SectionTop = 52.0 // matches App.vue's section title area
	itemGap    = 32.0
	sectionGap = 48.0
	chartCols  = 2
	HeaderH    = 34.0
)

// SampleLayouts maps each built-in sample ID to its section layout style.
// Must match SAMPLE_LAYOUTS in frontend/src/lib/sampleLayout.ts.
var SampleLayouts = map[string]SampleLayoutStyle{
	"f1":        SampleLayoutType,
	"ecommerce": SampleLayoutType,
	"markets":   SampleLayoutStory,
	"economy":   SampleLayoutStory,
	"weather":   SampleLayoutStory,
	"finance":   SampleLayoutStory,
}

// Point is a canvas-space position.
type Point struct {
	X, Y float64
}

// Rect is a canvas-space bounding box.
type Rect struct {
	X, Y, W, H float64
}

// LaidOutSection is one section box computed by LayoutSample.
type LaidOutSection struct {
	Key        string
	Name       string
	X, Y, W, H float64
}

// SampleLayout is the result of LayoutSample: node positions and section boxes.
type SampleLayout struct {
	Positions map[string]Point
	Sections  []LaidOutSection
}

// NodeDefaultSize returns the default stored w and h for n when w/h are unset,
// matching the defaults read by getNodeCanvasBounds in
// frontend/src/lib/canvasGeometry.ts.
//
// Note that for query, chart, and markdown nodes, stored h is the card body
// height; NodeCanvasBounds adds each card's chrome height on top of h.
func NodeDefaultSize(n Node) (w, h float64) {
	switch str(n["kind"]) {
	case "table":
		return 240, math.Max(60, 34+float64(columnCount(n))*28+8)
	case "data":
		return 220, math.Max(60, 34+float64(columnCount(n))*28+34)
	case "query":
		return 360, 84
	case "chart":
		return 340, 180
	case "markdown":
		return 300, 200
	case "ingest":
		return 340, 200
	case "exercise":
		return 720, 480
	case "test":
		return 400, 320
	case "section":
		return 400, 300
	default:
		return 300, 200
	}
}

// NodeCanvasBounds returns the canvas-space bounding box of n, matching
// getNodeCanvasBounds in frontend/src/lib/canvasGeometry.ts.
func NodeCanvasBounds(n Node) Rect {
	x, _ := num(n["x"])
	y, _ := num(n["y"])
	w, hasW := num(n["w"])
	h, hasH := num(n["h"])
	kind := str(n["kind"])

	if kind == "section" {
		if !hasW {
			w = 400
		}
		if !hasH {
			h = 300
		}
		return Rect{X: x, Y: y, W: w, H: h}
	}

	viewMode := str(n["viewMode"])
	if viewMode == "collapsed" {
		if !hasW {
			switch kind {
			case "table":
				w = 240
			case "query":
				w = 280
			case "chart":
				w = 340
			default:
				w = 300
			}
		}
		return Rect{X: x, Y: y, W: w, H: HeaderH}
	}

	if kind == "chart" && viewMode == "chart-only" {
		if !hasW {
			w = 340
		}
		if !hasH {
			h = 180
		}
		return Rect{X: x, Y: y, W: w, H: HeaderH + h + 24}
	}

	dw, dh := NodeDefaultSize(n)
	if !hasW {
		w = dw
	}
	if !hasH {
		h = dh
	}
	switch kind {
	case "query":
		return Rect{X: x, Y: y, W: w, H: h + 130}
	case "chart":
		return Rect{X: x, Y: y, W: w, H: h + 200}
	case "markdown":
		return Rect{X: x, Y: y, W: w, H: h + 34}
	default:
		return Rect{X: x, Y: y, W: w, H: h}
	}
}

func columnCount(n Node) int {
	switch cols := n["columns"].(type) {
	case []any:
		return len(cols)
	case []map[string]any:
		return len(cols)
	case []CanvasColumn:
		return len(cols)
	default:
		return 0
	}
}

type sectionPlan struct {
	key     string
	name    string
	caption []Node
	rows    [][]Node
}

func isIntro(n Node) bool {
	return str(n["kind"]) == "markdown" && strings.Contains(strings.ToLower(str(n["name"])), "intro")
}

func isPipelineLabel(n Node) bool {
	return str(n["kind"]) == "markdown" && strings.Contains(strings.ToLower(str(n["name"])), "pipeline")
}

func isInlineLabel(n Node) bool {
	return str(n["kind"]) == "markdown" && strings.Contains(strings.ToLower(str(n["name"])), "inline")
}

func chunkNodes(xs []Node, size int) [][]Node {
	var out [][]Node
	for i := 0; i < len(xs); i += size {
		end := i + size
		if end > len(xs) {
			end = len(xs)
		}
		out = append(out, xs[i:end])
	}
	return out
}

func planSample(nodes []Node, style SampleLayoutStyle) [][]sectionPlan {
	var intro, pipelineLabel, inlineLabel, otherNotes []Node
	var data, queries, charts, rest []Node

	for _, n := range nodes {
		switch str(n["kind"]) {
		case "section":
			continue
		case "markdown":
			switch {
			case isIntro(n):
				intro = append(intro, n)
			case isPipelineLabel(n):
				pipelineLabel = append(pipelineLabel, n)
			case isInlineLabel(n):
				inlineLabel = append(inlineLabel, n)
			default:
				otherNotes = append(otherNotes, n)
			}
		case "table", "data":
			data = append(data, n)
		case "query":
			queries = append(queries, n)
		case "chart":
			charts = append(charts, n)
		default:
			rest = append(rest, n)
		}
	}

	queryIDs := make(map[string]bool, len(queries))
	for _, q := range queries {
		queryIDs[str(q["id"])] = true
	}
	linked := func(q Node) []Node {
		qid := str(q["id"])
		var out []Node
		for _, c := range charts {
			if str(c["sourceId"]) == qid {
				out = append(out, c)
			}
		}
		return out
	}
	var inline []Node
	for _, c := range charts {
		src := str(c["sourceId"])
		if !(src != "" && queryIDs[src]) {
			inline = append(inline, c)
		}
	}

	var overview []sectionPlan
	if len(intro) > 0 || len(otherNotes) > 0 {
		row := make([]Node, 0, len(intro)+len(otherNotes))
		row = append(row, intro...)
		row = append(row, otherNotes...)
		overview = []sectionPlan{{key: "overview", name: "Overview", rows: [][]Node{row}}}
	}

	var dataSec []sectionPlan
	if len(data) > 0 {
		dataSec = []sectionPlan{{key: "data", name: "Data", rows: [][]Node{data}}}
	}

	restName := "Tests"
	for _, n := range rest {
		if str(n["kind"]) != "test" {
			restName = "Other"
			break
		}
	}
	var restSec []sectionPlan
	if len(rest) > 0 {
		restSec = []sectionPlan{{key: "other", name: restName, rows: [][]Node{rest}}}
	}

	filterNonEmpty := func(bands [][]sectionPlan) [][]sectionPlan {
		var out [][]sectionPlan
		for _, b := range bands {
			if len(b) > 0 {
				out = append(out, b)
			}
		}
		return out
	}

	if style == SampleLayoutType {
		queryRows := make([][]Node, len(queries))
		for i, q := range queries {
			queryRows[i] = []Node{q}
		}
		queriesSec := sectionPlan{key: "queries", name: "Queries", caption: pipelineLabel, rows: queryRows}
		chartsSec := sectionPlan{key: "charts", name: "Charts", caption: inlineLabel, rows: chunkNodes(charts, chartCols)}

		var middle []sectionPlan
		for _, d := range dataSec {
			d.rows = chunkNodes(data, 2)
			middle = append(middle, d)
		}
		if len(queries) > 0 || len(pipelineLabel) > 0 {
			middle = append(middle, queriesSec)
		}
		if len(charts) > 0 {
			middle = append(middle, chartsSec)
		}
		return filterNonEmpty([][]sectionPlan{overview, middle, restSec})
	}

	// story
	var bands [][]sectionPlan
	top := make([]sectionPlan, 0, len(overview)+len(dataSec))
	top = append(top, overview...)
	top = append(top, dataSec...)
	bands = append(bands, top)

	for i, q := range queries {
		var capNodes []Node
		if i == 0 {
			capNodes = pipelineLabel
		}
		row := append([]Node{q}, linked(q)...)
		bands = append(bands, []sectionPlan{{
			key:     "story:" + str(q["id"]),
			name:    str(q["name"]),
			caption: capNodes,
			rows:    [][]Node{row},
		}})
	}

	var inlineSec []sectionPlan
	if len(inline) > 0 || len(inlineLabel) > 0 {
		inlineSec = []sectionPlan{{key: "inline", name: "Inline SQL → Chart", caption: inlineLabel, rows: [][]Node{inline}}}
	}
	bands = append(bands, inlineSec, restSec)
	return filterNonEmpty(bands)
}

// LayoutSample lays out nodes into named sections starting at (originX, originY),
// matching layoutSample in frontend/src/lib/sampleLayout.ts.
func LayoutSample(nodes []Node, style SampleLayoutStyle, originX, originY float64) SampleLayout {
	positions := map[string]Point{}
	var sections []LaidOutSection

	y := originY
	for _, band := range planSample(nodes, style) {
		x := originX
		bandH := 0.0
		for _, sec := range band {
			cy := SectionTop
			contentW := 0.0
			for _, c := range sec.caption {
				positions[str(c["id"])] = Point{X: x + SectionPad, Y: y + cy}
				b := NodeCanvasBounds(c)
				cy += b.H + itemGap
				contentW = math.Max(contentW, b.W)
			}
			for _, row := range sec.rows {
				cx := SectionPad
				rowH := 0.0
				for _, n := range row {
					positions[str(n["id"])] = Point{X: x + cx, Y: y + cy}
					b := NodeCanvasBounds(n)
					cx += b.W + itemGap
					rowH = math.Max(rowH, b.H)
				}
				contentW = math.Max(contentW, cx-itemGap-SectionPad)
				if len(row) > 0 {
					cy += rowH + itemGap
				}
			}
			w := math.Max(240, contentW+SectionPad*2)
			h := cy - itemGap + SectionPad
			sections = append(sections, LaidOutSection{
				Key:  sec.key,
				Name: sec.name,
				X:    x,
				Y:    y,
				W:    w,
				H:    h,
			})
			x += w + sectionGap
			bandH = math.Max(bandH, h)
		}
		y += bandH + sectionGap
	}

	return SampleLayout{Positions: positions, Sections: sections}
}

var nonWordRe = regexp.MustCompile(`[^\w]`)

// ApplySampleLayout applies LayoutSample to nodes, writing each non-section
// node's laid-out position and assumed size (existing w/h or NodeDefaultSize)
// into its layout fields, and prepending the generated section nodes so they
// sit behind their members.
func ApplySampleLayout(nodes []Node, style SampleLayoutStyle) []Node {
	layout := LayoutSample(nodes, style, 0, 0)

	var existingSections []Node
	var members []Node
	for _, n := range nodes {
		if str(n["kind"]) == "section" {
			existingSections = append(existingSections, maps.Clone(n))
			continue
		}
		cp := maps.Clone(n)
		id := str(cp["id"])
		if pos, ok := layout.Positions[id]; ok {
			cp["x"] = pos.X
			cp["y"] = pos.Y
		}
		dw, dh := NodeDefaultSize(cp)
		if w, ok := num(cp["w"]); !ok || w <= 0 {
			cp["w"] = dw
		}
		if h, ok := num(cp["h"]); !ok || h <= 0 {
			cp["h"] = dh
		}
		members = append(members, cp)
	}

	emittedIDs := make(map[string]bool, len(layout.Sections))
	emitted := make([]Node, 0, len(layout.Sections))
	colorIdx := len(members)
	for _, sec := range layout.Sections {
		id := "sample_sec_" + nonWordRe.ReplaceAllString(sec.Key, "_")
		emittedIDs[id] = true
		emitted = append(emitted, Node{
			"kind":  "section",
			"id":    id,
			"name":  sec.Name,
			"x":     sec.X,
			"y":     sec.Y,
			"w":     sec.W,
			"h":     sec.H,
			"color": nodePalette[colorIdx%len(nodePalette)],
		})
		colorIdx++
	}

	out := make([]Node, 0, len(existingSections)+len(emitted)+len(members))
	for _, s := range existingSections {
		if !emittedIDs[str(s["id"])] {
			out = append(out, s)
		}
	}
	out = append(out, emitted...)
	out = append(out, members...)
	return out
}
