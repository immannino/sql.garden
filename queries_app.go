package main

// Query files (queries/*.sql) for the app: listing them, and saving one that
// was opened in an Explore pane. Nothing here runs SQL.

import (
	"context"
	"crypto/sha256"
	"errors"

	"sql.garden/internal/workspace"
)

// QueryFileEntry is a query file as the app lists it.
type QueryFileEntry struct {
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Dialect     string   `json:"dialect"`
	Tags        []string `json:"tags"`
	SQL         string   `json:"sql"`
	// Where it runs until the user picks otherwise; an empty catalog means the
	// workspace's own tables. An empty schema means a Postgres server.
	Catalog string `json:"catalog"`
	Schema  string `json:"schema"`
}

// ListQueryFiles lists the open folder's query files; none without a folder.
func (a *App) ListQueryFiles(ctx context.Context) []QueryFileEntry {
	out := []QueryFileEntry{}
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok {
		return out
	}
	files, _ := workspace.ReadQueries(fs.dir)
	for _, f := range files {
		e := QueryFileEntry{Path: f.Path, Name: f.Name, Description: f.Description, Dialect: f.Dialect, Tags: f.Tags, SQL: f.SQL}
		if c := f.CardConnection(); c != nil {
			e.Catalog, _ = c["catalog"].(string)
			e.Schema, _ = c["schema"].(string)
		}
		out = append(out, e)
	}
	return out
}

// SaveQueryFile writes sql to a query file the app loaded as base.
func (a *App) SaveQueryFile(ctx context.Context, path, base, sql string) error {
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok {
		return errors.New("no workspace folder is open")
	}
	return fs.saveQuery(path, base, sql)
}

func (s *folderStore) saveQuery(path, base, sql string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held.Load() {
		return errSQLUnderReview
	}
	b, err := workspace.SaveQuerySQL(s.dir, path, base, sql)
	if err != nil {
		return err
	}
	s.known[path] = sha256.Sum256(b) // the app's own write, not an outside edit
	return nil
}
