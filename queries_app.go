package main

// Query files (queries/*.sql) for the app: listing them, and saving or
// creating them from an Explore pane. Nothing here runs SQL.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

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
		out = append(out, entryOf(f))
	}
	return out
}

func entryOf(f workspace.QueryFile) QueryFileEntry {
	e := QueryFileEntry{Path: f.Path, Name: f.Name, Description: f.Description, Dialect: f.Dialect, Tags: f.Tags, SQL: f.SQL}
	if c := f.CardConnection(); c != nil {
		e.Catalog, _ = c["catalog"].(string)
		e.Schema, _ = c["schema"].(string)
	}
	return e
}

// CreateQueryFile saves sql as a new query file. catalog and schema are where
// it runs: a catalog with no schema is a Postgres server.
func (a *App) CreateQueryFile(ctx context.Context, name, sql, catalog, schema string) (QueryFileEntry, error) {
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok {
		return QueryFileEntry{}, errors.New("open a workspace folder to save query files")
	}
	postgres := ""
	if schema == "" {
		postgres = catalog
	}
	path, err := fs.createQuery(name, sql, postgres)
	if err != nil {
		return QueryFileEntry{}, err
	}
	files, _ := workspace.ReadQueries(fs.dir)
	for _, f := range files {
		if f.Path == path {
			return entryOf(f), nil
		}
	}
	return QueryFileEntry{}, fmt.Errorf("%s was written but can't be read back", path)
}

func (s *folderStore) createQuery(name, sql, postgres string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held.Load() {
		return "", errSQLUnderReview
	}
	path, b, err := workspace.CreateQuery(s.dir, name, sql, postgres)
	if err != nil {
		return "", err
	}
	s.known[path] = sha256.Sum256(b) // the app's own write, not an outside edit
	return path, nil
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
