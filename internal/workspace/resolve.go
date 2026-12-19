package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConnectionEntry is one entry of a workspace's connections.yml, as written:
// any field may hold a value or a reference ({ env: NAME } or, for dsn only,
// { keychain: sql.garden/connection:<id> }). Resolve turns it into a
// connection string.
type ConnectionEntry struct {
	ID       string
	Name     string
	Alias    string // as queries use it: alias.schema.table
	Type     string // postgres | mysql | sqlite | duckdb | s3
	ReadOnly bool   // true unless read_only: false

	fields map[string]*yaml.Node
}

// ReadConnections reads the workspace's connections.yml. A missing file is
// no connections, not an error.
func ReadConnections(dir string) ([]ConnectionEntry, error) {
	b, err := os.ReadFile(filepath.Join(dir, ConnectionsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Connections []map[string]yaml.Node `yaml:"connections"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", ConnectionsFile, err)
	}
	var out []ConnectionEntry
	for i, raw := range doc.Connections {
		f := make(map[string]*yaml.Node, len(raw))
		for k, n := range raw {
			n := n
			f[k] = &n
		}
		e := ConnectionEntry{fields: f, ReadOnly: true}
		e.ID = plain(f["id"])
		e.Name = plain(f["name"])
		e.Alias = plain(f["alias"])
		e.Type = strings.ToLower(plain(f["type"]))
		if e.Alias == "" && e.Name == "" {
			return nil, fmt.Errorf("%s: connection %d has no name or alias", ConnectionsFile, i+1)
		}
		if e.Alias == "" {
			e.Alias = Alias(e.Name)
		}
		if e.Name == "" {
			e.Name = e.Alias
		}
		if n := f["read_only"]; n != nil && n.Kind == yaml.ScalarNode {
			if b, err := strconv.ParseBool(n.Value); err == nil {
				e.ReadOnly = b
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func plain(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

// Resolver supplies the values references point at.
type Resolver struct {
	// Env looks up { env: NAME }: the active environment, then the process.
	Env func(name string) (string, bool)
	// Keychain reads a credential-store entry by account, in sql.garden's
	// own service. Nil means keychain references can't be resolved.
	Keychain func(account string) (string, error)
}

// Resolved is a connections.yml entry turned into something to connect with.
type Resolved struct {
	DSN string // connection string (JSON config for s3)
	// Target says where it points without secrets, for showing before connecting.
	Target string
	// Variables are the { env: … } names it used, sorted.
	Variables []string
	// Missing are the references that couldn't be resolved: variable names,
	// or "keychain <account>". When it's not empty, DSN is "".
	Missing []string
}

// keychainService is the only credential-store service a workspace may
// refer to, and connection strings the only entries: a workspace file can
// come from anyone, and must not be able to send other secrets to a host it
// chooses.
const keychainService = "sql.garden"

// Resolve builds the entry's connection string, resolving references with r.
func (e ConnectionEntry) Resolve(r Resolver) (Resolved, error) {
	var res Resolved
	used := map[string]bool{}
	missing := map[string]bool{}
	// shown is what a field looks like in Target: its value, or $NAME when
	// its variable isn't set.
	shown := map[string]string{}

	// value reads a field: a scalar, or { env: NAME }. ok is false when the
	// field is absent or its reference couldn't be resolved.
	value := func(key string) (string, bool, error) {
		n := e.fields[key]
		if n == nil {
			return "", false, nil
		}
		switch n.Kind {
		case yaml.ScalarNode:
			if n.Tag == "!!null" {
				return "", false, nil
			}
			return n.Value, true, nil
		case yaml.MappingNode:
			kind, name, err := refOf(n)
			if err != nil {
				return "", false, fmt.Errorf("%s.%s: %w", e.Alias, key, err)
			}
			switch kind {
			case "env":
				used[name] = true
				if r.Env != nil {
					if v, ok := r.Env(name); ok {
						return v, true, nil
					}
				}
				missing[name] = true
				shown[key] = "$" + name
				return "", false, nil
			case "keychain":
				if key != "dsn" {
					return "", false, fmt.Errorf("%s.%s: a keychain reference can only be a whole dsn", e.Alias, key)
				}
				service, account, _ := strings.Cut(name, "/")
				if service != keychainService || !strings.HasPrefix(account, "connection:") {
					return "", false, fmt.Errorf("%s.dsn: only sql.garden's own connection entries can be referred to (got %q)", e.Alias, name)
				}
				if r.Keychain != nil {
					if v, err := r.Keychain(account); err == nil && v != "" {
						return v, true, nil
					}
				}
				missing["keychain "+name] = true
				return "", false, nil
			}
		}
		return "", false, fmt.Errorf("%s.%s: expected a value or { env: NAME }", e.Alias, key)
	}
	options := func() (map[string]string, error) {
		n := e.fields["options"]
		if n == nil || n.Kind != yaml.MappingNode {
			return nil, nil
		}
		opts := map[string]string{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i+1].Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("%s.options.%s: expected a value", e.Alias, n.Content[i].Value)
			}
			opts[n.Content[i].Value] = n.Content[i+1].Value
		}
		return opts, nil
	}
	finish := func() (Resolved, error) {
		for v := range used {
			res.Variables = append(res.Variables, v)
		}
		sort.Strings(res.Variables)
		for m := range missing {
			res.Missing = append(res.Missing, m)
		}
		sort.Strings(res.Missing)
		if len(res.Missing) > 0 {
			res.DSN = ""
		}
		return res, nil
	}

	// A whole connection string, from a variable or the user's own entry.
	if n, ok := e.fields["dsn"]; ok {
		if n.Kind == yaml.ScalarNode {
			return res, fmt.Errorf("%s.dsn: must be a reference like { env: NAME }, never a value", e.Alias)
		}
		dsn, _, err := value("dsn")
		if err != nil {
			return res, err
		}
		res.DSN = dsn
		res.Target = e.Type + " connection string"
		if dsn != "" {
			res.Target = redactDSN(e.Type, dsn)
		}
		return finish()
	}

	get := func(keys ...string) (map[string]string, error) {
		m := map[string]string{}
		for _, k := range keys {
			v, ok, err := value(k)
			if err != nil {
				return nil, err
			}
			if ok {
				m[k] = v
				shown[k] = v
			}
		}
		return m, nil
	}

	switch e.Type {
	case "postgres", "mysql":
		f, err := get("host", "port", "database", "user", "password")
		if err != nil {
			return res, err
		}
		opts, err := options()
		if err != nil {
			return res, err
		}
		if e.fields["host"] == nil {
			return res, fmt.Errorf("%s: no host", e.Alias)
		}
		dbKey := "dbname"
		if e.Type == "mysql" {
			dbKey = "database"
		}
		var parts []string
		add := func(k, v string) {
			if v != "" {
				parts = append(parts, k+"="+kvQuote(v))
			}
		}
		add("host", f["host"])
		add("port", f["port"])
		add(dbKey, f["database"])
		add("user", f["user"])
		add("password", f["password"])
		keys := make([]string, 0, len(opts))
		for k := range opts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, opts[k])
		}
		res.DSN = strings.Join(parts, " ")
		res.Target = e.Type + "://"
		if shown["user"] != "" {
			res.Target += shown["user"] + "@"
		}
		res.Target += shown["host"]
		if shown["port"] != "" {
			res.Target += ":" + shown["port"]
		}
		if shown["database"] != "" {
			res.Target += "/" + shown["database"]
		}
	case "sqlite", "duckdb":
		if _, ok := e.fields["token"]; ok {
			return res, fmt.Errorf("%s: a token can't be filled in from connections.yml; give the whole connection string as dsn: { env: NAME }", e.Alias)
		}
		f, err := get("path")
		if err != nil {
			return res, err
		}
		if e.fields["path"] == nil {
			return res, fmt.Errorf("%s: no path", e.Alias)
		}
		path := f["path"]
		if strings.HasPrefix(path, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				path = filepath.Join(home, path[2:])
			}
		}
		opts, err := options()
		if err != nil {
			return res, err
		}
		res.DSN = path
		if len(opts) > 0 {
			q := url.Values{}
			for k, v := range opts {
				q.Set(k, v)
			}
			res.DSN += "?" + q.Encode()
		}
		res.Target = path
		if path == "" {
			res.Target = shown["path"]
		}
	case "s3":
		f, err := get("bucket", "prefix", "region", "endpoint", "access_key", "secret_key")
		if err != nil {
			return res, err
		}
		if e.fields["bucket"] == nil {
			return res, fmt.Errorf("%s: no bucket", e.Alias)
		}
		cfg := s3Config{Bucket: f["bucket"], Prefix: f["prefix"], Region: f["region"], Endpoint: f["endpoint"], Key: f["access_key"], Secret: f["secret_key"]}
		b, _ := json.Marshal(cfg)
		res.DSN = string(b)
		res.Target = "s3://" + shown["bucket"] + "/" + strings.TrimPrefix(shown["prefix"], "/")
	case "":
		return res, fmt.Errorf("%s: no type", e.Alias)
	default:
		return res, fmt.Errorf("%s: unknown type %q", e.Alias, e.Type)
	}
	return finish()
}

func refOf(n *yaml.Node) (kind, name string, err error) {
	if len(n.Content) != 2 || n.Content[1].Kind != yaml.ScalarNode {
		return "", "", errors.New("expected { env: NAME } or { keychain: ... }")
	}
	kind, name = n.Content[0].Value, n.Content[1].Value
	if (kind != "env" && kind != "keychain") || name == "" {
		return "", "", errors.New("expected { env: NAME } or { keychain: ... }")
	}
	return kind, name, nil
}

// kvQuote quotes a libpq-style value when it needs it.
func kvQuote(v string) string {
	if v != "" && !strings.ContainsAny(v, " '\\\t") {
		return v
	}
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
}

// redactDSN describes a connection string without its secrets.
func redactDSN(typ, dsn string) string {
	if p, ok := parseServerDSN(dsn); ok && (typ == "postgres" || typ == "mysql") {
		t := typ + "://"
		if u := p.fields["user"]; u != "" {
			t += u + "@"
		}
		t += p.fields["host"]
		if port := p.fields["port"]; port != "" {
			t += ":" + port
		}
		if db := p.fields["database"]; db != "" {
			t += "/" + db
		}
		return t
	}
	return typ + " connection string"
}
