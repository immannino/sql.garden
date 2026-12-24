// Package params handles query variables: $1, $name, @name and sqlc.arg(name).
//
// A variable is replaced by a literal in the SQL before it runs, so a query
// with variables works everywhere a query does: views, copies and server
// queries included. frontend/src/lib/params.ts is the same thing for the app;
// testdata/cases.json holds what both must do.
package params

import (
	"fmt"
	"regexp"
	"strings"
)

// Dialect is the database the bound SQL is for.
type Dialect string

const (
	DuckDB   Dialect = "duckdb"
	Postgres Dialect = "postgres"
)

// Param is one variable of a query.
type Param struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"` // text, int, number or bool
	Default  *string `json:"default,omitempty"`
	Null     bool    `json:"null,omitempty"`     // the default is NULL
	Optional bool    `json:"optional,omitempty"` // sqlc.narg: empty means NULL
}

type ref struct {
	start, end int
	name       string
	optional   bool
}

var (
	sqlcRef = regexp.MustCompile(`(?i)^sqlc\.(n?arg)\(\s*(?:'([A-Za-z_]\w*)'|"([A-Za-z_]\w*)"|([A-Za-z_]\w*))\s*\)`)
	named   = regexp.MustCompile(`^[$@]([A-Za-z_]\w*)`)
	ordinal = regexp.MustCompile(`^\$[0-9]+`)
	dollar  = regexp.MustCompile(`^\$(?:[A-Za-z_]\w*)?\$`)
	header  = regexp.MustCompile(`^--[ \t]*param:[ \t]*(\$?\w+)(?:[ \t]+(text|int|number|bool))?[ \t]*(?:=[ \t]*(.*?))?[ \t\r]*$`)
	numeric = regexp.MustCompile(`^-?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)
	integer = regexp.MustCompile(`^-?\d+$`)
	prepare = regexp.MustCompile(`(?i)^\s*prepare\b`)
)

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// scan finds the variables and the param headers, skipping strings, quoted
// names and comments.
func scan(sql string) (refs []ref, headers map[string]Param) {
	headers = map[string]Param{}
	n := len(sql)
	// past returns the index after the closing text, or the end.
	past := func(from int, closing string) int {
		if i := strings.Index(sql[from:], closing); i >= 0 {
			return from + i + len(closing)
		}
		return n
	}
	for i := 0; i < n; {
		c := sql[i]
		var prev byte
		if i > 0 {
			prev = sql[i-1]
		}
		switch {
		case c == '\'' || c == '"':
			// E'…' takes backslash escapes.
			escapes := c == '\'' && (prev == 'e' || prev == 'E') && (i < 2 || !isWord(sql[i-2]))
			i++
			for i < n {
				if escapes && sql[i] == '\\' {
					i += 2
					continue
				}
				if sql[i] == c {
					i++
					if i < n && sql[i] == c {
						i++
						continue
					}
					break
				}
				i++
			}
		case strings.HasPrefix(sql[i:], "--"):
			end := strings.IndexByte(sql[i:], '\n')
			if end < 0 {
				end = n - i
			}
			if m := header.FindStringSubmatch(sql[i : i+end]); m != nil {
				p := Param{Name: m[1], Type: m[2]}
				if p.Type == "" {
					p.Type = "text"
				}
				if strings.Contains(sql[i:i+end], "=") {
					v := m[3]
					if strings.EqualFold(v, "null") {
						p.Null = true
					} else {
						if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
							v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
						}
						p.Default = &v
					}
				}
				headers[p.Name] = p
			}
			i += end
		case strings.HasPrefix(sql[i:], "/*"):
			depth := 1
			i += 2
			for i < n && depth > 0 {
				switch {
				case strings.HasPrefix(sql[i:], "/*"):
					depth++
					i += 2
				case strings.HasPrefix(sql[i:], "*/"):
					depth--
					i += 2
				default:
					i++
				}
			}
		case c == '$' && !isWord(prev):
			if tag := dollar.FindString(sql[i:]); tag != "" {
				i = past(i+len(tag), tag)
			} else if m := ordinal.FindString(sql[i:]); m != "" {
				refs = append(refs, ref{start: i, end: i + len(m), name: m})
				i += len(m)
			} else if m := named.FindStringSubmatch(sql[i:]); m != nil {
				refs = append(refs, ref{start: i, end: i + len(m[0]), name: m[1]})
				i += len(m[0])
			} else {
				i++
			}
		case c == '@' && !isWord(prev) && prev != '@' && prev != '<':
			if m := named.FindStringSubmatch(sql[i:]); m != nil {
				refs = append(refs, ref{start: i, end: i + len(m[0]), name: m[1]})
				i += len(m[0])
			} else {
				i++
			}
		case (c == 's' || c == 'S') && !isWord(prev) && prev != '.':
			if m := sqlcRef.FindStringSubmatch(sql[i:]); m != nil {
				refs = append(refs, ref{start: i, end: i + len(m[0]), name: m[2] + m[3] + m[4], optional: strings.EqualFold(m[1], "narg")})
				i += len(m[0])
			} else {
				i++
			}
		default:
			i++
		}
	}
	// A prepared statement's $1 belongs to the database.
	if prepare.MatchString(sql) {
		refs = nil
	}
	return refs, headers
}

// List returns a query's variables, in the order they first appear.
func List(sql string) []Param {
	refs, headers := scan(sql)
	out := []Param{}
	at := map[string]int{}
	for _, r := range refs {
		i, ok := at[r.name]
		if !ok {
			p, has := headers[r.name]
			if !has {
				p = Param{Name: r.name, Type: "text"}
			}
			p.Optional = true
			i = len(out)
			at[r.name] = i
			out = append(out, p)
		}
		// Optional only if every use is.
		out[i].Optional = out[i].Optional && r.optional
	}
	return out
}

// Bind replaces each variable with a literal: the value given for it, else its
// default. SQL without variables comes back unchanged.
func Bind(sql string, values map[string]string, dialect Dialect) (string, error) {
	refs, _ := scan(sql)
	if len(refs) == 0 {
		return sql, nil
	}
	literals := map[string]string{}
	var missing []string
	for _, p := range List(sql) {
		v, given := values[p.Name]
		given = given && v != ""
		switch {
		case given:
		case p.Default != nil:
			v = *p.Default
		case p.Null || p.Optional:
			literals[p.Name] = "NULL"
			continue
		default:
			missing = append(missing, p.Name)
			continue
		}
		lit, err := literal(p, v, dialect)
		if err != nil {
			return "", err
		}
		literals[p.Name] = lit
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("set a value for %s", strings.Join(missing, ", "))
	}
	var b strings.Builder
	last := 0
	for _, r := range refs {
		b.WriteString(sql[last:r.start])
		b.WriteString(literals[r.name])
		last = r.end
	}
	b.WriteString(sql[last:])
	return b.String(), nil
}

func literal(p Param, v string, dialect Dialect) (string, error) {
	switch p.Type {
	case "int", "number":
		s := strings.TrimSpace(v)
		if p.Type == "int" && !integer.MatchString(s) || !numeric.MatchString(s) {
			return "", fmt.Errorf("%s must be a %s, not %q", p.Name, map[string]string{"int": "whole number", "number": "number"}[p.Type], v)
		}
		// Bracketed, so that 5-@x with a negative x isn't a comment.
		if strings.HasPrefix(s, "-") {
			return "(" + s + ")", nil
		}
		return s, nil
	case "bool":
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true":
			return "TRUE", nil
		case "false":
			return "FALSE", nil
		}
		return "", fmt.Errorf("%s must be true or false, not %q", p.Name, v)
	}
	if strings.ContainsRune(v, 0) {
		return "", fmt.Errorf("%s can't contain a zero byte", p.Name)
	}
	// Untyped, so the database reads it as whatever type it's compared with.
	// E'…' reads the same however the server treats backslashes.
	if dialect == Postgres && strings.Contains(v, `\`) {
		return "E'" + strings.ReplaceAll(strings.ReplaceAll(v, `\`, `\\`), "'", "''") + "'", nil
	}
	return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
}
