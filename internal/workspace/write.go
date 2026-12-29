package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// WriteOptions control how a workspace is written.
type WriteOptions struct {
	// Name is the workspace name in garden.yml. Defaults to the folder name.
	Name string
}

// Write stores st as a workspace folder at dir, creating it if needed.
//
// Files are written atomically and only when their content changes, so
// sync tools and git see only real edits. A node file left over from a
// rename, or from a node that was deleted, is removed. A node file whose ID
// this write knows nothing about (say, one an agent just dropped in) is left
// alone.
func Write(dir string, st State, opts WriteOptions) error {
	if opts.Name == "" {
		abs, _ := filepath.Abs(dir)
		opts.Name = filepath.Base(abs)
	}
	if err := os.MkdirAll(filepath.Join(dir, "canvases"), 0o755); err != nil {
		return err
	}

	existing := existingCanvasFolders(dir) // canvas id → folder, so a renamed canvas keeps its folder
	used := map[string]bool{}
	folders := make([]string, len(st.Canvases))
	for i, c := range st.Canvases {
		if f, ok := existing[c.ID]; ok && !used[f] {
			folders[i] = f
		} else {
			folders[i] = uniqueName(firstNonEmpty(slugify(c.Name), slugify(c.ID), "canvas"), used)
		}
		used[folders[i]] = true
	}

	// Query files that had a card before this write.
	had := map[string]bool{}
	for _, f := range existing {
		for id := range previousLayoutIDs(filepath.Join(dir, "canvases", f, "canvas.yml")) {
			had[id] = IsQueryPath(id)
		}
	}

	runtime := map[string]map[string]any{}
	for i, c := range st.Canvases {
		for _, n := range c.Nodes {
			if isFileNode(n) {
				had[str(n["id"])] = false
				if err := writeQueryCard(dir, n, folders[i], c.Name); err != nil {
					return fmt.Errorf("%s: %w", str(n["id"]), err)
				}
			}
		}
		rt, err := writeCanvas(dir, filepath.Join(dir, "canvases", folders[i]), c)
		if err != nil {
			return fmt.Errorf("canvas %q: %w", c.Name, err)
		}
		for id, v := range rt {
			runtime[id] = v
		}
	}

	// Canvases that were removed: delete what we know of them.
	for _, f := range existing {
		if !used[f] {
			if err := removeCanvasFolder(filepath.Join(dir, "canvases", f)); err != nil {
				return err
			}
		}
	}

	for p, deleted := range had {
		if deleted {
			if err := dropQueryCard(dir, p); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
		}
	}

	active := ""
	for i, c := range st.Canvases {
		if c.ID == st.ActiveCanvasID {
			active = folders[i]
		}
	}
	var tabFiles []string
	if st.ExploreTabs != nil {
		names, err := writeExplore(dir, st.ExploreTabs)
		if err != nil {
			return err
		}
		tabFiles = names
	} else if b, err := os.ReadFile(filepath.Join(dir, "garden.yml")); err == nil {
		var old gardenFile
		if yaml.Unmarshal(b, &old) == nil {
			tabFiles = old.Explore
		}
	}
	if err := writeYAML(filepath.Join(dir, "garden.yml"), gardenNode(opts.Name, folders, active, tabFiles)); err != nil {
		return err
	}

	if len(runtime) > 0 {
		b, err := json.MarshalIndent(runtime, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, ".garden"), 0o755); err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(dir, ".garden", "runtime.json"), append(b, '\n')); err != nil {
			return err
		}
	}
	if err := writeIfMissing(filepath.Join(dir, ".gitignore"), []byte(gitignore)); err != nil {
		return err
	}
	return writeIfMissing(filepath.Join(dir, "AGENTS.md"), []byte(agentsMD))
}

// writeCanvas writes canvas.yml and the node files, and returns runtime values by node ID.
func writeCanvas(root, dir string, c Canvas) (map[string]map[string]any, error) {
	nodesDir := filepath.Join(dir, "nodes")
	if err := os.MkdirAll(nodesDir, 0o755); err != nil {
		return nil, err
	}
	prevIDs := previousLayoutIDs(filepath.Join(dir, "canvas.yml"))

	layout := &yaml.Node{Kind: yaml.MappingNode}
	order := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	runtime := map[string]map[string]any{}
	written := map[string]bool{}
	ids := map[string]bool{}
	usedFiles := map[string]bool{}

	type entry struct {
		id   string
		node *yaml.Node
	}
	var entries []entry

	for _, n := range c.Nodes {
		id := str(n["id"])
		kind := str(n["kind"])
		if id == "" {
			return nil, fmt.Errorf("a %s node has no id", kind)
		}
		if ids[id] {
			return nil, fmt.Errorf("duplicate node id %q", id)
		}
		ids[id] = true
		order.Content = append(order.Content, scalar(id))

		// Layout line for canvas.yml.
		lay := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		for _, f := range layoutFields {
			if v, ok := n[f.json]; ok {
				if err := appendKV(lay, f.file, v); err != nil {
					return nil, err
				}
			}
		}
		if kind == "section" {
			if err := appendKV(lay, "section", n["name"]); err != nil {
				return nil, err
			}
			for k := range n {
				if !isLayoutKey(k) && k != "kind" && k != "id" && k != "name" {
					return nil, fmt.Errorf("section %q: field %q has no place in the format", id, k)
				}
			}
			entries = append(entries, entry{id, lay})
			continue
		}
		entries = append(entries, entry{id, lay})

		// A query file's card has no node file: the query file is it.
		if isFileNode(n) {
			for _, f := range fileCardFields {
				if v, ok := n[f.json]; ok && v != false && v != nil {
					if err := appendKV(lay, f.file, v); err != nil {
						return nil, err
					}
				}
			}
			if err := appendPick(root, lay, n); err != nil {
				return nil, err
			}
			for k, v := range n {
				if runtimeFields[k] {
					if runtime[id] == nil {
						runtime[id] = map[string]any{}
					}
					runtime[id][k] = v
				}
			}
			continue
		}

		// Content file.
		spec := specFor(kind)
		content := map[string]any{}
		for k, v := range n {
			switch {
			case k == "file": // a copy of a query file's card is its own card
			case k == "kind" || isLayoutKey(k):
			case runtimeFields[k]:
				if runtime[id] == nil {
					runtime[id] = map[string]any{}
				}
				runtime[id][k] = v
			default:
				content[k] = v
			}
		}
		base := firstNonEmpty(slugify(str(n["name"])), slugify(id), "node")
		file := uniqueName(base+"."+spec.token+"."+spec.ext, usedFiles, func(s string, i int) string {
			return fmt.Sprintf("%s-%d.%s.%s", base, i, spec.token, spec.ext)
		})
		usedFiles[file] = true
		data, err := encodeNodeFile(kind, spec, content)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", id, err)
		}
		if err := writeFileAtomic(filepath.Join(nodesDir, file), data); err != nil {
			return nil, err
		}
		written[file] = true
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].id < entries[j].id })
	for _, e := range entries {
		layout.Content = append(layout.Content, scalar(e.id), e.node)
	}

	doc := &yaml.Node{Kind: yaml.MappingNode}
	doc.Content = append(doc.Content,
		scalar("id"), scalar(c.ID),
		scalar("name"), scalar(c.Name),
		scalar("order"), order,
	)
	if c.ManualOrder {
		doc.Content = append(doc.Content, scalar("manual_order"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	if len(c.Views) > 0 {
		var views yaml.Node
		if err := views.Encode(c.Views); err != nil {
			return nil, err
		}
		doc.Content = append(doc.Content, scalar("views"), &views)
	}
	doc.Content = append(doc.Content, scalar("layout"), layout)
	if err := writeYAML(filepath.Join(dir, "canvas.yml"), doc); err != nil {
		return nil, err
	}

	// Remove node files left over from renames and deletions.
	entriesOnDisk, _ := os.ReadDir(nodesDir)
	for _, de := range entriesOnDisk {
		if de.IsDir() || written[de.Name()] {
			continue
		}
		id, ok := nodeFileID(filepath.Join(nodesDir, de.Name()))
		if ok && (ids[id] || prevIDs[id]) {
			if err := os.Remove(filepath.Join(nodesDir, de.Name())); err != nil {
				return nil, err
			}
		}
	}
	return runtime, nil
}

// fileCardFields are a card's own settings, which for a query file's card have
// no node file to live in.
var fileCardFields = []struct{ json, file string }{
	{"isView", "view_table"}, {"refreshInterval", "refresh"}, {"asTable", "as_table"},
}

// appendPick records the connection chosen on a file's card when it isn't the
// one the file suggests.
func appendPick(root string, lay *yaml.Node, n Node) error {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(str(n["file"]))))
	if err != nil {
		return nil
	}
	suggested := parseQueryFile(str(n["file"]), string(b)).CardConnection()
	picked, _ := n["connection"].(map[string]any)
	if str(picked["catalog"]) == str(suggested["catalog"]) && str(picked["schema"]) == str(suggested["schema"]) {
		return nil
	}
	if picked == nil {
		picked = map[string]any{}
	}
	return appendKV(lay, "connection", picked)
}

func isLayoutKey(k string) bool {
	for _, f := range layoutFields {
		if f.json == k {
			return true
		}
	}
	return false
}

// ── Node files ───────────────────────────────────────────────────────────────

// headerLine matches one `-- key: value` header line of a .query.sql file.
var headerLine = regexp.MustCompile(`^-- ([a-z][a-z0-9_]*): (.*)$`)

func encodeNodeFile(kind string, spec kindSpec, content map[string]any) ([]byte, error) {
	switch kind {
	case "query":
		body := str(content["sql"])
		if _, ok := content["sql"].(string); !ok && content["sql"] != nil {
			return nil, errors.New("sql is not a string")
		}
		fields := without(content, "sql")
		keys, byKey, err := fileFields(spec, fields)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		for _, k := range keys {
			v, err := inlineValue(byKey[k])
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&b, "-- %s: %s\n", k, v)
		}
		first, _, _ := strings.Cut(body, "\n")
		if headerLine.MatchString(first) || first == "--" {
			b.WriteString("--\n") // separator: the SQL itself starts like a header line
		}
		b.WriteString(body)
		b.WriteString("\n")
		return b.Bytes(), nil

	case "markdown":
		body := str(content["content"])
		fields := without(content, "content")
		front, err := mappingNode(spec, fields)
		if err != nil {
			return nil, err
		}
		fm, err := marshalYAML(front)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		b.WriteString("---\n")
		b.Write(fm)
		b.WriteString("---\n")
		b.WriteString(body)
		b.WriteString("\n")
		return b.Bytes(), nil
	}

	m, err := mappingNode(spec, content)
	if err != nil {
		return nil, err
	}
	return marshalYAML(m)
}

// fileFields maps a node's content fields to file names, in file order.
func fileFields(spec kindSpec, content map[string]any) ([]string, map[string]any, error) {
	byKey := map[string]any{}
	keys := make([]string, 0, len(content))
	for k, v := range content {
		fk, err := spec.fileKey(k)
		if err != nil {
			return nil, nil, err
		}
		if _, dup := byKey[fk]; dup {
			return nil, nil, fmt.Errorf("two fields map to %q", fk)
		}
		byKey[fk] = v
		keys = append(keys, fk)
	}
	return spec.sortedFileKeys(keys), byKey, nil
}

func mappingNode(spec kindSpec, content map[string]any) (*yaml.Node, error) {
	keys, byKey, err := fileFields(spec, content)
	if err != nil {
		return nil, err
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range keys {
		if err := appendKV(m, k, byKey[k]); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// inlineValue renders a value on one line for a .query.sql header: plain YAML
// when that fits on a line, JSON (which is also YAML) otherwise.
func inlineValue(v any) (string, error) {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		return "", err
	}
	n.Style |= yaml.FlowStyle
	b, err := yaml.Marshal(n)
	if err != nil {
		return "", err
	}
	s := strings.TrimSuffix(string(b), "\n")
	if strings.Contains(s, "\n") {
		j, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		s = string(j)
	}
	return s, nil
}

// ── YAML helpers ─────────────────────────────────────────────────────────────

func scalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func appendKV(m *yaml.Node, key string, v any) error {
	vn := &yaml.Node{}
	if err := vn.Encode(v); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	m.Content = append(m.Content, scalar(key), vn)
	return nil
}

func marshalYAML(n *yaml.Node) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeYAML(path string, n *yaml.Node) error {
	b, err := marshalYAML(n)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, b)
}

func gardenNode(name string, folders []string, active string, tabs []string) *yaml.Node {
	list := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, f := range folders {
		list.Content = append(list.Content, scalar(f))
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	m.Content = append(m.Content,
		scalar("format"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(FormatVersion)},
		scalar("name"), scalar(name),
		scalar("canvases"), list,
	)
	if active != "" {
		m.Content = append(m.Content, scalar("active"), scalar(active))
	}
	if len(tabs) > 0 {
		files := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, t := range tabs {
			files.Content = append(files.Content, scalar(t))
		}
		m.Content = append(m.Content, scalar("explore"), files)
	}
	return m
}

// ── Files ────────────────────────────────────────────────────────────────────

// writeFileAtomic writes via a temp file and rename, and skips identical content.
func writeFileAtomic(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func writeIfMissing(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return writeFileAtomic(path, data)
}

func existingCanvasFolders(dir string) map[string]string {
	out := map[string]string{}
	des, _ := os.ReadDir(filepath.Join(dir, "canvases"))
	for _, de := range des {
		if !de.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "canvases", de.Name(), "canvas.yml"))
		if err != nil {
			continue
		}
		var c struct {
			ID string `yaml:"id"`
		}
		if yaml.Unmarshal(b, &c) == nil && c.ID != "" {
			out[c.ID] = de.Name()
		}
	}
	return out
}

// removeCanvasFolder deletes a removed canvas: its canvas.yml and the node
// files it listed. Files it didn't list (dropped in by hand or by an agent)
// stay, and so does the folder, if anything is left in it.
func removeCanvasFolder(dir string) error {
	prevIDs := previousLayoutIDs(filepath.Join(dir, "canvas.yml"))
	nodesDir := filepath.Join(dir, "nodes")
	des, _ := os.ReadDir(nodesDir)
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		if id, ok := nodeFileID(filepath.Join(nodesDir, de.Name())); ok && prevIDs[id] {
			if err := os.Remove(filepath.Join(nodesDir, de.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(filepath.Join(dir, "canvas.yml")); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(nodesDir) // only if empty
	_ = os.Remove(dir)
	return nil
}

func previousLayoutIDs(canvasYML string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(canvasYML)
	if err != nil {
		return out
	}
	var c struct {
		Order  []string       `yaml:"order"`
		Layout map[string]any `yaml:"layout"`
	}
	if yaml.Unmarshal(b, &c) != nil {
		return out
	}
	for _, id := range c.Order {
		out[id] = true
	}
	for id := range c.Layout {
		out[id] = true
	}
	return out
}

// nodeFileID reads just the id of a node file, if it is one.
func nodeFileID(path string) (string, bool) {
	kind, ok := kindOfFile(filepath.Base(path))
	if !ok {
		return "", false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	n, err := decodeNodeFile(kind, b)
	if err != nil {
		return "", false
	}
	id := str(n["id"])
	return id, id != ""
}

func without(m map[string]any, key string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k != key {
			out[k] = v
		}
	}
	return out
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// uniqueName returns name, or a numbered variant of it, not already in used.
func uniqueName(name string, used map[string]bool, variant ...func(string, int) string) string {
	if !used[name] {
		return name
	}
	v := func(s string, i int) string { return fmt.Sprintf("%s-%d", s, i) }
	if len(variant) > 0 {
		v = variant[0]
	}
	for i := 2; ; i++ {
		if c := v(name, i); !used[c] {
			return c
		}
	}
}

const gitignore = `# sql.garden: local-only cache, history and run logs
.garden/

# Saved table data (parquet). Delete the next line to share table data in git.
data/
`

const agentsMD = `# sql.garden workspace (format 1)

This folder is a sql.garden workspace. You can read and edit it directly.

- ` + "`garden.yml`" + `: format version, workspace name, canvas folders in tab order.
- ` + "`canvases/<folder>/canvas.yml`" + `: the canvas id and name, node ` + "`order`" + ` (the document's reading order when ` + "`manual_order: true`" + `, otherwise position decides), and one layout line per node (x, y, w, h, color; ` + "`hide_on_canvas`" + ` or ` + "`hide_in_document`" + ` hides it from that view, and it still runs; ` + "`doc_view: result`" + ` or ` + "`sql`" + ` shows only that part of a query in the document). Sections are layout entries with a ` + "`section:`" + ` name. ` + "`views`" + ` lists named views of the canvas, each with an ` + "`id`" + `, a ` + "`name`" + ` and the ids of the ` + "`cards`" + ` it shows, in order (` + "`show`" + ` maps a query's id to ` + "`result`" + ` or ` + "`sql`" + `). A view is a document unless it has ` + "`kind: dashboard`" + `, which draws the cards as a grid, and ` + "`every`" + ` there is the seconds between re-runs (30, 60 or 300). ` + "`beside`" + ` lists cards that share a row with the card before them (up to four to a row), and ` + "`widths`" + ` maps a card's id to columns of twelve (3 to 12). A view does not pick up new cards by itself.
- ` + "`explore/<name>.yml`" + `: one saved Explore tab each: its tiled layout (` + "`tree`" + `) and what each pane holds (` + "`panes`" + `). ` + "`garden.yml`" + ` lists them in tab order.
- ` + "`canvases/<folder>/nodes/`" + `: one file per node, named ` + "`<slug>.<kind>.<ext>`" + `:
  - ` + "`*.query.sql`" + `: SQL, with ` + "`-- id:`" + ` / ` + "`-- name:`" + ` header lines.
    Variables are ` + "`$1`" + `, ` + "`$name`" + `, ` + "`@name`" + ` or ` + "`sqlc.arg(name)`" + `; give one a default with a
    ` + "`-- param: name [text|int|number|bool] = value`" + ` comment, which also lets ` + "`sqlgarden test`" + ` run it.
    ` + "`-- connection: {catalog: name, schema: public}`" + ` (or a ` + "`connection:`" + ` key in chart and test files) runs the SQL in that connected database instead of on local tables.
  - ` + "`*.note.md`" + `: Markdown with ` + "`id`" + ` / ` + "`name`" + ` front matter.
  - ` + "`*.chart.yml`" + `, ` + "`*.test.yml`" + `, ` + "`*.table.yml`" + `, …: YAML.
- ` + "`queries/**/*.sql`" + `: plain SQL files. Optional header lines: ` + "`-- name:`" + `, ` + "`-- dialect: duckdb|postgres`" + `,
  ` + "`-- connections: a, b`" + `, ` + "`-- canvas: <name>`" + ` (shows it as a card there) and ` + "`-- card: false`" + `.
  A good place for a new query: no id or layout needed.
- ` + "`data/<table>.parquet`" + `: saved table data.
- ` + "`.garden/`" + `: local cache. Don't edit, don't commit.

Rules:
- Every node file has an ` + "`id`" + ` that never changes. Other nodes refer to it (a chart's ` + "`source:`" + `). Renaming a node changes its file name, not its id.
- To add a node, drop a new file into ` + "`nodes/`" + ` with a new unique id, or run ` + "`sqlgarden new query|note|test|chart <name>`" + `. Without a layout line it's placed automatically.
- Never write secrets (passwords, keys, tokens) anywhere in this folder. ` + "`connections.yml`" + ` lists the connections queries use (by ` + "`alias`" + `, as in ` + "`alias.schema.table`" + `); its secret fields hold a reference, ` + "`{ keychain: ... }`" + ` or ` + "`{ env: ... }`" + `, never a value. Any field can be ` + "`{ env: NAME }`" + ` (for example a host that differs between dev and prod); the user's active environment in the app fills it in when they connect.
- Check your edits with ` + "`sqlgarden lint`" + ` (run inside the folder) and run its tests with ` + "`sqlgarden test`" + `. ` + "`sqlgarden run <query>`" + ` prints a query's result; ` + "`sqlgarden audit`" + ` looks for secrets.
- If the folder is open in the sql.garden app, the app reloads your edits within a second or so and never overwrites them. Its previous version is kept in ` + "`.garden/unsaved-canvas.json`" + ` (and the user can undo back to it).
`

// Init makes dir an empty workspace (one canvas, "Main"), creating the folder
// if needed. Files already in the folder are left alone. It fails if dir is
// already a workspace.
func Init(dir, name string) error {
	if _, err := os.Stat(filepath.Join(dir, "garden.yml")); err == nil {
		return fmt.Errorf("%s is already a workspace", dir)
	}
	empty := State{Version: 2, ActiveCanvasID: "tab_1", Canvases: []Canvas{{ID: "tab_1", Name: "Main", Nodes: []Node{}}}}
	return Write(dir, empty, WriteOptions{Name: name})
}
