package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	assertModes = map[string]bool{"no_rows": true, "scalar_equals": true, "row_count": true}
	operators   = map[string]bool{"==": true, ">=": true, "<=": true, ">": true, "<": true}
)

// Validate reads the workspace and checks it beyond parsing: references
// between nodes, test settings, duplicate IDs across canvases, and that
// connections.yml holds no plain-text secrets.
func Validate(dir string) ([]Problem, error) {
	st, m, probs, err := Read(dir)
	if err != nil {
		return nil, err
	}

	folders := m.Canvases
	seenID := map[string]string{} // id → canvas folder
	for ci, c := range st.Canvases {
		folder := c.ID
		if ci < len(folders) {
			folder = folders[ci]
		}
		where := "canvases/" + folder
		ids := map[string]string{}
		for _, n := range c.Nodes {
			ids[str(n["id"])] = str(n["kind"])
		}
		for _, n := range c.Nodes {
			id, kind := str(n["id"]), str(n["kind"])
			if other, dup := seenID[id]; dup {
				probs = append(probs, Problem{Warning, where, fmt.Sprintf("node %s: id also used in canvases/%s", id, other)})
			}
			seenID[id] = folder
			label := fmt.Sprintf("%s %q (%s)", kind, str(n["name"]), id)

			switch kind {
			case "chart":
				if src := str(n["sourceId"]); src != "" {
					if _, ok := ids[src]; !ok {
						probs = append(probs, Problem{Error, where, fmt.Sprintf("%s: source %q is not a node on this canvas", label, src)})
					}
				} else if strings.TrimSpace(str(n["sql"])) == "" {
					probs = append(probs, Problem{Warning, where, label + ": no source and no sql, so it has nothing to plot"})
				}
			case "data":
				if src := str(n["sourceId"]); src != "" {
					if _, ok := ids[src]; !ok {
						probs = append(probs, Problem{Warning, where, fmt.Sprintf("%s: source %q is not a node on this canvas", label, src)})
					}
				}
			case "test":
				mode := str(n["assertionMode"])
				if mode == "" {
					mode = "no_rows"
				}
				if !assertModes[mode] {
					probs = append(probs, Problem{Error, where, fmt.Sprintf("%s: assert must be no_rows, scalar_equals or row_count, not %q", label, mode)})
				}
				if op, set := n["operator"]; set && op != nil && !operators[str(op)] {
					probs = append(probs, Problem{Error, where, fmt.Sprintf("%s: operator must be one of == >= <= > <, not %v", label, op)})
				}
				if v, set := n["expectedValue"]; set && v != nil {
					if _, ok := num(v); !ok {
						probs = append(probs, Problem{Error, where, fmt.Sprintf("%s: expected must be a number, not %v", label, v)})
					}
				}
				if strings.TrimSpace(str(n["sql"])) == "" {
					probs = append(probs, Problem{Error, where, label + ": sql is empty"})
				}
			}
		}
	}

	probs = append(probs, checkConnections(dir)...)
	return probs, nil
}

// secretKeys are connection fields that must hold a reference, never a value.
var secretKeys = map[string]bool{
	"password": true, "secret": true, "token": true, "key": true, "api_key": true,
	"access_key": true, "secret_key": true, "credentials": true, "dsn": true,
}

func checkConnections(dir string) []Problem {
	const path = "connections.yml"
	b, err := os.ReadFile(filepath.Join(dir, path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil // optional file
	}
	if err != nil {
		return []Problem{{Error, path, err.Error()}}
	}
	var f struct {
		Connections []map[string]any `yaml:"connections"`
	}
	if err := yaml.Unmarshal(b, &f); err != nil {
		return []Problem{{Error, path, err.Error()}}
	}
	var probs []Problem
	for i, c := range f.Connections {
		name := firstNonEmpty(str(c["id"]), str(c["name"]), fmt.Sprintf("#%d", i+1))
		for k, v := range c {
			if ref, ok := v.(map[string]any); ok {
				if kcRaw, hasKC := ref["keychain"]; hasKC {
					kc, _ := kcRaw.(string)
					service, account, _ := strings.Cut(kc, "/")
					if k != "dsn" || service != keychainService || !strings.HasPrefix(account, "connection:") || account == "connection:" {
						probs = append(probs, Problem{Error, path, fmt.Sprintf("connection %s: %s: a keychain reference can only be a whole dsn, pointing at a sql.garden connection (sql.garden/connection:<id>)", name, k)})
						continue
					}
				}
				if envRaw, hasEnv := ref["env"]; hasEnv && !secretKeys[k] {
					env, ok := envRaw.(string)
					if !ok || strings.TrimSpace(env) == "" || len(ref) != 1 {
						probs = append(probs, Problem{Error, path, fmt.Sprintf("connection %s: %s must be a reference like { env: NAME }", name, k)})
						continue
					}
				}
			}
			if !secretKeys[k] {
				continue
			}
			ref, ok := v.(map[string]any)
			kc, kcOK := ref["keychain"].(string)
			env, envOK := ref["env"].(string)
			validRef := (kcOK && strings.TrimSpace(kc) != "") || (envOK && strings.TrimSpace(env) != "")
			if !ok || len(ref) != 1 || !validRef {
				probs = append(probs, Problem{Error, path, fmt.Sprintf("connection %s: %s must be a reference like { keychain: ... } or { env: ... }, never a value", name, k)})
			}
		}
	}
	return probs
}

// ── Test nodes ───────────────────────────────────────────────────────────────

// TestSpec is what a test node asserts, with the app's defaults applied.
type TestSpec struct {
	Mode     string  // no_rows | scalar_equals | row_count
	Operator string  // == >= <= > <
	Expected float64 // for scalar_equals and row_count
}

// TestSpecOf reads a test node's assertion, defaulting like the app does.
func TestSpecOf(n Node) TestSpec {
	s := TestSpec{Mode: str(n["assertionMode"]), Operator: str(n["operator"])}
	if s.Mode == "" {
		s.Mode = "no_rows"
	}
	if s.Operator == "" {
		s.Operator = "=="
	}
	s.Expected, _ = num(n["expectedValue"])
	return s
}

// Passes evaluates a test's result rows the way the app's TestCard does:
// no_rows passes on zero rows; scalar_equals compares the first cell of the
// first row (as JavaScript's Number() would read it); row_count compares the
// number of rows.
func (s TestSpec) Passes(rows [][]any) bool {
	switch s.Mode {
	case "no_rows":
		return len(rows) == 0
	case "scalar_equals":
		if len(rows) == 0 || len(rows[0]) == 0 {
			return false
		}
		v, ok := jsNumber(rows[0][0])
		return ok && compare(v, s.Operator, s.Expected)
	case "row_count":
		return compare(float64(len(rows)), s.Operator, s.Expected)
	}
	return false
}

func compare(a float64, op string, b float64) bool {
	switch op {
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	case ">":
		return a > b
	case "<":
		return a < b
	}
	return a == b
}

// jsNumber converts a cell like JavaScript's Number(): null → 0, booleans →
// 0/1, numeric strings parsed (blank → 0), anything else → NaN (not ok).
func jsNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case nil:
		return 0, true
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	case int:
		return float64(t), true
	case int8:
		return float64(t), true
	case int16:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case uint8:
		return float64(t), true
	case uint16:
		return float64(t), true
	case uint32:
		return float64(t), true
	case uint64:
		return float64(t), true
	case float32:
		return float64(t), true
	case float64:
		return t, !math.IsNaN(t)
	case []byte:
		return jsNumber(string(t))
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, true
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && !math.IsNaN(f)
	case fmt.Stringer: // decimals, big integers
		return jsNumber(t.String())
	}
	return 0, false
}
