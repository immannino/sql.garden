package main

// The in-app assistant reads and adds cards. Anything else — imports, edits,
// deletes, SQL that writes or reaches files or the network — needs the user to
// turn on "Allow changes". It is enforced here, where its tools run: what it
// reads (rows, notes, column names) may try to tell the model what to do.
// MCP clients are not affected.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"sql.garden/internal/params"
)

// aiReadTools are the tools allowed without "Allow changes". A tool that isn't
// listed is refused, so a new one is safe until someone adds it.
var aiReadTools = map[string]bool{
	"list_tables": true, "get_workspace": true, "list_workspace_connections": true,
	"list_canvases": true, "list_canvas_nodes": true, "run_query": true,
	"create_canvas": true, "switch_canvas": true, "focus_node": true, "fit_view": true,
	"add_query_node": true, "add_chart_node": true, "add_markdown_node": true,
	"add_test_node": true, "add_exercise_node": true, "add_section": true,
	"add_explore_tab": true,
	"list_views":      true,
}

const aiRefusedHint = `. The user has "Allow changes" off: don't work around this, tell them what you wanted to do so they can turn it on`

// execAITool is execTool for the in-app assistant. It also records the step.
func (a *App) execAITool(ctx context.Context, s AISettings, name string, input map[string]any, actions *[]CanvasAction) string {
	step := AIStep{Tool: name}
	step.SQL, _ = input["sql"].(string)
	var result string
	var err error
	if !s.AllowChanges {
		err = a.checkAITool(ctx, name, input)
	}
	if err != nil {
		step.Error = "refused: " + err.Error()
		result = "error: " + step.Error + aiRefusedHint
	} else {
		result = a.execTool(ctx, name, input, actions)
		if msg, failed := strings.CutPrefix(result, "error: "); failed {
			step.Error = msg
		}
	}
	if s.steps != nil {
		*s.steps = append(*s.steps, step)
	}
	return result
}

// Markdown that loads something when drawn, which would send whatever its
// address holds to another server.
var aiRemoteContent = regexp.MustCompile(`!\[|<[A-Za-z!/]`)

func (a *App) checkAITool(ctx context.Context, name string, input map[string]any) error {
	if !aiReadTools[name] {
		return fmt.Errorf("%s changes things", name)
	}
	for _, key := range []string{"content", "prompt", "success_text"} {
		if s, _ := input[key].(string); aiRemoteContent.MatchString(s) {
			return errors.New("images and HTML aren't allowed in text")
		}
	}
	if s, _ := input["mermaid_code"].(string); strings.Contains(s, "://") || strings.Contains(strings.ToLower(s), "<img") {
		return errors.New("links and images aren't allowed in diagrams")
	}
	if asTableArg(input) {
		return errors.New("as_table creates a table")
	}
	query, _ := input["sql"].(string)
	if strings.TrimSpace(query) == "" {
		return nil
	}
	// SQL sent to a Postgres server runs in a read-only transaction. run_query
	// has no connection: it always runs here.
	if c := connectionArg(input); c != nil && c.Schema == "" && name != "run_query" {
		if a.sess(ctx).pg.get(c.Catalog) == nil {
			return fmt.Errorf("%s isn't a connected Postgres server", c.Catalog)
		}
		return nil
	}
	return a.checkReadOnlySQL(ctx, query)
}

var (
	// Table functions that only make rows. Everything else is refused: many
	// read files or URLs, or run SQL given as text.
	aiTableFunctions = map[string]bool{"range": true, "generate_series": true, "unnest": true}
	// Functions that read the environment or move a sequence.
	aiBlockedFunctions = map[string]bool{"getenv": true, "nextval": true, "currval": true, "setval": true}
	// A CTE named like a file could stand in for one outside its scope.
	aiPlainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_ ]*$`)
)

// checkReadOnlySQL accepts one SELECT, as DuckDB's own parser reads it, whose
// sources are tables and views that exist. A name that is neither could be
// opened as a file or URL.
func (a *App) checkReadOnlySQL(ctx context.Context, query string) error {
	// Variables are filled from their defaults, as when a new card runs.
	bound, err := params.Bind(query, nil, params.DuckDB)
	if err != nil {
		return fmt.Errorf("give every query variable a default: %w", err)
	}
	db := a.sess(ctx).duck
	var parsed string
	if err := db.QueryRowContext(a.ctx, `SELECT json_serialize_sql(?::VARCHAR)::VARCHAR`, bound).Scan(&parsed); err != nil {
		return fmt.Errorf("the query couldn't be checked: %w", err)
	}
	var tree struct {
		Error      bool   `json:"error"`
		Message    string `json:"error_message"`
		Statements []any  `json:"statements"`
	}
	if err := json.Unmarshal([]byte(parsed), &tree); err != nil {
		return fmt.Errorf("the query couldn't be checked: %w", err)
	}
	if tree.Error || len(tree.Statements) != 1 {
		return fmt.Errorf("only a single SELECT can run (%s)", tree.Message)
	}

	known := map[string]bool{}
	rows, err := db.QueryContext(a.ctx, `
		SELECT database_name, schema_name, table_name FROM duckdb_tables()
		UNION ALL SELECT database_name, schema_name, view_name FROM duckdb_views()`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var catalog, schema, table string
		if err := rows.Scan(&catalog, &schema, &table); err != nil {
			return err
		}
		for _, n := range [][3]string{{"", "", table}, {"", schema, table}, {catalog, "", table}, {catalog, schema, table}, {"", catalog, table}} {
			known[tableKey(n[0], n[1], n[2])] = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	ctes := map[string]bool{}
	var tables []string
	var walk func(v any) error
	walk = func(v any) error {
		switch v := v.(type) {
		case []any:
			for _, c := range v {
				if err := walk(c); err != nil {
					return err
				}
			}
		case map[string]any:
			str := func(k string) string { s, _ := v[k].(string); return s }
			if m, ok := v["cte_map"].(map[string]any); ok {
				entries, _ := m["map"].([]any)
				for _, e := range entries {
					entry, _ := e.(map[string]any)
					name, _ := entry["key"].(string)
					if !aiPlainName.MatchString(name) {
						return fmt.Errorf("name the CTE %q with letters, digits and _", name)
					}
					ctes[strings.ToLower(name)] = true
				}
			}
			switch str("type") {
			case "BASE_TABLE":
				catalog, schema, table := str("catalog_name"), str("schema_name"), str("table_name")
				if catalog == "" && schema == "" {
					tables = append(tables, table)
				} else if !known[tableKey(catalog, schema, table)] {
					return fmt.Errorf("no table or view named %s", strings.Trim(catalog+"."+schema+"."+table, "."))
				}
			case "SHOW_REF":
				if t := strings.Trim(str("table_name"), `"`); t != "" && !known[tableKey("", "", t)] && !strings.HasPrefix(t, "__show") && !strings.HasPrefix(t, "(") {
					return fmt.Errorf("no table or view named %s", t)
				}
			case "TABLE_FUNCTION":
				f, _ := v["function"].(map[string]any)
				name, _ := f["function_name"].(string)
				if !aiTableFunctions[strings.ToLower(name)] {
					return fmt.Errorf("the %s table function isn't allowed", name)
				}
			}
			if str("class") == "FUNCTION" && aiBlockedFunctions[strings.ToLower(str("function_name"))] {
				return fmt.Errorf("the %s function isn't allowed", str("function_name"))
			}
			for _, c := range v {
				if err := walk(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(tree.Statements[0]); err != nil {
		return err
	}
	for _, t := range tables {
		if !ctes[strings.ToLower(t)] && !known[tableKey("", "", t)] {
			return fmt.Errorf("no table or view named %s", t)
		}
	}
	return nil
}

func tableKey(catalog, schema, table string) string {
	return strings.ToLower(catalog + "\x00" + schema + "\x00" + table)
}
