package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sql.garden/internal/workspace"
)

// Folder watching: while a workspace folder is open, sql.garden notices
// edits made outside the app (an editor, git, an agent) and tells the window
// showing it, which reloads from the folder. The folder wins; the app keeps
// its previous version as an undo point.
//
// It polls file sizes and modification times (no OS file events): cheap for
// a workspace's few hundred small files, and the same on every platform.

var watchInterval = 500 * time.Millisecond

// FilesChanged is the workspace:files-changed event's payload.
type FilesChanged struct {
	Files []string `json:"files"` // relative paths, e.g. "canvases/main/nodes/q.query.sql (changed)"
}

// fingerprint maps a watched file to its size and modification time.
type fingerprint map[string][2]int64

// watchFingerprint covers what the watcher reacts to: garden.yml, the
// canvases/ and queries/ trees and data/*.parquet. (.garden/ is the app's own cache.)
func watchFingerprint(dir string) fingerprint {
	fp := fingerprint{}
	add := func(rel string) {
		if info, err := os.Stat(filepath.Join(dir, rel)); err == nil && !info.IsDir() {
			fp[rel] = [2]int64{info.Size(), info.ModTime().UnixNano()}
		}
	}
	add("garden.yml")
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
			info, err := d.Info()
			// A linked file changes where it points, not where the link is.
			if d.Type()&fs.ModeSymlink != 0 {
				info, err = os.Stat(p)
			}
			if err == nil && !info.IsDir() {
				rel, _ := filepath.Rel(dir, p)
				fp[filepath.ToSlash(rel)] = [2]int64{info.Size(), info.ModTime().UnixNano()}
			}
			return nil
		})
	}
	files, _ := filepath.Glob(filepath.Join(dir, "data", "*.parquet"))
	for _, f := range files {
		add("data/" + filepath.Base(f))
	}
	return fp
}

func dataPart(fp fingerprint) fingerprint {
	out := fingerprint{}
	for k, v := range fp {
		if strings.HasPrefix(k, "data/") {
			out[k] = v
		}
	}
	return out
}

func fingerprintsEqual(a, b fingerprint) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func diffFingerprints(before, after fingerprint) []string {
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

// outsideChanges reports files changed since the app last read or wrote the
// workspace: canvas files by content, data files by size and time. Called by
// the watcher once the folder has stopped changing.
func (s *folderStore) outsideChanges() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := diffContent(s.known, snapshotContent(s.dir))
	if s.dataWrites.Load() == 0 {
		changed = append(changed, diffFingerprints(s.knownData, dataPart(watchFingerprint(s.dir)))...)
	}
	sort.Strings(changed)
	return changed
}

// noteData records data/ as the app last left it, so its own table writes
// and deletions don't count as outside changes.
func (s *folderStore) noteData() {
	s.mu.Lock()
	s.knownData = dataPart(watchFingerprint(s.dir))
	s.mu.Unlock()
}

// beginDataWrite / endDataWrite bracket the app writing a table to data/,
// so the watcher doesn't mistake a half-written file for an outside edit.
func (s *folderStore) beginDataWrite() { s.dataWrites.Add(1) }
func (s *folderStore) endDataWrite() {
	s.noteData()
	s.dataWrites.Add(-1)
}

// watch polls the folder until stop is closed, calling notify with the files
// changed outside the app. It waits for the folder to stop changing first
// (editors and git write in several steps), and notifies once per change.
func (s *folderStore) watch(stop <-chan struct{}, notify func([]string) bool) {
	t := time.NewTicker(watchInterval)
	defer t.Stop()
	last := watchFingerprint(s.dir)
	// Not settled yet: the first tick compares with what the app last read,
	// which catches edits made between opening the folder and starting here.
	settled := false
	pending := false // a change that couldn't be delivered yet
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		fp := watchFingerprint(s.dir)
		if !fingerprintsEqual(last, fp) {
			last, settled = fp, false // still changing: wait for it to settle
			continue
		}
		if settled && !pending {
			continue
		}
		settled = true
		changed := s.outsideChanges()
		if len(changed) == 0 {
			pending = false
			continue
		}
		pending = !notify(changed)
	}
}

// watchSession starts watching s's folder, if it has one. The watcher stops
// when the session closes.
func (a *App) watchSession(s *session) {
	fs, ok := s.store.(*folderStore)
	if !ok {
		return
	}
	fs.noteData()
	stop := make(chan struct{})
	s.stopWatch = stop
	go fs.watch(stop, func(files []string) bool {
		return a.notifyFilesChanged(s, files)
	})
}

// notifyFilesChanged tells the window showing s; false if it has no window yet.
func (a *App) notifyFilesChanged(s *session, files []string) bool {
	a.sessions.mu.Lock()
	id := s.winID
	a.sessions.mu.Unlock()
	app := application.Get()
	if id == 0 || app == nil {
		return false
	}
	w, ok := app.Window.GetByID(id)
	if !ok {
		return false
	}
	log.Printf("sql.garden: workspace %s changed outside the app: %s", s.store.Folder(), strings.Join(files, ", "))
	w.EmitEvent("workspace:files-changed", FilesChanged{Files: files})
	return true
}

// dataWriter is implemented by stores that watch data/ (folders).
type dataWriter interface {
	beginDataWrite()
	endDataWrite()
}

var _ dataWriter = (*folderStore)(nil)
