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
			continue // renamed, or dropped (see forgetDroppedTables)
		}
		if err := a.SaveTableData(ctx, name); err != nil {
			fmt.Printf("sql.garden: saving changes to table %q: %v\n", name, err)
		}
	}
}

func (a *App) tableExists(ctx context.Context, name string) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	var n int
	err := a.sess(ctx).duck.QueryRowContext(ctx,
		`SELECT count(*) FROM duckdb_tables() WHERE lower(table_name) = lower(?) AND database_name = current_database() AND schema_name = 'main'`, name).Scan(&n)
	return err == nil && n > 0
}

// dropTarget matches DROP TABLE and captures the rest of its statement.
var dropTarget = regexp.MustCompile(`(?i)\bDROP\s+TABLE\s+([^;]*)`)

// savedTablesDropping returns the saved tables that sql has a DROP TABLE for
// and that are loaded now. Call it before running sql: a table that never
// loaded (its snapshot couldn't be read, say) isn't sql's to drop.
func (a *App) savedTablesDropping(ctx context.Context, sql string) []string {
	drops := dropTarget.FindAllStringSubmatch(sqlComment.ReplaceAllString(sql, " "), -1)
	if len(drops) == 0 {
		return nil
	}
	saved, err := a.sess(ctx).store.ListTableData()
	if err != nil {
		return nil
	}
	var targets strings.Builder
	for _, d := range drops {
		targets.WriteString(d[1] + "\n")
	}
	names := make([]string, len(saved))
	for i, t := range saved {
		names[i] = t.Name
	}
	var out []string
	for _, name := range tablesNamed(targets.String(), names) {
		if a.tableExists(ctx, name) {
			out = append(out, name)
		}
	}
	return out
}

// forgetDroppedTables deletes the snapshot of each table in dropping that is
// gone, so it doesn't come back on restart. One that sql created again is
// saved as it is now. In an open transaction it does nothing, since the drop
// may still be rolled back.
func (a *App) forgetDroppedTables(ctx context.Context, dropping []string) {
	if len(dropping) == 0 || a.inTransaction(ctx) {
		return
	}
	for _, name := range dropping {
		act, what := a.DeleteTableData, "deleting the saved copy of"
		if a.tableExists(ctx, name) {
			act, what = a.SaveTableData, "saving changes to"
		}
		if err := act(ctx, name); err != nil {
			fmt.Printf("sql.garden: %s table %q: %v\n", what, name, err)
		}
	}
}

// inTransaction reports whether the session has an open BEGIN: outside one,
// each statement gets its own transaction id. It answers true if it can't tell.
func (a *App) inTransaction(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	var id [2]int64
	for i := range id {
		if err := a.sess(ctx).duck.QueryRowContext(ctx, `SELECT txid_current()`).Scan(&id[i]); err != nil {
			return true
		}
	}
	return id[0] == id[1]
}
