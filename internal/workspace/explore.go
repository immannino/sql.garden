package workspace

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ExploreDir holds one file per saved Explore tab.
const ExploreDir = "explore"

// A tab is kept as the app serialises it: id, name, dashboard, tree (the tiled
// panes) and panes (what each holds, by pane id). Only the tree's shape is
// checked here, so fields the app adds later survive a round trip.

// validTree reports whether v is a tile layout the app can show.
func validTree(v any, depth int) bool {
	t, ok := v.(map[string]any)
	if !ok || str(t["id"]) == "" || depth > 16 {
		return false
	}
	switch str(t["kind"]) {
	case "pane":
		return slices.Contains([]string{"query", "chart", "schema", "node", "files"}, str(t["view"]))
	case "split":
		switch t["ratio"].(type) {
		case int, float64:
		default:
			return false
		}
		return (t["dir"] == "row" || t["dir"] == "column") && validTree(t["a"], depth+1) && validTree(t["b"], depth+1)
	}
	return false
}

type exploreFile struct {
	file string // name in explore/
	tab  Node
}

// exploreFiles reads the tab files that can be loaded, by file name.
func exploreFiles(dir string) ([]exploreFile, []Problem) {
	var (
		out   []exploreFile
		probs []Problem
	)
	entries, err := os.ReadDir(filepath.Join(dir, ExploreDir))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			probs = append(probs, Problem{Error, ExploreDir, err.Error()})
		}
		return nil, probs
	}
	seen := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".yml") {
			continue
		}
		path := ExploreDir + "/" + name
		b, err := os.ReadFile(filepath.Join(dir, ExploreDir, name))
		if err != nil {
			probs = append(probs, Problem{Error, path, err.Error()})
			continue
		}
		var tab map[string]any
		if err := yaml.Unmarshal(b, &tab); err != nil {
			probs = append(probs, Problem{Error, path, err.Error()})
			continue
		}
		switch id := str(tab["id"]); {
		case id == "":
			probs = append(probs, Problem{Error, path, "missing `id`"})
		case seen[id]:
			probs = append(probs, Problem{Error, path, fmt.Sprintf("duplicate id %q", id)})
		case !validTree(tab["tree"], 0):
			probs = append(probs, Problem{Error, path, "`tree` isn't a layout of panes"})
		default:
			seen[id] = true
			out = append(out, exploreFile{name, tab})
		}
	}
	return out, probs
}

// readExplore returns the saved tabs in order (garden.yml's explore list, then
// the rest by file name), or nil when there are none.
func readExplore(dir string, order []string) ([]Node, []Problem) {
	files, probs := exploreFiles(dir)
	at := func(f exploreFile) int {
		if i := slices.Index(order, strings.TrimSuffix(f.file, ".yml")); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(files, func(a, b exploreFile) int { return at(a) - at(b) })
	var tabs []Node
	for _, f := range files {
		tabs = append(tabs, f.tab)
	}
	return tabs, probs
}

// writeExplore makes explore/ hold tabs, and returns their file names without
// the extension. A tab keeps its file when renamed. Files that can't be loaded
// are left alone.
func writeExplore(dir string, tabs []Node) ([]string, error) {
	files, _ := exploreFiles(dir)
	have := map[string]string{} // id → file
	for _, f := range files {
		have[str(f.tab["id"])] = f.file
	}
	used := map[string]bool{}
	if entries, err := os.ReadDir(filepath.Join(dir, ExploreDir)); err == nil {
		for _, e := range entries {
			used[e.Name()] = true
		}
	}

	var names []string
	kept := map[string]bool{}
	for _, tab := range tabs {
		id := str(tab["id"])
		if id == "" || !validTree(tab["tree"], 0) {
			continue
		}
		file := have[id]
		if file == "" {
			base := firstNonEmpty(slugify(str(tab["name"])), slugify(id), "tab")
			file = uniqueName(base+".yml", used, func(_ string, i int) string { return fmt.Sprintf("%s-%d.yml", base, i) })
		}
		used[file] = true
		if kept[file] {
			continue
		}
		kept[file] = true

		doc := &yaml.Node{Kind: yaml.MappingNode}
		first := []string{"id", "name", "dashboard", "tree", "panes"}
		rest := slices.Sorted(maps.Keys(tab))
		rest = slices.DeleteFunc(rest, func(k string) bool { return slices.Contains(first, k) })
		for _, k := range append(first, rest...) {
			v, ok := tab[k]
			if !ok {
				continue
			}
			var n yaml.Node
			if err := n.Encode(v); err != nil {
				return nil, fmt.Errorf("explore tab %q: %w", id, err)
			}
			doc.Content = append(doc.Content, scalar(k), &n)
		}
		if err := os.MkdirAll(filepath.Join(dir, ExploreDir), 0o755); err != nil {
			return nil, err
		}
		if err := writeYAML(filepath.Join(dir, ExploreDir, file), doc); err != nil {
			return nil, fmt.Errorf("explore tab %q: %w", id, err)
		}
		names = append(names, strings.TrimSuffix(file, ".yml"))
	}

	for _, f := range files {
		if !kept[f.file] {
			if err := os.Remove(filepath.Join(dir, ExploreDir, f.file)); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	_ = os.Remove(filepath.Join(dir, ExploreDir)) // only if empty
	return names, nil
}

// ExploreCode returns the SQL the saved Explore tabs hold, shaped like cards so
// that it's reviewed like theirs.
func (s State) ExploreCode() []Node {
	var out []Node
	for _, tab := range s.ExploreTabs {
		panes, _ := tab["panes"].(map[string]any)
		for _, id := range slices.Sorted(maps.Keys(panes)) {
			p, _ := panes[id].(map[string]any)
			name := str(tab["name"]) + " (Explore)"
			// A query pane runs only when asked, as a query file's card does.
			if sql := str(p["sql"]); sql != "" {
				n := Node{"kind": "query", "id": id, "name": name, "sql": sql, "file": ExploreDir}
				if target, ok := p["target"].(map[string]any); ok {
					n["connection"] = target
				}
				out = append(out, n)
			}
			// A chart pane's own SQL is drawn as soon as the pane shows.
			chart, _ := p["chart"].(map[string]any)
			if sql := str(chart["sql"]); sql != "" {
				n := Node{"kind": "chart", "id": id, "name": name, "sql": sql}
				if on, ok := chart["connection"].(map[string]any); ok {
					n["connection"] = on
				}
				out = append(out, n)
			}
		}
	}
	return out
}
