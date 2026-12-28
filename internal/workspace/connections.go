package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConnectionsFile is the workspace's connection list, relative to its root.
const ConnectionsFile = "connections.yml"

// SavedConnection is one of the app's saved connections, as the app stores it.
// The DSN may hold secrets; nothing from it reaches connections.yml except
// fields known not to be secret.
type SavedConnection struct {
	ID       string
	Name     string
	Type     string // postgres | mysql | sqlite | duckdb | s3
	DSN      string // empty when it couldn't be read (DSNKeychain says where it is)
	ReadOnly bool
	// DSNKeychain is the credential-store entry ("service/account") holding the
	// DSN, when the DSN itself isn't available to the writer.
	DSNKeychain string
}

// Alias is the name a connection is attached as in SQL: lower case, with
// anything but letters, digits and underscores turned into underscores, and a
// db_ prefix when it would start with a digit. The app uses the same rule.
func Alias(name string) string {
	a := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, strings.ToLower(name))
	if a == "" {
		return "connection"
	}
	if a[0] >= '0' && a[0] <= '9' {
		a = "db_" + a
	}
	return a
}

// UsedBy reports whether workspace content (canvas JSON or SQL text) refers to
// the connection: its alias followed by a dot (alias.schema.table), or for S3,
// its bucket's s3:// URL.
func (c SavedConnection) UsedBy(text string) bool {
	if strings.EqualFold(c.Type, "s3") {
		var cfg s3Config
		if json.Unmarshal([]byte(c.DSN), &cfg) == nil && cfg.Bucket != "" {
			return strings.Contains(text, "s3://"+cfg.Bucket+"/") || strings.Contains(text, "s3://"+cfg.Bucket+"'")
		}
		return false
	}
	re := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_."])"?` + regexp.QuoteMeta(Alias(c.Name)) + `"?\.`)
	return re.MatchString(text)
}

// StateText is every string in a canvas state's nodes, one per line: the text
// to search with UsedBy (searching raw JSON would miss escaped quotes).
func StateText(st State) string {
	var b strings.Builder
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			b.WriteString(x)
			b.WriteByte('\n')
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	for _, c := range st.Canvases {
		for _, n := range c.Nodes {
			walk(map[string]any(n))
			// A card can name its connection without the SQL doing so.
			if on, ok := n["connection"].(map[string]any); ok {
				if catalog, _ := on["catalog"].(string); catalog != "" {
					b.WriteString(catalog + ".\n")
				}
			}
		}
	}
	return b.String()
}

type s3Config struct {
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix"`
	Key      string `json:"key"`
	Secret   string `json:"secret"`
	Region   string `json:"region"`
	Endpoint string `json:"endpoint"`
}

// field is one key of a connections.yml entry, in output order.
type field struct {
	key string
	val any // string, int, bool, or ref
}

// ref is a secret reference: { env: NAME } or { keychain: service/account }.
type ref struct{ kind, name string }

// describe turns a saved connection into connections.yml fields. Secrets
// become references; a DSN it can't take apart is never copied.
func describe(c SavedConnection) []field {
	alias := Alias(c.Name)
	env := func(suffix string) ref { return ref{"env", strings.ToUpper(alias) + "_" + suffix} }
	typ := strings.ToLower(c.Type)
	f := []field{{"id", c.ID}, {"name", c.Name}, {"alias", alias}, {"type", typ}}

	opaque := func() []field {
		if c.DSN == "" && c.DSNKeychain != "" {
			return append(f, field{"dsn", ref{"keychain", c.DSNKeychain}})
		}
		return append(f, field{"dsn", env("DSN")})
	}
	if c.DSN == "" {
		return append(opaque(), field{"read_only", c.ReadOnly})
	}

	switch typ {
	case "postgres", "mysql":
		p, ok := parseServerDSN(c.DSN)
		if !ok {
			f = opaque()
			break
		}
		for _, k := range []string{"host", "port", "database", "user"} {
			if v := p.fields[k]; v != "" {
				if k == "port" {
					if n, err := strconv.Atoi(v); err == nil {
						f = append(f, field{k, n})
						continue
					}
				}
				f = append(f, field{k, v})
			}
		}
		if len(p.options) > 0 {
			f = append(f, field{"options", p.options})
		}
		if p.password {
			f = append(f, field{"password", env("PASSWORD")})
		}
	case "sqlite", "duckdb":
		path, query, _ := strings.Cut(c.DSN, "?")
		for _, scheme := range []string{"sqlite://", "sqlite:", "duckdb://", "duckdb:"} {
			path = strings.TrimPrefix(path, scheme)
		}
		var vals url.Values
		if query != "" {
			var err error
			vals, err = url.ParseQuery(query)
			if err != nil {
				return append(opaque(), field{"read_only", c.ReadOnly})
			}
		}
		f = append(f, field{"path", path})
		if query != "" {
			opts := map[string]string{}
			secret := false
			for k, v := range vals {
				if isSecretKey(k) {
					secret = true
				} else if len(v) > 0 {
					opts[k] = v[0]
				}
			}
			if len(opts) > 0 {
				f = append(f, field{"options", opts})
			}
			if secret {
				f = append(f, field{"token", env("TOKEN")})
			}
		}
	case "s3":
		var cfg s3Config
		if err := json.Unmarshal([]byte(c.DSN), &cfg); err != nil {
			f = opaque()
			break
		}
		for _, kv := range [][2]string{{"bucket", cfg.Bucket}, {"prefix", cfg.Prefix}, {"region", cfg.Region}, {"endpoint", cfg.Endpoint}} {
			if kv[1] != "" {
				f = append(f, field{kv[0], kv[1]})
			}
		}
		if cfg.Key != "" || cfg.Secret != "" {
			f = append(f, field{"access_key", env("ACCESS_KEY_ID")}, field{"secret_key", env("SECRET_ACCESS_KEY")})
		} else {
			f = append(f, field{"credentials", ref{"env", "AWS_PROFILE"}})
		}
	default:
		f = opaque()
	}
	return append(f, field{"read_only", c.ReadOnly})
}

var secretWords = []string{"pass", "pwd", "secret", "token", "key"}

func isSecretKey(k string) bool {
	k = strings.ToLower(k)
	for _, w := range secretWords {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

type serverDSN struct {
	fields   map[string]string // host, port, database, user
	options  map[string]string // everything else that isn't secret
	password bool              // the DSN held a password (or other secret)
}

// parseServerDSN reads a postgres or mysql DSN, as a URL
// (postgres://user:pass@host:5432/db?sslmode=require) or as libpq-style
// key=value pairs (host=db user=me password='x y' dbname=prod).
func parseServerDSN(dsn string) (serverDSN, bool) {
	p := serverDSN{fields: map[string]string{}, options: map[string]string{}}
	put := func(k, v string) {
		switch strings.ToLower(k) {
		case "host", "hostaddr":
			p.fields["host"] = v
		case "port":
			p.fields["port"] = v
		case "dbname", "database", "db":
			p.fields["database"] = v
		case "user", "username":
			p.fields["user"] = v
		default:
			if isSecretKey(k) {
				p.password = true
			} else {
				p.options[k] = v
			}
		}
	}
	if u, err := url.Parse(dsn); err == nil && u.Scheme != "" && u.Host != "" {
		put("host", u.Hostname())
		if port := u.Port(); port != "" {
			put("port", port)
		}
		if db := strings.TrimPrefix(u.Path, "/"); db != "" {
			put("dbname", db)
		}
		if u.User != nil {
			if name := u.User.Username(); name != "" {
				put("user", name)
			}
			if _, ok := u.User.Password(); ok {
				p.password = true
			}
		}
		for k, v := range u.Query() {
			if len(v) > 0 {
				put(k, v[0])
			}
		}
		return p, true
	}
	pairs, ok := splitKV(dsn)
	if !ok || len(pairs) == 0 {
		return p, false
	}
	for _, kv := range pairs {
		put(kv[0], kv[1])
	}
	return p, true
}

// splitKV splits libpq-style "key=value key='quoted value'" text.
func splitKV(s string) ([][2]string, bool) {
	var out [][2]string
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i == len(s) {
			return out, true
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq <= 0 {
			return nil, false
		}
		key := strings.TrimSpace(s[i : i+eq])
		if strings.ContainsAny(key, " \t'") {
			return nil, false
		}
		i += eq + 1
		var val strings.Builder
		if i < len(s) && s[i] == '\'' {
			i++
			for {
				if i >= len(s) {
					return nil, false
				}
				if s[i] == '\\' && i+1 < len(s) {
					val.WriteByte(s[i+1])
					i += 2
					continue
				}
				if s[i] == '\'' {
					i++
					break
				}
				val.WriteByte(s[i])
				i++
			}
		} else {
			for i < len(s) && s[i] != ' ' && s[i] != '\t' {
				val.WriteByte(s[i])
				i++
			}
		}
		out = append(out, [2]string{key, val.String()})
	}
}

// ── connections.yml ──────────────────────────────────────────────────────────

const connectionsHeader = `Connections this workspace's queries use. Written by sql.garden; edit freely.
Secrets are never stored here: each one is a reference to an environment
variable ({ env: NAME }) or a credential-store entry ({ keychain: ... }).`

// AddConnections adds the given connections to the workspace's connections.yml,
// creating it if needed. Entries already in the file (by id or alias) are left
// exactly as they are, so hand edits survive. It reports the ids it added.
func AddConnections(dir string, conns []SavedConnection) ([]string, error) {
	path := filepath.Join(dir, ConnectionsFile)
	doc := &yaml.Node{Kind: yaml.DocumentNode}
	root := &yaml.Node{Kind: yaml.MappingNode}
	var list *yaml.Node

	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := yaml.Unmarshal(b, doc); err != nil {
			return nil, fmt.Errorf("%s: %w", ConnectionsFile, err)
		}
		if len(doc.Content) == 0 { // empty file
			doc = &yaml.Node{Kind: yaml.DocumentNode}
		} else if doc.Content[0].Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: expected a mapping with a connections list", ConnectionsFile)
		} else {
			root = doc.Content[0]
		}
	case errors.Is(err, fs.ErrNotExist):
		root.HeadComment = connectionsHeader
	default:
		return nil, err
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{root}
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "connections" {
			list = root.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode}
		root.Content = append(root.Content, scalar("connections"), list)
	} else if list.Kind != yaml.SequenceNode {
		if list.Tag == "!!null" {
			list.Kind, list.Tag, list.Value = yaml.SequenceNode, "", ""
		} else {
			return nil, fmt.Errorf("%s: connections must be a list", ConnectionsFile)
		}
	}
	list.Style = 0 // block style, also for "connections: []"

	have := map[string]bool{}
	for _, e := range list.Content {
		for i := 0; i+1 < len(e.Content); i += 2 {
			switch e.Content[i].Value {
			case "id":
				have["id:"+e.Content[i+1].Value] = true
			case "alias":
				have["alias:"+e.Content[i+1].Value] = true
			case "name":
				have["alias:"+Alias(e.Content[i+1].Value)] = true
			}
		}
	}
	sorted := append([]SavedConnection(nil), conns...)
	sort.SliceStable(sorted, func(i, j int) bool { return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name) })
	var added []string
	for _, c := range sorted {
		if have["id:"+c.ID] || have["alias:"+Alias(c.Name)] {
			continue
		}
		have["id:"+c.ID], have["alias:"+Alias(c.Name)] = true, true
		list.Content = append(list.Content, entryNode(describe(c)))
		added = append(added, c.ID)
	}
	if len(added) == 0 {
		return nil, nil
	}
	out, err := marshalYAML(doc)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return added, writeFileAtomic(path, out)
}

func entryNode(fields []field) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode}
	for _, f := range fields {
		var v *yaml.Node
		switch x := f.val.(type) {
		case string:
			v = scalar(x)
		case int:
			v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(x)}
		case bool:
			v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}
		case ref:
			v = &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{scalar(x.kind), scalar(x.name)}}
		case map[string]string:
			v = &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				v.Content = append(v.Content, scalar(k), scalar(x[k]))
			}
		}
		m.Content = append(m.Content, scalar(f.key), v)
	}
	return m
}
