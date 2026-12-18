package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
)

const sampleCanvas = `{"version":2,"activeCanvasId":"tab_1","canvases":[{"id":"tab_1","name":"Main","nodes":[
 {"id":"q1","kind":"query","x":0,"y":0,"w":400,"h":300,"name":"Daily","sql":"SELECT 1 AS x"},
 {"id":"n1","kind":"markdown","x":500,"y":0,"w":300,"h":200,"content":"# Hello"}]}]}`

func TestFolderStoreCreatesAndRoundTrips(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"garden.yml", "AGENTS.md", ".gitignore"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("new workspace is missing %s", f)
		}
	}
	if err := fs.SaveCanvasState(sampleCanvas); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "canvases", "main", "nodes", "daily.query.sql")); err != nil {
		t.Fatalf("query file not written: %v", err)
	}

	// Reopen (a restart) and read it back.
	fs2, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	js, err := fs2.LoadCanvasState()
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Canvases []struct {
			Nodes []map[string]any `json:"nodes"`
		} `json:"canvases"`
	}
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Canvases) != 1 || len(st.Canvases[0].Nodes) != 2 {
		t.Fatalf("read back %s", js)
	}
	if st.Canvases[0].Nodes[0]["sql"] != "SELECT 1 AS x" {
		t.Fatalf("sql = %v", st.Canvases[0].Nodes[0]["sql"])
	}
}

// An edit made outside the app (an editor, git, an agent) is never
// overwritten by the app's next autosave.
func TestFolderStoreRefusesToOverwriteOutsideEdits(t *testing.T) {
	dir := t.TempDir()
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.SaveCanvasState(sampleCanvas); err != nil {
		t.Fatal(err)
	}
	q := filepath.Join(dir, "canvases", "main", "nodes", "daily.query.sql")
	b, _ := os.ReadFile(q)
	edited := strings.Replace(string(b), "SELECT 1 AS x", "SELECT 2 AS x", 1)
	if err := os.WriteFile(q, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	err = fs.SaveCanvasState(sampleCanvas)
	if !errors.Is(err, ErrChangedOnDisk) || !strings.Contains(err.Error(), "daily.query.sql") {
		t.Fatalf("save after outside edit: %v; want ErrChangedOnDisk naming the file", err)
	}
	if b, _ := os.ReadFile(q); string(b) != edited {
		t.Fatal("the outside edit was overwritten")
	}
	if b, err := os.ReadFile(filepath.Join(dir, UnsavedCanvasFile)); err != nil || !strings.Contains(string(b), "SELECT 1 AS x") {
		t.Fatalf("the app's version wasn't kept as an undo point: %v", err)
	}

	// Reloading picks the edit up, and saving works again.
	js, err := fs.LoadCanvasState()
	if err != nil || !strings.Contains(js, "SELECT 2 AS x") {
		t.Fatalf("reload: %v, %s", err, js)
	}
	if err := fs.SaveCanvasState(js); err != nil {
		t.Fatalf("save after reload: %v", err)
	}
}

func TestFolderStoreTables(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	fs, err := openFolderStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.sess(bg).store = fs
	if _, err := a.sess(bg).duck.Exec(`CREATE TABLE "a/b" AS SELECT range AS d FROM range(3)`); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "a/b"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "a_b.parquet")); err != nil {
		t.Fatalf("parquet not in data/: %v", err)
	}
	// A parquet file dropped into data/ by hand is a table too.
	if _, err := a.sess(bg).duck.Exec(`COPY (SELECT 42 AS answer) TO '` + filepath.Join(dir, "data", "dropped.parquet") + `' (FORMAT PARQUET)`); err != nil {
		t.Fatal(err)
	}

	b := newTestApp(t)
	b.sess(bg).store = fs
	restored, err := b.RestoreSavedTables(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restored, []string{"a_b", "dropped"}) {
		t.Fatalf("restored %v", restored)
	}
	if err := b.DeleteTableData(bg, "dropped"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "dropped.parquet")); !os.IsNotExist(err) {
		t.Fatal("DeleteTableData left the parquet file")
	}
}

// Save as Workspace Folder copies canvases and every saved table, then
// switches the session to the folder; later saves go there, not state.db.
func TestSaveAsWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	pdb, err := appstate.OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pdb.Close)
	a := newTestApp(t)
	useAppStore(a, pdb)
	if err := a.SaveCanvasState(bg, sampleCanvas); err != nil {
		t.Fatal(err)
	}
	if _, err := a.sess(bg).duck.Exec(`CREATE TABLE wx AS SELECT 1 AS x`); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveTableData(bg, "wx"); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "new-ws")
	info, err := a.saveAsWorkspace(bg, dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != "folder" || info.Name != "new-ws" {
		t.Fatalf("info = %+v", info)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "wx.parquet")); err != nil {
		t.Fatal("table not copied")
	}
	if got := a.GetWorkspaceInfo(bg); got.Path != info.Path {
		t.Fatalf("session not switched: %+v", got)
	}
	// The new session has a fresh engine: tables come back from the folder.
	if r, err := a.RestoreSavedTables(bg); err != nil || !slices.Equal(r, []string{"wx"}) {
		t.Fatalf("restore in folder: %v %v", r, err)
	}
	if last, _ := pdb.Setting(settingLastWorkspace); last != info.Path {
		t.Fatalf("last workspace = %q", last)
	}
	if rec := a.ListRecentWorkspaces(); len(rec) != 1 || rec[0].Path != info.Path || !rec[0].Exists {
		t.Fatalf("recent = %+v", rec)
	}
	// A restart reopens the folder.
	if st := frontStore(a); st.Folder() != info.Path {
		t.Fatalf("startup store = %q", st.Folder())
	}

	// Closing returns to app storage, which still has the old canvas.
	if _, err := a.CloseWorkspaceFolder(bg); err != nil {
		t.Fatal(err)
	}
	if a.GetWorkspaceInfo(bg).Kind != "app" {
		t.Fatal("still in folder after close")
	}
	if js, _ := a.LoadCanvasState(bg); !strings.Contains(js, "Daily") {
		t.Fatal("app storage lost its canvas")
	}
	if st := frontStore(a); st.Folder() != "" {
		t.Fatal("startup should use app storage after close")
	}
	// Saving into an existing workspace is refused.
	if _, err := a.saveAsWorkspace(bg, dir); err == nil {
		t.Fatal("save-as over a workspace should fail")
	}
}

// frontStore is the workspace the first window shows at launch.
func frontStore(a *App) store {
	ss := a.startupStores()
	return ss[len(ss)-1]
}

func TestStartupStoreFallsBackWhenFolderIsGone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	pdb, err := appstate.OpenDefault()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pdb.Close)
	a := &App{persist: pdb}
	_ = pdb.SetSetting(settingLastWorkspace, filepath.Join(home, "deleted"))
	if st := frontStore(a); st.Folder() != "" {
		t.Fatalf("got %q, want app storage", st.Folder())
	}
}
