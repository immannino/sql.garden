package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// watchFor starts a watcher on fs and returns a function that waits up to d
// for the next notification (nil if none came).
func watchFor(t *testing.T, fs *folderStore) func(d time.Duration) []string {
	t.Helper()
	oldInterval := watchInterval
	watchInterval = 20 * time.Millisecond
	t.Cleanup(func() { watchInterval = oldInterval })

	var mu sync.Mutex
	var got [][]string
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go fs.watch(stop, func(files []string) bool {
		mu.Lock()
		got = append(got, files)
		mu.Unlock()
		return true
	})
	return func(d time.Duration) []string {
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(got) > 0 {
				f := got[0]
				got = got[1:]
				mu.Unlock()
				return f
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		return nil
	}
}

func TestWatchIgnoresTheAppsOwnSaves(t *testing.T) {
	fs, err := openFolderStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	next := watchFor(t, fs)
	if err := fs.SaveCanvasState(sampleCanvas); err != nil {
		t.Fatal(err)
	}
	if got := next(150 * time.Millisecond); got != nil {
		t.Fatalf("the app's own save was reported as an outside change: %v", got)
	}
}

func TestWatchReportsOutsideEditsOnce(t *testing.T) {
	dir := t.TempDir()
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.SaveCanvasState(sampleCanvas); err != nil {
		t.Fatal(err)
	}
	next := watchFor(t, fs)

	q := filepath.Join(dir, "canvases", "main", "nodes", "daily.query.sql")
	b, _ := os.ReadFile(q)
	if err := os.WriteFile(q, []byte(strings.Replace(string(b), "SELECT 1", "SELECT 2", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	got := next(1 * time.Second)
	if !slices.Contains(got, "canvases/main/nodes/daily.query.sql (changed)") {
		t.Fatalf("outside edit not reported: %v", got)
	}
	if again := next(150 * time.Millisecond); again != nil {
		t.Fatalf("reported twice: %v", again)
	}

	// After the window reloads, there's nothing left to report.
	if _, err := fs.LoadCanvasState(); err != nil {
		t.Fatal(err)
	}
	if changed := fs.outsideChanges(); len(changed) != 0 {
		t.Fatalf("after reload: %v", changed)
	}

	// A new node file dropped in by an agent is reported too.
	note := filepath.Join(dir, "canvases", "main", "nodes", "agent.note.md")
	if err := os.WriteFile(note, []byte("---\nid: m_agent\nname: agent\n---\nhi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := next(1 * time.Second); !slices.Contains(got, "canvases/main/nodes/agent.note.md (new)") {
		t.Fatalf("dropped file not reported: %v", got)
	}
}

func TestWatchData(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.sess(bg).store = fs
	fs.noteData()
	next := watchFor(t, fs)

	// The app writing a table isn't an outside change.
	if _, err := a.sess(bg).duck.Exec(`CREATE TABLE mine AS SELECT range AS x FROM range(1000)`); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "mine"); err != nil {
		t.Fatal(err)
	}
	if got := next(150 * time.Millisecond); got != nil {
		t.Fatalf("the app's table write was reported: %v", got)
	}

	// A parquet file dropped in from outside is.
	if _, err := a.sess(bg).duck.Exec(`COPY (SELECT 1 AS y) TO '` + filepath.Join(t.TempDir(), "x.parquet") + `' (FORMAT PARQUET)`); err != nil {
		t.Fatal(err)
	}
	src, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", "x.parquet"))
	b, _ := os.ReadFile(src[0])
	if err := os.WriteFile(filepath.Join(dir, "data", "theirs.parquet"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := next(1 * time.Second); !slices.Contains(got, "data/theirs.parquet (new)") {
		t.Fatalf("dropped parquet not reported: %v", got)
	}

	// Reloading loads it; deleting it outside the app drops the table.
	if r, err := a.RestoreSavedTables(bg); err != nil || !slices.Equal(r, []string{"mine", "theirs"}) {
		t.Fatalf("restore: %v %v", r, err)
	}
	if err := os.Remove(filepath.Join(dir, "data", "theirs.parquet")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RestoreSavedTables(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := a.sess(bg).duck.Exec(`SELECT * FROM theirs`); err == nil {
		t.Fatal("a table whose file was deleted is still there")
	}
	if _, err := a.sess(bg).duck.Exec(`SELECT * FROM mine`); err != nil {
		t.Fatalf("the other table went too: %v", err)
	}
}

func TestClosingASessionStopsItsWatcher(t *testing.T) {
	fs, err := openFolderStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{}
	s, err := newSession(fs)
	if err != nil {
		t.Fatal(err)
	}
	a.watchSession(s)
	if s.stopWatch == nil {
		t.Fatal("no watcher started for a folder session")
	}
	s.close()
	if s.stopWatch != nil {
		t.Fatal("watcher not stopped")
	}
	app := &session{store: appStore{}}
	a.watchSession(app)
	if app.stopWatch != nil {
		t.Fatal("app storage shouldn't be watched")
	}
}

func TestWatchFingerprintFollowsLinkedFiles(t *testing.T) {
	dir, target := t.TempDir(), filepath.Join(t.TempDir(), "q.sql")
	if err := os.WriteFile(target, []byte("SELECT 1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "canvases", "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "canvases", "main", "q.sql")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	before := watchFingerprint(dir)
	if err := os.WriteFile(target, []byte("SELECT 1234"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fingerprintsEqual(before, watchFingerprint(dir)) {
		t.Fatal("an edit to the linked file wasn't noticed")
	}
}
