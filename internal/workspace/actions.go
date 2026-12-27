package workspace

// nodePalette matches frontend/src/stores/schema.ts PALETTE so canvases built
// in Go get the same default node colors as handleCanvasAction in the app.
var nodePalette = []string{
	"#6366f1", "#8b5cf6", "#06b6d4", "#10b981",
	"#f59e0b", "#ef4444", "#ec4899", "#3b82f6",
}

// CanvasColumn is a lightweight column descriptor carried by table/data
// CanvasActions.
type CanvasColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Connection is the connected database and schema a card's SQL runs against.
type Connection struct {
	Catalog string `json:"catalog"`
	Schema  string `json:"schema"`
}

// CanvasAction describes an action that creates or updates a canvas node
// (as stored in sampledata/<id>/canvas.json and emitted by MCP / AI tools).
type CanvasAction struct {
	Type               string                 `json:"type"`
	NodeID             string                 `json:"nodeId,omitempty"`
	CanvasID           string                 `json:"canvasId,omitempty"`
	Name               string                 `json:"name"`
	SQL                string                 `json:"sql,omitempty"`
	AsTable            bool                   `json:"asTable,omitempty"`
	Connection         *Connection            `json:"connection,omitempty"`
	Content            string                 `json:"content,omitempty"`
	SourceID           string                 `json:"sourceId,omitempty"`
	ChartType          string                 `json:"chartType,omitempty"`
	XColumn            string                 `json:"xColumn,omitempty"`
	YColumn            string                 `json:"yColumn,omitempty"`
	ColorColumn        string                 `json:"colorColumn,omitempty"`
	LabelColumn        string                 `json:"labelColumn,omitempty"`
	MatrixColumns      []string               `json:"matrixColumns,omitempty"`
	MermaidCode        string                 `json:"mermaidCode,omitempty"`
	ChartLabel         string                 `json:"chartLabel,omitempty"`
	TrueText           string                 `json:"trueText,omitempty"`
	FalseText          string                 `json:"falseText,omitempty"`
	TrueColor          string                 `json:"trueColor,omitempty"`
	FalseColor         string                 `json:"falseColor,omitempty"`
	Conditions         []ChartCondition       `json:"conditions,omitempty"`
	TableColumnConfigs map[string]TableColumn `json:"tableColumnConfigs,omitempty"`
	Columns            []CanvasColumn         `json:"columns,omitempty"`
	RowCount           int64                  `json:"rowCount,omitempty"`
	HasPosition        bool                   `json:"hasPosition,omitempty"`
	X                  float64                `json:"x,omitempty"`
	Y                  float64                `json:"y,omitempty"`
	Width              float64                `json:"width,omitempty"`
	Height             float64                `json:"height,omitempty"`
	Color              string                 `json:"color,omitempty"`
	Mode               string                 `json:"mode,omitempty"`
	URL                string                 `json:"url,omitempty"`
	TargetTable        string                 `json:"targetTable,omitempty"`
	ConflictMode       string                 `json:"conflictMode,omitempty"`
	Interval           float64                `json:"interval,omitempty"`
	AssertionMode      string                 `json:"assertionMode,omitempty"`
	Operator           string                 `json:"operator,omitempty"`
	ExpectedValue      *float64               `json:"expectedValue,omitempty"`
	Checks             []map[string]any       `json:"checks,omitempty"`
	RevealHintsAfter   int                    `json:"revealHintsAfter,omitempty"`
	SuccessText        string                 `json:"successText,omitempty"`
	NextID             string                 `json:"nextId,omitempty"`
}

// NodesFromActions converts a sequence of CanvasActions into persisted
// workspace nodes, matching frontend/src/App.vue's handleCanvasAction.
//
// Positions (when HasPosition is set), sizes, colors (palette defaults,
// explicit Color, or set_color mutations), and sections (placed ahead of other
// nodes so they sit behind their geometric members) are preserved. Non-node
// UI actions (fit_view, focus_node, run_all, …) are ignored.
func NodesFromActions(actions []CanvasAction) []Node {
	nodes := []Node{}
	byID := map[string]Node{}
	colorCursor := 0

	nextColor := func(override string) string {
		if override != "" {
			return override
		}
		c := nodePalette[colorCursor%len(nodePalette)]
		colorCursor++
		return c
	}

	resolveID := func(kind, id string) string {
		if id != "" {
			return id
		}
		prefix := idPrefix[kind]
		if prefix == "" {
			prefix = "n"
		}
		for id = NewID(prefix); byID[id] != nil; id = NewID(prefix) {
		}
		return id
	}

	applyLayout := func(n Node, a CanvasAction) {
		if a.HasPosition {
			n["x"] = a.X
			n["y"] = a.Y
		}
		if a.Width > 0 {
			n["w"] = a.Width
		}
		if a.Height > 0 {
			n["h"] = a.Height
		}
	}

	columnsValue := func(cols []CanvasColumn) []any {
		out := make([]any, len(cols))
		for i, c := range cols {
			out[i] = map[string]any{"name": c.Name, "type": c.Type}
		}
		return out
	}

	for _, a := range actions {
		switch a.Type {
		// ── Canvas / node mutations ─────────────────────────────────────────
		case "clear":
			nodes = []Node{}
			byID = map[string]Node{}
			colorCursor = 0
		case "set_color":
			if n := byID[a.NodeID]; n != nil && a.Name != "" {
				n["color"] = a.Name
			}
		case "resize_node":
			if n := byID[a.NodeID]; n != nil && a.Width > 0 && a.Height > 0 {
				n["w"] = a.Width
				n["h"] = a.Height
			}
		case "move_node":
			if n := byID[a.NodeID]; n != nil {
				n["x"] = a.X
				n["y"] = a.Y
			}
		case "update_query":
			if n := byID[a.NodeID]; n != nil {
				n["sql"] = a.SQL
				if a.Name != "" {
					n["name"] = a.Name
				}
			}

		// ── Node creation ───────────────────────────────────────────────────
		case "table":
			id := resolveID("table", a.NodeID)
			if byID[id] != nil {
				continue
			}
			n := Node{
				"kind":    "table",
				"id":      id,
				"name":    a.Name,
				"color":   nextColor(a.Color),
				"columns": columnsValue(a.Columns),
			}
			if a.RowCount > 0 {
				n["rowCount"] = a.RowCount
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "data":
			id := resolveID("data", a.NodeID)
			if byID[id] != nil {
				continue
			}
			n := Node{
				"kind":    "data",
				"id":      id,
				"name":    a.Name,
				"color":   nextColor(a.Color),
				"columns": columnsValue(a.Columns),
			}
			if a.RowCount > 0 {
				n["rowCount"] = a.RowCount
			}
			if a.SourceID != "" {
				n["sourceId"] = a.SourceID
			}
			if a.SQL != "" {
				n["sourceSql"] = a.SQL
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "query":
			id := resolveID("query", a.NodeID)
			if byID[id] != nil {
				continue
			}
			n := Node{
				"kind":  "query",
				"id":    id,
				"name":  a.Name,
				"sql":   a.SQL,
				"color": nextColor(a.Color),
			}
			if a.Connection != nil {
				n["connection"] = map[string]any{"catalog": a.Connection.Catalog, "schema": a.Connection.Schema}
			}
			if a.AsTable {
				n["asTable"] = true
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "markdown":
			id := resolveID("markdown", a.NodeID)
			if byID[id] != nil {
				continue
			}
			n := Node{
				"kind":    "markdown",
				"id":      id,
				"name":    a.Name,
				"content": a.Content,
				"color":   nextColor(a.Color),
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "chart":
			id := resolveID("chart", a.NodeID)
			if byID[id] != nil {
				continue
			}
			ct := a.ChartType
			if ct == "" {
				ct = "barY"
			}
			n := Node{
				"kind":      "chart",
				"id":        id,
				"name":      a.Name,
				"chartType": ct,
				"color":     nextColor(a.Color),
			}
			if a.SourceID != "" {
				n["sourceId"] = a.SourceID
			}
			if a.SQL != "" {
				n["sql"] = a.SQL
			}
			if a.XColumn != "" {
				n["xColumn"] = a.XColumn
			}
			if a.YColumn != "" {
				n["yColumn"] = a.YColumn
			}
			if a.ColorColumn != "" {
				n["colorColumn"] = a.ColorColumn
			}
			if a.LabelColumn != "" {
				n["labelColumn"] = a.LabelColumn
			}
			if a.MermaidCode != "" {
				n["mermaidCode"] = a.MermaidCode
			}
			if len(a.MatrixColumns) > 0 {
				n["matrixColumns"] = append([]string(nil), a.MatrixColumns...)
			}
			for key, v := range map[string]string{
				"chartLabel": a.ChartLabel, "trueText": a.TrueText, "falseText": a.FalseText,
				"trueColor": a.TrueColor, "falseColor": a.FalseColor,
			} {
				if v != "" {
					n[key] = v
				}
			}
			if len(a.Conditions) > 0 {
				n["conditions"] = asNodeValue(a.Conditions)
			}
			if len(a.TableColumnConfigs) > 0 {
				n["tableColumnConfigs"] = asNodeValue(a.TableColumnConfigs)
			}
			if a.Connection != nil {
				n["connection"] = map[string]any{"catalog": a.Connection.Catalog, "schema": a.Connection.Schema}
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "section":
			id := resolveID("section", a.NodeID)
			if byID[id] != nil {
				continue
			}
			w, h := a.Width, a.Height
			if w <= 0 {
				w = 400
			}
			if h <= 0 {
				h = 300
			}
			n := Node{
				"kind":  "section",
				"id":    id,
				"name":  a.Name,
				"w":     w,
				"h":     h,
				"color": nextColor(a.Color),
			}
			if a.HasPosition {
				n["x"] = a.X
				n["y"] = a.Y
			}
			byID[id] = n
			// Sections sit behind other nodes, matching schemaStore.addSection's unshift.
			nodes = append([]Node{n}, nodes...)

		case "test":
			id := resolveID("test", a.NodeID)
			if byID[id] != nil {
				continue
			}
			mode := a.AssertionMode
			if mode == "" {
				mode = "no_rows"
			}
			n := Node{
				"kind":          "test",
				"id":            id,
				"name":          a.Name,
				"sql":           a.SQL,
				"assertionMode": mode,
				"interval":      a.Interval,
				"color":         nextColor(a.Color),
			}
			if a.Operator != "" {
				n["operator"] = a.Operator
			}
			if a.ExpectedValue != nil {
				n["expectedValue"] = *a.ExpectedValue
			}
			if a.Connection != nil {
				n["connection"] = map[string]any{"catalog": a.Connection.Catalog, "schema": a.Connection.Schema}
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "ingest":
			id := resolveID("ingest", a.NodeID)
			if byID[id] != nil {
				continue
			}
			mode := a.Mode
			if mode == "" {
				mode = "generator"
			}
			conflict := a.ConflictMode
			if conflict == "" {
				conflict = "append"
			}
			color := a.Color
			if color == "" {
				color = "#6366f1"
			}
			n := Node{
				"kind":         "ingest",
				"id":           id,
				"name":         a.Name,
				"mode":         mode,
				"sql":          a.SQL,
				"url":          a.URL,
				"targetTable":  a.TargetTable,
				"conflictMode": conflict,
				"interval":     a.Interval,
				"color":        nextColor(color),
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)

		case "exercise":
			id := resolveID("exercise", a.NodeID)
			if byID[id] != nil {
				continue
			}
			color := a.Color
			if color == "" {
				color = "#f59e0b"
			}
			checks := a.Checks
			if checks == nil {
				checks = []map[string]any{}
			}
			n := Node{
				"kind":             "exercise",
				"id":               id,
				"name":             a.Name,
				"sql":              a.SQL,
				"prompt":           a.Content,
				"checks":           checks,
				"revealHintsAfter": a.RevealHintsAfter,
				"successText":      a.SuccessText,
				"color":            nextColor(color),
			}
			if a.NextID != "" {
				n["nextId"] = a.NextID
			}
			applyLayout(n, a)
			byID[id] = n
			nodes = append(nodes, n)
		}
	}

	return nodes
}
