package template

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

// ExportOptions configures writing an open workspace's active canvas into a
// template folder.
type ExportOptions struct {
	Title       string
	Description string
	Author      string
	License     string
	Tags        []string
	State       workspace.State
	Explore     []workspace.ExploreLayout
	// ParamCards lists names of cards on the active canvas that have user-entered
	// query-variable values. The values themselves are never written.
	ParamCards []string
}

// ExportResult describes the written template folder and the validation run on it.
type ExportResult struct {
	Dir     string
	Tables  int
	Nodes   int
	Explore int
	Omitted []string
	Check   Result
}

// ValidateExportMeta checks the required template.json metadata fields before
// prompting for a folder or writing any files.
func ValidateExportMeta(title, description, author, license string) error {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	author = strings.TrimSpace(author)
	license = strings.TrimSpace(license)

	switch {
	case title == "":
		return errors.New("title is required")
	case utf8.RuneCountInString(title) > MaxTitleLen:
		return fmt.Errorf("title is %d characters (max %d)", utf8.RuneCountInString(title), MaxTitleLen)
	case description == "":
		return errors.New("description is required")
	case utf8.RuneCountInString(description) > MaxDescLen:
		return fmt.Errorf("description is %d characters (max %d)", utf8.RuneCountInString(description), MaxDescLen)
	case author == "":
		return errors.New("author is required")
	case license == "":
		return errors.New("license is required")
	}
	return nil
}

type tableExport struct {
	rawName string
	table   sampledata.Table
}

// Export writes the active canvas of opts.State, its tables and data cards
// (via writeCSV), its filtered Explore tabs, template.json, and README.md into
// the empty folder dir, then validates the result with Check.
//
// If dir is not an empty directory, or if the exported files exceed
// MaxTotalBytes (5 MB), Export cleans up any files it wrote and returns an
// error.
func Export(
	dir string,
	opts ExportOptions,
	writeCSV func(tableName, destPath string) error,
	openEngine func() (Engine, error),
) (ExportResult, error) {
	if err := ValidateExportMeta(opts.Title, opts.Description, opts.Author, opts.License); err != nil {
		return ExportResult{}, err
	}

	fi, err := os.Lstat(dir)
	if err != nil {
		return ExportResult{}, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return ExportResult{}, errors.New("template folder must not be a symlink")
	}
	if !fi.IsDir() {
		return ExportResult{}, fmt.Errorf("%s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ExportResult{}, err
	}
	if len(entries) > 0 {
		return ExportResult{}, errors.New("choose an empty folder for the template")
	}

	manifest := Manifest{
		Version:     FormatVersion,
		Title:       strings.TrimSpace(opts.Title),
		Description: strings.TrimSpace(opts.Description),
		Author:      strings.TrimSpace(opts.Author),
		License:     strings.TrimSpace(opts.License),
		Tags:        normalizeTags(opts.Tags),
	}

	canvas, tableExports, omitted := buildExportCanvas(opts.State, opts.Explore, opts.ParamCards)

	manifestBytes, err := marshalPretty(manifest)
	if err != nil {
		return ExportResult{}, fmt.Errorf("encoding template.json: %w", err)
	}
	canvasBytes, err := marshalPretty(canvas)
	if err != nil {
		return ExportResult{}, fmt.Errorf("encoding canvas.json: %w", err)
	}
	readmeBytes := []byte(renderREADME(manifest, canvas))

	totalBytes := int64(len(manifestBytes) + len(canvasBytes) + len(readmeBytes))
	if totalBytes > MaxTotalBytes {
		return ExportResult{}, fmt.Errorf("template metadata and canvas are %s (max 5 MB)", formatBytes(totalBytes))
	}

	var created []string
	cleanup := func() {
		for _, p := range created {
			_ = os.Remove(p)
		}
	}

	writeFile := func(name string, data []byte) error {
		dest := filepath.Join(dir, name)
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return err
		}
		created = append(created, dest)
		return nil
	}

	if err := writeFile("template.json", manifestBytes); err != nil {
		cleanup()
		return ExportResult{}, fmt.Errorf("writing template.json: %w", err)
	}
	if err := writeFile("canvas.json", canvasBytes); err != nil {
		cleanup()
		return ExportResult{}, fmt.Errorf("writing canvas.json: %w", err)
	}
	if err := writeFile("README.md", readmeBytes); err != nil {
		cleanup()
		return ExportResult{}, fmt.Errorf("writing README.md: %w", err)
	}

	cleanDir := filepath.Clean(dir)
	var largestName string
	var largestSize int64

	for _, te := range tableExports {
		if msg := validateCSVFilename(te.table.File); msg != "" {
			cleanup()
			return ExportResult{}, fmt.Errorf("table %q: invalid CSV filename: %s", te.table.Name, msg)
		}
		dest := filepath.Join(cleanDir, te.table.File)
		if filepath.Dir(dest) != cleanDir || filepath.Base(dest) != te.table.File {
			cleanup()
			return ExportResult{}, fmt.Errorf("table %q: unsafe CSV path %q", te.table.Name, te.table.File)
		}
		if writeCSV == nil {
			cleanup()
			return ExportResult{}, fmt.Errorf("cannot export table %q: no CSV exporter available", te.table.Name)
		}
		if err := writeCSV(te.rawName, dest); err != nil {
			_ = os.Remove(dest)
			cleanup()
			return ExportResult{}, fmt.Errorf("exporting table %q: %w", te.table.Name, err)
		}
		created = append(created, dest)

		info, err := os.Stat(dest)
		if err != nil {
			cleanup()
			return ExportResult{}, fmt.Errorf("checking size of %s: %w", te.table.File, err)
		}
		sz := info.Size()
		totalBytes += sz
		if sz > largestSize {
			largestName = te.table.Name
			largestSize = sz
		}
		if sz > MaxTotalBytes {
			cleanup()
			return ExportResult{}, fmt.Errorf("table %q is %s, which exceeds the 5 MB template limit", te.table.Name, formatBytes(sz))
		}
		if totalBytes > MaxTotalBytes {
			cleanup()
			if largestName == te.table.Name {
				return ExportResult{}, fmt.Errorf("template exceeds the 5 MB limit (%s total): table %q is %s",
					formatBytes(totalBytes), te.table.Name, formatBytes(sz))
			}
			return ExportResult{}, fmt.Errorf("template exceeds the 5 MB limit (%s total): table %q (%s) pushed it over; largest table is %q (%s)",
				formatBytes(totalBytes), te.table.Name, formatBytes(sz), largestName, formatBytes(largestSize))
		}
	}

	checkRes, err := Check(dir, openEngine)
	if err != nil {
		return ExportResult{}, fmt.Errorf("checking exported template: %w", err)
	}

	return ExportResult{
		Dir:     dir,
		Tables:  len(canvas.Tables),
		Nodes:   len(canvas.Nodes),
		Explore: len(canvas.Explore),
		Omitted: omitted,
		Check:   checkRes,
	}, nil
}

func activeCanvasOf(state workspace.State) workspace.Canvas {
	for _, c := range state.Canvases {
		if c.ID == state.ActiveCanvasID {
			return c
		}
	}
	if len(state.Canvases) > 0 {
		return state.Canvases[0]
	}
	return workspace.Canvas{}
}

func buildExportCanvas(state workspace.State, explore []workspace.ExploreLayout, paramCards []string) (sampledata.CanvasFile, []tableExport, []string) {
	cf := sampledata.CanvasFile{
		Tables: []sampledata.Table{},
		Nodes:  []workspace.CanvasAction{},
	}
	var (
		tables  []tableExport
		omitted []string
	)

	if len(state.Canvases) > 1 {
		other := len(state.Canvases) - 1
		if other == 1 {
			omitted = append(omitted, "1 other canvas tab (only the active canvas is exported)")
		} else {
			omitted = append(omitted, fmt.Sprintf("%d other canvas tabs (only the active canvas is exported)", other))
		}
	}

	active := activeCanvasOf(state)

	usedTableNames := map[string]bool{}
	usedCSVFiles := map[string]bool{}
	usedNodeIDs := map[string]bool{}

	uniqueNodeID := func(raw, prefix string) string {
		if raw != "" && !usedNodeIDs[raw] {
			usedNodeIDs[raw] = true
			return raw
		}
		for i := 1; ; i++ {
			cand := fmt.Sprintf("%s_%d", prefix, i)
			if !usedNodeIDs[cand] {
				usedNodeIDs[cand] = true
				return cand
			}
		}
	}

	for _, n := range active.Nodes {
		kind := nodeStr(n, "kind")
		if kind == "" {
			kind = "table"
		}
		name := nodeStr(n, "name")
		id := nodeStr(n, "id")

		switch kind {
		case "table", "data":
			if kind == "data" && hasConnection(n, "sourceConnection") {
				omitted = append(omitted, fmt.Sprintf("Server connection on data card %q", name))
			}
			if strings.TrimSpace(name) == "" {
				omitted = append(omitted, fmt.Sprintf("Unnamed %s card (%s)", kind, id))
				continue
			}
			safeName := uniqueTableName(sanitizeTableName(name), usedTableNames)
			csvFile := uniqueCSVFilename(safeName, usedCSVFiles)
			nodeID := uniqueNodeID(id, "tbl")
			tbl := sampledata.Table{
				File:   csvFile,
				Name:   safeName,
				NodeID: nodeID,
				X:      nodeFloat(n, "x"),
				Y:      nodeFloat(n, "y"),
			}
			cf.Tables = append(cf.Tables, tbl)
			tables = append(tables, tableExport{rawName: name, table: tbl})

		case "query":
			if hasConnection(n, "connection") {
				omitted = append(omitted, fmt.Sprintf("Server connection on query %q", name))
			}
			nodeID := uniqueNodeID(id, "q")
			act := workspace.CanvasAction{
				Type:        "query",
				NodeID:      nodeID,
				Name:        name,
				SQL:         nodeStr(n, "sql"),
				Color:       nodeStr(n, "color"),
				HasPosition: true,
				X:           nodeFloat(n, "x"),
				Y:           nodeFloat(n, "y"),
				Width:       nodePositiveFloat(n, "w"),
				Height:      nodePositiveFloat(n, "h"),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "chart":
			if hasConnection(n, "connection") {
				omitted = append(omitted, fmt.Sprintf("Server connection on chart %q", name))
			}
			nodeID := uniqueNodeID(id, "c")
			act := workspace.CanvasAction{
				Type:               "chart",
				NodeID:             nodeID,
				Name:               name,
				SourceID:           nodeStr(n, "sourceId"),
				SQL:                nodeStr(n, "sql"),
				ChartType:          nodeStr(n, "chartType"),
				XColumn:            nodeStr(n, "xColumn"),
				YColumn:            nodeStr(n, "yColumn"),
				ColorColumn:        nodeStr(n, "colorColumn"),
				LabelColumn:        nodeStr(n, "labelColumn"),
				ChartLabel:         nodeStr(n, "chartLabel"),
				TrueText:           nodeStr(n, "trueText"),
				FalseText:          nodeStr(n, "falseText"),
				TrueColor:          nodeStr(n, "trueColor"),
				FalseColor:         nodeStr(n, "falseColor"),
				MermaidCode:        nodeStr(n, "mermaidCode"),
				Color:              nodeStr(n, "color"),
				HasPosition:        true,
				X:                  nodeFloat(n, "x"),
				Y:                  nodeFloat(n, "y"),
				Width:              nodePositiveFloat(n, "w"),
				Height:             nodePositiveFloat(n, "h"),
				MatrixColumns:      decodeNodeField[[]string](n["matrixColumns"]),
				Conditions:         decodeNodeField[[]workspace.ChartCondition](n["conditions"]),
				TableColumnConfigs: decodeNodeField[map[string]workspace.TableColumn](n["tableColumnConfigs"]),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "markdown":
			nodeID := uniqueNodeID(id, "md")
			act := workspace.CanvasAction{
				Type:        "markdown",
				NodeID:      nodeID,
				Name:        name,
				Content:     nodeStr(n, "content"),
				Color:       nodeStr(n, "color"),
				HasPosition: true,
				X:           nodeFloat(n, "x"),
				Y:           nodeFloat(n, "y"),
				Width:       nodePositiveFloat(n, "w"),
				Height:      nodePositiveFloat(n, "h"),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "section":
			nodeID := uniqueNodeID(id, "sec")
			act := workspace.CanvasAction{
				Type:        "section",
				NodeID:      nodeID,
				Name:        name,
				Color:       nodeStr(n, "color"),
				HasPosition: true,
				X:           nodeFloat(n, "x"),
				Y:           nodeFloat(n, "y"),
				Width:       nodePositiveFloat(n, "w"),
				Height:      nodePositiveFloat(n, "h"),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "test":
			if hasConnection(n, "connection") {
				omitted = append(omitted, fmt.Sprintf("Server connection on test %q", name))
			}
			nodeID := uniqueNodeID(id, "test")
			act := workspace.CanvasAction{
				Type:          "test",
				NodeID:        nodeID,
				Name:          name,
				SQL:           nodeStr(n, "sql"),
				AssertionMode: nodeStr(n, "assertionMode"),
				Operator:      nodeStr(n, "operator"),
				ExpectedValue: nodeFloatPtr(n, "expectedValue"),
				Interval:      nodeFloat(n, "interval"),
				Color:         nodeStr(n, "color"),
				HasPosition:   true,
				X:             nodeFloat(n, "x"),
				Y:             nodeFloat(n, "y"),
				Width:         nodePositiveFloat(n, "w"),
				Height:        nodePositiveFloat(n, "h"),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "exercise":
			nodeID := uniqueNodeID(id, "ex")
			act := workspace.CanvasAction{
				Type:             "exercise",
				NodeID:           nodeID,
				Name:             name,
				SQL:              nodeStr(n, "sql"),
				Content:          nodeStr(n, "prompt"),
				SuccessText:      nodeStr(n, "successText"),
				Checks:           decodeNodeField[[]map[string]any](n["checks"]),
				RevealHintsAfter: nodeInt(n, "revealHintsAfter"),
				NextID:           nodeStr(n, "nextId"),
				Color:            nodeStr(n, "color"),
				HasPosition:      true,
				X:                nodeFloat(n, "x"),
				Y:                nodeFloat(n, "y"),
				Width:            nodePositiveFloat(n, "w"),
				Height:           nodePositiveFloat(n, "h"),
			}
			cf.Nodes = append(cf.Nodes, act)

		case "ingest":
			label := name
			if label == "" {
				label = id
			}
			omitted = append(omitted, fmt.Sprintf("Ingest card %q", label))

		default:
			label := name
			if label == "" {
				label = id
			}
			omitted = append(omitted, fmt.Sprintf("Unsupported %s card %q", kind, label))
		}
	}

	// A canvas arranged in the sidebar keeps that order. Cards come out of the
	// loop above split between tables and nodes, so the order is listed apart.
	if active.ManualOrder {
		exported := map[string]bool{}
		for _, t := range cf.Tables {
			exported[t.NodeID] = true
		}
		for _, a := range cf.Nodes {
			exported[a.NodeID] = true
		}
		for _, n := range active.Nodes {
			if id := nodeStr(n, "id"); exported[id] {
				cf.Order = append(cf.Order, id)
			}
		}
	}

	// Clean up cross-node references so linked charts and exercise chains never
	// point to omitted nodes, and linked charts don't carry stale inline SQL.
	exportedIDs := map[string]bool{}
	queryOrChartIDs := map[string]bool{}
	for _, t := range cf.Tables {
		if t.NodeID != "" {
			exportedIDs[t.NodeID] = true
		}
	}
	for _, a := range cf.Nodes {
		if a.NodeID != "" {
			exportedIDs[a.NodeID] = true
			if a.Type == "query" || a.Type == "chart" {
				queryOrChartIDs[a.NodeID] = true
			}
		}
	}
	for i := range cf.Nodes {
		switch cf.Nodes[i].Type {
		case "chart":
			if cf.Nodes[i].SourceID != "" {
				if exportedIDs[cf.Nodes[i].SourceID] {
					cf.Nodes[i].SQL = ""
				} else {
					cf.Nodes[i].SourceID = ""
				}
			}
		case "exercise":
			if cf.Nodes[i].NextID != "" && !exportedIDs[cf.Nodes[i].NextID] {
				cf.Nodes[i].NextID = ""
			}
		}
	}

	seenParamCard := map[string]bool{}
	for _, cardName := range paramCards {
		cardName = strings.TrimSpace(cardName)
		if cardName == "" || seenParamCard[cardName] {
			continue
		}
		seenParamCard[cardName] = true
		omitted = append(omitted, fmt.Sprintf("Query-variable values on %q (defaults in SQL are kept)", cardName))
	}

	views, viewsOmitted := exportViews(active.Views, exportedIDs)
	cf.Views = views
	omitted = append(omitted, viewsOmitted...)

	filteredExplore, exploreOmitted := filterExploreLayouts(explore, queryOrChartIDs)
	if len(filteredExplore) > 0 {
		cf.Explore = filteredExplore
	}
	omitted = append(omitted, exploreOmitted...)

	return cf, tables, omitted
}

func filterExploreLayouts(tabs []workspace.ExploreLayout, allowed map[string]bool) ([]workspace.ExploreLayout, []string) {
	var (
		out     []workspace.ExploreLayout
		omitted []string
	)
	for _, tab := range tabs {
		name := strings.TrimSpace(tab.Name)
		if name == "" {
			name = "Explore"
		}
		var rows [][]string
		panes := 0
		truncated := false
		for _, row := range tab.Rows {
			var kept []string
			for _, id := range row {
				if !allowed[id] {
					continue
				}
				if panes >= maxExplorePanes {
					truncated = true
					break
				}
				kept = append(kept, id)
				panes++
			}
			if len(kept) > 0 {
				rows = append(rows, kept)
			}
			if truncated {
				break
			}
		}
		if panes == 0 {
			continue
		}
		if truncated {
			omitted = append(omitted, fmt.Sprintf("Explore tab %q truncated to %d panes", name, maxExplorePanes))
		}
		out = append(out, workspace.ExploreLayout{
			Name:      name,
			Dashboard: tab.Dashboard,
			Rows:      rows,
		})
	}
	if len(out) > maxExploreTabs {
		omitted = append(omitted, fmt.Sprintf("%d Explore tab(s) beyond the %d-tab limit", len(out)-maxExploreTabs, maxExploreTabs))
		out = out[:maxExploreTabs]
	}
	return out, omitted
}

// sanitizeTableName removes path separators, traversal segments, quotes, and
// control characters from a table name while preserving ordinary SQL table
// names unchanged.
func sanitizeTableName(raw string) string {
	s := strings.TrimSpace(raw)
	var b strings.Builder
	b.Grow(len(s))
	changed := false
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == ';' || r == '"' || r == '\'' || r == '`' || r < 0x20 || r == 0x7f:
			b.WriteByte('_')
			changed = true
		default:
			b.WriteRune(r)
		}
	}
	s = b.String()
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", "_")
		changed = true
	}
	if changed {
		s = strings.Trim(s, "_.")
	}
	if s == "" || s == "." {
		return "table"
	}
	return s
}

func uniqueTableName(base string, used map[string]bool) string {
	if !used[strings.ToLower(base)] {
		used[strings.ToLower(base)] = true
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s_%d", base, i)
		if !used[strings.ToLower(cand)] {
			used[strings.ToLower(cand)] = true
			return cand
		}
	}
}

// sanitizeCSVStem turns a table name into a safe, lowercase bare filename stem
// containing only [a-z0-9_-].
func sanitizeCSVStem(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.TrimSuffix(s, ".csv")
	var b strings.Builder
	prevSep := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
			prevSep = false
		default:
			if !prevSep && b.Len() > 0 {
				b.WriteByte('_')
				prevSep = true
			}
		}
	}
	stem := strings.Trim(b.String(), "_-")
	if len(stem) > 60 {
		stem = strings.Trim(stem[:60], "_-")
	}
	if stem == "" {
		return "table"
	}
	return stem
}

func uniqueCSVFilename(tableName string, used map[string]bool) string {
	stem := sanitizeCSVStem(tableName)
	cand := stem + ".csv"
	if !used[cand] {
		used[cand] = true
		return cand
	}
	for i := 2; ; i++ {
		cand = fmt.Sprintf("%s_%d.csv", stem, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

func normalizeTags(tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= MaxTags {
			break
		}
	}
	return out
}

func renderREADME(m Manifest, cf sampledata.CanvasFile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n", m.Title, m.Description)
	if len(cf.Tables) > 0 {
		b.WriteString("\n## Tables\n\n")
		for _, t := range cf.Tables {
			fmt.Fprintf(&b, "- `%s` (`%s`)\n", t.Name, t.File)
		}
	}
	b.WriteString("\n## Open in sql.garden\n\n")
	b.WriteString("Open this folder in sql.garden with **File → Open Template Folder…**, or validate it with:\n\n")
	b.WriteString("```sh\nsqlgarden template check .\n```\n\n---\n\n")
	fmt.Fprintf(&b, "Author: %s · License: %s\n", m.Author, m.License)
	return b.String()
}

func marshalPretty(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func nodeStr(n workspace.Node, key string) string {
	s, _ := n[key].(string)
	return s
}

func nodeFloat(n workspace.Node, key string) float64 {
	switch v := n[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

func nodePositiveFloat(n workspace.Node, key string) float64 {
	if f := nodeFloat(n, key); f > 0 {
		return f
	}
	return 0
}

func nodeFloatPtr(n workspace.Node, key string) *float64 {
	v, ok := n[key]
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		return &x
	case int:
		f := float64(x)
		return &f
	case int64:
		f := float64(x)
		return &f
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return &f
		}
	}
	return nil
}

func nodeInt(n workspace.Node, key string) int {
	switch v := n[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	case int64:
		return int(v)
	}
	return 0
}

func hasConnection(n workspace.Node, key string) bool {
	v, ok := n[key]
	if !ok || v == nil {
		return false
	}
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	cat, _ := m["catalog"].(string)
	sch, _ := m["schema"].(string)
	return strings.TrimSpace(cat) != "" || strings.TrimSpace(sch) != ""
}

func decodeNodeField[T any](v any) T {
	var zero T
	if v == nil {
		return zero
	}
	b, err := json.Marshal(v)
	if err != nil {
		return zero
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero
	}
	return out
}
