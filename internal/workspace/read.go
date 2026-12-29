package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrFormatTooNew is returned for a workspace written by a newer format.
var ErrFormatTooNew = errors.New("workspace format is newer than this version of sql.garden understands")

type gardenFile struct {
	Format   int      `yaml:"format"`
	Name     string   `yaml:"name"`
	Canvases []string `yaml:"canvases"`
	Active   string   `yaml:"active"`
	Explore  []string `yaml:"explore"` // tab files in explore/, in tab order
}

// Manifest is garden.yml.
type Manifest = gardenFile

// Read loads the workspace at dir into the app's canvas state.
//
// It returns an error only when the workspace can't be read at all (no
// garden.yml, or a newer format). Everything else, such as a malformed node
// file or a layout line with no node, is reported as a Problem and skipped.
func Read(dir string) (State, Manifest, []Problem, error) {
	var probs []Problem
	b, err := os.ReadFile(filepath.Join(dir, "garden.yml"))
	if err != nil {
		return State{}, Manifest{}, nil, fmt.Errorf("not a sql.garden workspace (reading garden.yml): %w", err)
	}
	var g gardenFile
	if err := yaml.Unmarshal(b, &g); err != nil {
		return State{}, Manifest{}, nil, fmt.Errorf("garden.yml: %w", err)
	}
	if g.Format == 0 {
		return State{}, g, nil, errors.New("garden.yml: missing `format:`")
	}
	if g.Format > FormatVersion {
		return State{}, g, nil, fmt.Errorf("%w (format %d; this version reads up to %d)", ErrFormatTooNew, g.Format, FormatVersion)
	}

	st := State{Version: 2}
	queries, qprobs := ReadQueries(dir)
	probs = append(probs, qprobs...)
	cards := map[string][]QueryFile{} // by canvas folder
	for _, q := range queries {
		if q.Canvas == "" || !q.Card {
			continue
		}
		if folder := canvasFolderFor(dir, g.Canvases, q.Canvas); folder != "" {
			cards[folder] = append(cards[folder], q)
		} else {
			probs = append(probs, Problem{Warning, q.Path, "no canvas " + q.Canvas})
		}
	}
	for _, folder := range g.Canvases {
		c, ps := readCanvas(dir, folder, cards[folder])
		probs = append(probs, ps...)
		st.Canvases = append(st.Canvases, c)
		if folder == g.Active {
			st.ActiveCanvasID = c.ID
		}
	}
	if st.ActiveCanvasID == "" && len(st.Canvases) > 0 {
		st.ActiveCanvasID = st.Canvases[0].ID
	}

	tabs, tprobs := readExplore(dir, g.Explore)
	st.ExploreTabs, probs = tabs, append(probs, tprobs...)

	// Runtime values (row counts, …) from the local cache, if present.
	if rb, err := os.ReadFile(filepath.Join(dir, ".garden", "runtime.json")); err == nil {
		var rt map[string]map[string]any
		if json.Unmarshal(rb, &rt) == nil {
			for ci := range st.Canvases {
				for _, n := range st.Canvases[ci].Nodes {
					for k, v := range rt[str(n["id"])] {
						if _, set := n[k]; !set {
							n[k] = v
						}
					}
				}
			}
		}
	}
	return st, g, probs, nil
}

type canvasFile struct {
	ID          string               `yaml:"id"`
	Name        string               `yaml:"name"`
	Order       []string             `yaml:"order"`
	ManualOrder bool                 `yaml:"manual_order"`
	Views       []View               `yaml:"views"`
	Layout      map[string]yaml.Node `yaml:"layout"`
}

func isFileCardKey(k string) bool {
	return k == "connection" || slices.ContainsFunc(fileCardFields, func(f struct{ json, file string }) bool { return f.file == k })
}

// canvasFolderFor finds the canvas a query file names, by folder or by name.
func canvasFolderFor(root string, folders []string, want string) string {
	for _, f := range folders {
		if strings.EqualFold(f, want) {
			return f
		}
	}
	for _, f := range folders {
		var c struct {
			Name string `yaml:"name"`
		}
		b, err := os.ReadFile(filepath.Join(root, "canvases", f, "canvas.yml"))
		if err == nil && yaml.Unmarshal(b, &c) == nil && strings.EqualFold(c.Name, want) {
			return f
		}
	}
	return ""
}

func readCanvas(root, folder string, queries []QueryFile) (Canvas, []Problem) {
	var probs []Problem
	rel := func(p ...string) string {
		return filepath.ToSlash(filepath.Join(append([]string{"canvases", folder}, p...)...))
	}
	dir := filepath.Join(root, "canvases", folder)

	c := Canvas{ID: folder, Name: folder, Nodes: []Node{}} // never null: the app maps over it
	var cf canvasFile
	if b, err := os.ReadFile(filepath.Join(dir, "canvas.yml")); err != nil {
		probs = append(probs, Problem{Error, rel("canvas.yml"), "missing: " + err.Error()})
	} else if err := yaml.Unmarshal(b, &cf); err != nil {
		probs = append(probs, Problem{Error, rel("canvas.yml"), err.Error()})
	} else {
		c.ID = firstNonEmpty(cf.ID, folder)
		c.Name = firstNonEmpty(cf.Name, folder)
		c.ManualOrder = cf.ManualOrder
		for i, v := range cf.Views {
			if v.ID == "" || v.Name == "" {
				probs = append(probs, Problem{Warning, rel("canvas.yml"), fmt.Sprintf("view %d: needs an `id` and a `name`; ignored", i+1)})
				continue
			}
			if v.Cards == nil {
				v.Cards = []string{} // never null: the app maps over it
			}
			c.Views = append(c.Views, v)
		}
	}

	// Node files.
	byID := map[string]Node{}
	var fileOrder []string
	des, err := os.ReadDir(filepath.Join(dir, "nodes"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		probs = append(probs, Problem{Error, rel("nodes"), err.Error()})
	}
	names := make([]string, 0, len(des))
	for _, de := range des {
		if !de.IsDir() && !strings.HasPrefix(de.Name(), ".") {
			names = append(names, de.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		path := rel("nodes", name)
		kind, ok := kindOfFile(name)
		if !ok {
			probs = append(probs, Problem{Warning, path, "not a node file (expected <slug>.<kind>.<ext>); ignored"})
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "nodes", name))
		if err != nil {
			probs = append(probs, Problem{Error, path, err.Error()})
			continue
		}
		n, err := decodeNodeFile(kind, b)
		if err != nil {
			probs = append(probs, Problem{Error, path, err.Error()})
			continue
		}
		id := str(n["id"])
		if id == "" {
			probs = append(probs, Problem{Error, path, "missing `id`"})
			continue
		}
		if _, dup := byID[id]; dup {
			probs = append(probs, Problem{Error, path, fmt.Sprintf("duplicate id %q", id)})
			continue
		}
		byID[id] = n
		fileOrder = append(fileOrder, id)
	}

	for _, q := range queries {
		if _, dup := byID[q.Path]; !dup {
			byID[q.Path] = q.node()
			fileOrder = append(fileOrder, q.Path)
		}
	}

	// Layout: positions for node files, and the sections themselves.
	for id, ln := range cf.Layout {
		var lay map[string]any
		if err := ln.Decode(&lay); err != nil {
			probs = append(probs, Problem{Error, rel("canvas.yml"), fmt.Sprintf("layout %s: %v", id, err)})
			continue
		}
		n, ok := byID[id]
		if sec, isSection := lay["section"]; isSection {
			if ok {
				probs = append(probs, Problem{Error, rel("canvas.yml"), fmt.Sprintf("layout %s: a section can't also have a node file", id)})
				continue
			}
			n = Node{"kind": "section", "id": id, "name": sec}
			byID[id] = n
			ok = true
		}
		if !ok {
			// A query file whose card was turned off leaves its line behind.
			if !IsQueryPath(id) {
				probs = append(probs, Problem{Warning, rel("canvas.yml"), fmt.Sprintf("layout %s: no node file with this id; ignored", id)})
			}
			continue
		}
		if isFileNode(n) {
			for _, f := range fileCardFields {
				if v, set := lay[f.file]; set {
					n[f.json] = v
				}
			}
		}
		// The connection picked on a file's card, kept here so that picking one
		// doesn't edit the file.
		if on, set := lay["connection"].(map[string]any); set && isFileNode(n) {
			if len(on) == 0 {
				delete(n, "connection")
			} else {
				n["connection"] = on
			}
		}
		for _, f := range layoutFields {
			if v, set := lay[f.file]; set {
				n[f.json] = v
			}
		}
		for k := range lay {
			if k != "section" && !isLayoutFileKey(k) && !(isFileNode(n) && isFileCardKey(k)) {
				probs = append(probs, Problem{Warning, rel("canvas.yml"), fmt.Sprintf("layout %s: unknown field %q; ignored", id, k)})
			}
		}
	}

	// Order: canvas.yml's order, then anything else (new files) by file name.
	seen := map[string]bool{}
	for _, id := range cf.Order {
		if n, ok := byID[id]; ok && !seen[id] {
			c.Nodes = append(c.Nodes, n)
			seen[id] = true
		}
	}
	var rest []string
	for id := range byID {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	pos := map[string]int{}
	for i, id := range fileOrder {
		pos[id] = i
	}
	sort.Slice(rest, func(i, j int) bool {
		pi, iok := pos[rest[i]]
		pj, jok := pos[rest[j]]
		if iok && jok {
			return pi < pj
		}
		if iok != jok {
			return !iok // sections (no file) first: they sit behind
		}
		return rest[i] < rest[j]
	})
	for _, id := range rest {
		c.Nodes = append(c.Nodes, byID[id])
	}

	placeUnpositioned(c.Nodes)
	return c, probs
}

func isLayoutFileKey(k string) bool {
	for _, f := range layoutFields {
		if f.file == k {
			return true
		}
	}
	return false
}

// placeUnpositioned gives nodes without a layout line (files dropped in by
// hand or by an agent) a spot below everything else, stacked.
func placeUnpositioned(nodes []Node) {
	maxBottom, minX := 0.0, 0.0
	first := true
	for _, n := range nodes {
		x, xok := num(n["x"])
		y, yok := num(n["y"])
		if !xok || !yok {
			continue
		}
		h, ok := num(n["h"])
		if !ok {
			h = 200
		}
		if first || x < minX {
			minX = x
		}
		if first || y+h > maxBottom {
			maxBottom = y + h
		}
		first = false
	}
	y := maxBottom + 80
	if first {
		y = 0
	}
	for _, n := range nodes {
		_, xok := n["x"]
		_, yok := n["y"]
		if xok && yok {
			continue
		}
		n["x"] = minX
		n["y"] = y
		h, ok := num(n["h"])
		if !ok {
			h = 200
		}
		y += h + 160
	}
}

func num(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	}
	return 0, false
}

// kindOfFile returns the node kind for a file named <slug>.<kind>.<ext>.
func kindOfFile(name string) (string, bool) {
	parts := strings.Split(name, ".")
	if len(parts) < 3 || parts[0] == "" {
		return "", false
	}
	token, ext := parts[len(parts)-2], parts[len(parts)-1]
	kind := kindForToken(token)
	if specFor(kind).ext != ext {
		return "", false
	}
	return kind, true
}

func decodeNodeFile(kind string, b []byte) (Node, error) {
	spec := specFor(kind)
	n := Node{"kind": kind}
	set := func(fileKey string, v any) error {
		jk := spec.jsonKey(fileKey)
		if jk == "kind" || isLayoutKey(jk) {
			return fmt.Errorf("field %q belongs in canvas.yml, not the node file", fileKey)
		}
		n[jk] = v
		return nil
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")

	switch kind {
	case "query":
		lines := strings.SplitAfter(text, "\n")
		i := 0
		for ; i < len(lines); i++ {
			m := headerLine.FindStringSubmatch(strings.TrimSuffix(lines[i], "\n"))
			// `-- param:` declares a query variable: it's part of the SQL.
			if m == nil || m[1] == "param" {
				break
			}
			var v any
			if err := yaml.Unmarshal([]byte(m[2]), &v); err != nil {
				return nil, fmt.Errorf("header %q: %w", m[1], err)
			}
			if err := set(m[1], v); err != nil {
				return nil, err
			}
		}
		if i < len(lines) && lines[i] == "--\n" {
			i++ // separator before SQL that starts like a header line
		}
		n["sql"] = strings.TrimSuffix(strings.Join(lines[i:], ""), "\n")
		return n, nil

	case "markdown":
		if !strings.HasPrefix(text, "---\n") {
			return nil, errors.New("missing front matter (the file must start with ---)")
		}
		rest := text[len("---\n"):]
		end := strings.Index(rest, "\n---\n")
		var front, body string
		if strings.HasPrefix(rest, "---\n") {
			front, body = "", rest[len("---\n"):]
		} else if end < 0 {
			return nil, errors.New("front matter isn't closed with ---")
		} else {
			front, body = rest[:end+1], rest[end+len("\n---\n"):]
		}
		if err := decodeYAMLFields(front, set); err != nil {
			return nil, err
		}
		n["content"] = strings.TrimSuffix(body, "\n")
		return n, nil
	}

	if err := decodeYAMLFields(text, set); err != nil {
		return nil, err
	}
	return n, nil
}

func decodeYAMLFields(text string, set func(string, any) error) error {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if len(doc.Content) == 0 {
		return nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return errors.New("expected a YAML mapping")
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		var v any
		if err := m.Content[i+1].Decode(&v); err != nil {
			return fmt.Errorf("%s: %w", m.Content[i].Value, err)
		}
		if err := set(m.Content[i].Value, v); err != nil {
			return err
		}
	}
	return nil
}
