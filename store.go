package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

// A store is where a session keeps its canvases and saved tables: the app's
// own database (state.db, the default), or a workspace folder (RFC 0001).
type store interface {
	// Folder is the workspace folder, or "" for app storage.
	Folder() string
	SaveCanvasState(nodesJSON string) error
	LoadCanvasState() (string, error)
	// ParquetPath is where a table's data is written.
	ParquetPath(table string) string
	RecordTableData(table, path string) error
	TableDataPath(table string) (string, error)
	ListTableData() ([]savedTable, error)
	// RemoveTableData forgets a table and returns its parquet path (to delete).
	RemoveTableData(table string) (string, error)
}

// ── App storage (state.db) ───────────────────────────────────────────────────

// savedTable is a table with a parquet snapshot.
type savedTable = appstate.Table

type appStore struct{ p *appstate.DB }

func (s appStore) Folder() string { return "" }

func (s appStore) SaveCanvasState(js string) error {
	if s.p == nil {
		return nil
	}
	return s.p.SaveCanvasState(js)
}

func (s appStore) LoadCanvasState() (string, error) {
	if s.p == nil {
		return "", nil
	}
	return s.p.LoadCanvasState()
}

func (s appStore) ParquetPath(table string) string {
	if s.p == nil {
		return ""
	}
	return s.p.ParquetPath(table)
}

func (s appStore) RecordTableData(table, path string) error {
	if s.p == nil {
		return nil
	}
	return s.p.RecordTableData(table, path)
}

func (s appStore) TableDataPath(table string) (string, error) {
	if s.p == nil {
		return "", nil
	}
	return s.p.TableDataPath(table)
}

func (s appStore) ListTableData() ([]savedTable, error) {
	if s.p == nil {
		return nil, nil
	}
	return s.p.ListTableData()
}

func (s appStore) RemoveTableData(table string) (string, error) {
	if s.p == nil {
		return "", nil
	}
	return s.p.RemoveTableData(table)
}

// ── Workspace folder ─────────────────────────────────────────────────────────

// ErrChangedOnDisk means files in the workspace folder changed since the app
// last read or wrote them (an editor, git, or an agent). The app doesn't
// overwrite them; the user reloads to pick the changes up.
var ErrChangedOnDisk = errors.New("workspace files changed on disk")

type folderStore struct {
	dir  string
	name string // workspace name from garden.yml

	mu    sync.Mutex
	known map[string][32]byte // content files as last read or written by the app

	knownData  fingerprint     // data/*.parquet as the app last left it
	dataWrites atomic.Int32    // table writes in progress
	held       atomic.Bool     // new SQL awaits review: don't write the old canvas over it
	listed     map[string]bool // tables in data/ at the last RestoreSavedTables
}

// openFolderStore opens dir as a workspace, creating one there when it isn't
// one yet (an empty folder, or one the user chose to turn into a workspace).
func openFolderStore(dir string) (*folderStore, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real // one key per folder, however it was reached
	}
	fs := &folderStore{dir: abs, name: filepath.Base(abs)}
	if _, err := os.Stat(filepath.Join(abs, "garden.yml")); errors.Is(err, os.ErrNotExist) {
		if err := workspace.Init(abs, fs.name); err != nil {
			return nil, fmt.Errorf("creating a workspace in %s: %w", abs, err)
		}
	}
	_, m, _, err := workspace.Read(abs)
	if err != nil {
		return nil, err
	}
	if m.Name != "" {
		fs.name = m.Name
	}
	fs.known = snapshotContent(abs)
	return fs, nil
}

func (s *folderStore) Folder() string { return s.dir }

func (s *folderStore) LoadCanvasState() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, _, probs, err := workspace.Read(s.dir)
	if err != nil {
		return "", err
	}
	for _, p := range probs {
		log.Printf("sql.garden: workspace %s: %s", s.dir, p)
	}
	s.known = snapshotContent(s.dir)
	s.knownData = dataPart(watchFingerprint(s.dir))
	if len(st.Canvases) == 0 {
		return "", nil
	}
	b, err := json.Marshal(st)
	return string(b), err
}

func (s *folderStore) SaveCanvasState(js string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if changed := diffContent(s.known, snapshotContent(s.dir)); len(changed) > 0 {
		// The file wins; keep the app's version as an undo point.
		s.keepUnsaved(js)
		return fmt.Errorf("%w: %s", ErrChangedOnDisk, strings.Join(changed, ", "))
	}
	if s.held.Load() {
		s.keepUnsaved(js)
		return errSQLUnderReview
	}
	var st workspace.State
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		return fmt.Errorf("canvas state: %w", err)
	}
	if err := workspace.Write(s.dir, st, workspace.WriteOptions{Name: s.name}); err != nil {
		s.keepUnsaved(js) // never lose an edit
		return fmt.Errorf("saving to %s (the canvas was kept in .garden/unsaved-canvas.json): %w", s.dir, err)
	}
	s.known = snapshotContent(s.dir)
	return nil
}

// UnsavedCanvasFile holds the app's canvas when it couldn't be saved to the
// folder (outside edits, or a write error), so it can be recovered.
const UnsavedCanvasFile = ".garden/unsaved-canvas.json"

func (s *folderStore) keepUnsaved(js string) {
	p := filepath.Join(s.dir, filepath.FromSlash(UnsavedCanvasFile))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(js), 0o644)
}

func (s *folderStore) ParquetPath(table string) string {
	_ = os.MkdirAll(filepath.Join(s.dir, "data"), 0o755) // DuckDB's COPY won't create it
	return filepath.Join(s.dir, "data", safeFileName(table)+".parquet")
}

// RecordTableData: in a folder, the parquet file existing is the record.
// Track it in s.listed so deleting its file outside the app is caught on the
// next RestoreSavedTables even if RestoreSavedTables hadn't run yet.
func (s *folderStore) RecordTableData(table, _ string) error {
	s.mu.Lock()
	if s.listed == nil {
		s.listed = map[string]bool{}
	}
	s.listed[safeFileName(table)] = true
	s.mu.Unlock()
	return nil
}

func (s *folderStore) TableDataPath(table string) (string, error) {
	p := s.ParquetPath(table)
	if _, err := os.Stat(p); err != nil {
		return "", nil
	}
	return p, nil
}

func (s *folderStore) ListTableData() ([]savedTable, error) {
	files, err := filepath.Glob(filepath.Join(s.dir, "data", "*.parquet"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out := make([]savedTable, 0, len(files))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".parquet")
		out = append(out, savedTable{Name: name, Path: f})
	}
	return out, nil
}

// GoneTables compares present (the tables just read by RestoreSavedTables)
// against what was present at the previous restore, returns the ones whose
// parquet file disappeared, and updates the baseline. ListTableData does not
// touch this baseline so read-only callers (such as tablesync) never erase it.
func (s *folderStore) GoneTables(present []savedTable) []string {
	cur := make(map[string]bool, len(present))
	for _, t := range present {
		cur[t.Name] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var gone []string
	for name := range s.listed {
		if !cur[name] {
			gone = append(gone, name)
		}
	}
	sort.Strings(gone)
	s.listed = cur
	return gone
}

// KeepUnsaved stores the app's canvas as an undo point before it's replaced
// by the folder's version.
func (s *folderStore) KeepUnsaved(js string) { s.keepUnsaved(js) }

func (s *folderStore) RemoveTableData(table string) (string, error) {
	// The app is deleting it, so its file going isn't news at the next restore.
	s.mu.Lock()
	delete(s.listed, safeFileName(table))
	s.mu.Unlock()
	return s.TableDataPath(table)
}

// snapshotContent hashes the workspace's shared content files: garden.yml and
// everything under canvases/. (data/ and .garden/ are written by the app as
// it runs, and aren't edited by hand.)
func snapshotContent(dir string) map[string][32]byte {
	out := map[string][32]byte{}
	if b, err := os.ReadFile(filepath.Join(dir, "garden.yml")); err == nil {
		out["garden.yml"] = sha256.Sum256(b)
	}
	for _, sub := range []string{"canvases", workspace.QueriesDir, workspace.ExploreDir} {
		_ = filepath.WalkDir(filepath.Join(dir, sub), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(rel)] = sha256.Sum256(b)
			return nil
		})
	}
	return out
}

// diffContent lists files added, changed or removed between two snapshots.
func diffContent(before, after map[string][32]byte) []string {
	var out []string
	for k, v := range after {
		if old, ok := before[k]; !ok {
			out = append(out, k+" (new)")
		} else if old != v {
			out = append(out, k+" (changed)")
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			out = append(out, k+" (removed)")
		}
	}
	sort.Strings(out)
	return out
}

// safeFileName replaces characters that can't appear in a file name.
func safeFileName(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
}
