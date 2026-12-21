package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// Saved tables live in DuckDB, which is in-memory, and are reloaded from their
// parquet snapshot on startup. So an INSERT, UPDATE or other change to a saved
// table has to be written back to its snapshot, or it's lost on restart.

// sqlComment matches -- line comments and /* block */ comments.
var sqlComment = regexp.MustCompile(`(?s)--[^\n]*|/\*.*?\*/`)

// changesData reports whether sql may change a table's rows or columns: it
// has a statement starting with one of these keywords (after any WITH
// clause). Reading is the common case, so it errs on the side of saving.
var dataChangeWord = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|MERGE|TRUNCATE|ALTER|COPY|CREATE\s+OR\s+REPLACE)\b`)

func changesData(sql string) bool {
	return dataChangeWord.MatchString(sqlComment.ReplaceAllString(sql, " "))
}

// tablesNamed returns the names in tables that sql mentions, as a bare word
// or double-quoted, ignoring case and comments.
func tablesNamed(sql string, tables []string) []string {
	text := strings.ToLower(sqlComment.ReplaceAllString(sql, " "))
	var out []string
	for _, t := range tables {
		name := strings.ToLower(t)
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		if strings.Contains(text, quoted) || regexp.MustCompile(`(^|[^\w"])`+regexp.QuoteMeta(name)+`($|[^\w"])`).MatchString(text) {
			out = append(out, t)
		}
	}
	return out
}

// saveChangedTables writes the snapshot again for each saved table that sql
// may have changed. It runs after sql succeeded; a failure is logged, not
// returned, since the statement itself worked.
func (a *App) saveChangedTables(ctx context.Context, sql string) {
	if !changesData(sql) {
		return
	}
	saved, err := a.sess(ctx).store.ListTableData()
	if err != nil || len(saved) == 0 {
		return
	}
	names := make([]string, len(saved))
	for i, t := range saved {
		names[i] = t.Name
	}
	for _, name := range tablesNamed(sql, names) {
		if !a.tableExists(ctx, name) {
			continue // dropped or renamed: leave the snapshot as it was
		}
		if err := a.SaveTableData(ctx, name); err != nil {
			fmt.Printf("sql.garden: saving changes to table %q: %v\n", name, err)
		}
	}
}

func (a *App) tableExists(ctx context.Context, name string) bool {
	var n int
	err := a.sess(ctx).duck.QueryRowContext(a.ctx,
		`SELECT count(*) FROM duckdb_tables() WHERE table_name = ? AND database_name = current_database() AND schema_name = 'main'`, name).Scan(&n)
	return err == nil && n > 0
}
