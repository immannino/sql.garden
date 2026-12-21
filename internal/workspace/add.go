package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// idPrefix is the id prefix for new nodes of each kind.
var idPrefix = map[string]string{
	"query": "q", "markdown": "n", "chart": "c", "test": "t", "table": "d", "data": "d",
	"exercise": "x", "ingest": "i",
}

// NewID returns a random id with the given prefix, such as q_3fa9c2d1.
func NewID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// AddNode writes one node file into a canvas folder's nodes/ and adds its id
// to the end of canvas.yml's order, so nodes keep the order they were added
// in. It adds no layout line: the app places the node below the others, as it
// does for any dropped-in file. n needs "kind" and "name"; an id is generated
// when it has none. It returns the file's path and the node's id.
func AddNode(dir, canvasFolder string, n Node) (string, string, error) {
	st, m, _, err := Read(dir)
	if err != nil {
		return "", "", err
	}
	ci := slices.Index(m.Canvases, canvasFolder)
	if ci < 0 {
		return "", "", fmt.Errorf("no canvas folder %q (have: %s)", canvasFolder, strings.Join(m.Canvases, ", "))
	}
	kind, name := str(n["kind"]), str(n["name"])
	if kind == "" || name == "" {
		return "", "", fmt.Errorf("a node needs a kind and a name")
	}
	ids := map[string]bool{}
	for _, c := range st.Canvases {
		for _, x := range c.Nodes {
			ids[str(x["id"])] = true
		}
	}
	id := str(n["id"])
	if id == "" {
		prefix := idPrefix[kind]
		if prefix == "" {
			prefix = "n"
		}
		for id = NewID(prefix); ids[id]; id = NewID(prefix) {
		}
	} else if ids[id] {
		return "", "", fmt.Errorf("a node with id %q already exists", id)
	}

	spec := specFor(kind)
	content := map[string]any{}
	for k, v := range n {
		if k != "kind" && !isLayoutKey(k) && !runtimeFields[k] {
			content[k] = v
		}
	}
	content["id"] = id
	data, err := encodeNodeFile(kind, spec, content)
	if err != nil {
		return "", "", err
	}

	nodesDir := filepath.Join(dir, "canvases", canvasFolder, "nodes")
	if err := os.MkdirAll(nodesDir, 0o755); err != nil {
		return "", "", err
	}
	used := map[string]bool{}
	if entries, err := os.ReadDir(nodesDir); err == nil {
		for _, e := range entries {
			used[e.Name()] = true
		}
	}
	base := firstNonEmpty(slugify(name), slugify(id), "node")
	file := uniqueName(base+"."+spec.token+"."+spec.ext, used, func(s string, i int) string {
		return fmt.Sprintf("%s-%d.%s.%s", base, i, spec.token, spec.ext)
	})
	path := filepath.Join(nodesDir, file)
	if err := writeFileAtomic(path, data); err != nil {
		return "", "", err
	}
	if err := appendToOrder(filepath.Join(dir, "canvases", canvasFolder, "canvas.yml"), id); err != nil {
		return "", "", err
	}
	return path, id, nil
}

// appendToOrder adds id to the end of a canvas.yml's order list, keeping the
// rest of the file as it is.
func appendToOrder(path, id string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s: can't read it to add the node to its order", path)
	}
	root := doc.Content[0]
	var order *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "order" {
			if root.Content[i+1].Kind != yaml.SequenceNode { // "order:" with nothing after it
				root.Content[i+1] = &yaml.Node{Kind: yaml.SequenceNode}
			}
			order = root.Content[i+1]
		}
	}
	if order == nil {
		order = &yaml.Node{Kind: yaml.SequenceNode}
		root.Content = append(root.Content, scalar("order"), order)
	}
	order.Content = append(order.Content, scalar(id))
	out, err := marshalYAML(&doc)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, out)
}

// AddCanvas adds an empty canvas (a tab in the app) after the others and
// returns its folder name. It only creates the canvas's folder and adds it
// to garden.yml; no other file changes.
func AddCanvas(dir, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("a canvas needs a name")
	}
	gpath := filepath.Join(dir, "garden.yml")
	b, err := os.ReadFile(gpath)
	if err != nil {
		return "", fmt.Errorf("not a sql.garden workspace (reading garden.yml): %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", fmt.Errorf("garden.yml: can't read it to add a canvas")
	}
	root := doc.Content[0]
	var list *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "canvases" {
			list = root.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		root.Content = append(root.Content, scalar("canvases"), list)
	}
	used := map[string]bool{}
	for _, f := range list.Content {
		used[f.Value] = true
	}
	if des, err := os.ReadDir(filepath.Join(dir, "canvases")); err == nil {
		for _, de := range des {
			used[de.Name()] = true // never reuse a folder that's there
		}
	}
	ids := map[string]bool{}
	for id := range existingCanvasFolders(dir) {
		ids[id] = true
	}
	id := NewID("tab")
	for ids[id] {
		id = NewID("tab")
	}
	folder := uniqueName(firstNonEmpty(slugify(name), "canvas"), used)
	if _, err := writeCanvas(filepath.Join(dir, "canvases", folder), Canvas{ID: id, Name: name, Nodes: []Node{}}); err != nil {
		return "", err
	}
	list.Content = append(list.Content, scalar(folder))
	out, err := marshalYAML(&doc)
	if err != nil {
		return "", err
	}
	return folder, writeFileAtomic(gpath, out)
}
