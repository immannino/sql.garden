package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Workspace folders (RFC 0001), opt-in: the app keeps using its own storage
// (state.db) until you open or save a folder. The open folder is remembered
// and reopened at the next launch.

const (
	settingLastWorkspace    = "workspace_last"
	settingRecentWorkspaces = "workspace_recent"
	maxRecentWorkspaces     = 8
)

// WorkspaceInfo describes where the calling window's canvases are stored.
type WorkspaceInfo struct {
	Kind string `json:"kind"` // "app" (the app's own storage) or "folder"
	Path string `json:"path"` // the folder, when Kind is "folder"
	Name string `json:"name"` // the folder's workspace name, when Kind is "folder"
}

func infoOf(st store) WorkspaceInfo {
	if fs, ok := st.(*folderStore); ok {
		return WorkspaceInfo{Kind: "folder", Path: fs.dir, Name: fs.name}
	}
	return WorkspaceInfo{Kind: "app"}
}

// GetWorkspaceInfo reports where this window's canvases are stored.
// The window asks when it loads, so this also sets its title.
func (a *App) GetWorkspaceInfo(ctx context.Context) WorkspaceInfo {
	st := a.sess(ctx).store
	if w, ok := ctx.Value(application.WindowKey).(application.Window); ok && w != nil {
		w.SetTitle(windowTitle(st))
	}
	return infoOf(st)
}

// OpenWorkspaceFolder asks for a folder and opens it as this window's
// workspace. A folder that isn't a workspace yet becomes one (after
// confirming, if it already has files in it). Returns the new workspace, or
// Kind "" when the user cancelled. The frontend saves before calling and
// reloads after.
func (a *App) OpenWorkspaceFolder(ctx context.Context) (WorkspaceInfo, error) {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Open Workspace Folder").
		SetMessage("Choose a workspace folder, or an empty folder to start one").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return WorkspaceInfo{}, err
	}
	return a.OpenWorkspacePath(ctx, dir)
}

// OpenWorkspacePath opens dir (e.g. from Open Recent) as this window's workspace.
func (a *App) OpenWorkspacePath(ctx context.Context, dir string) (WorkspaceInfo, error) {
	if !isWorkspace(dir) && !isEmptyDir(dir) {
		if !confirm("Make this folder a workspace?",
			fmt.Sprintf("%s isn't a sql.garden workspace yet. sql.garden will add garden.yml, canvases/, data/, AGENTS.md and .gitignore to it. Existing files aren't touched.", dir),
			"Make Workspace") {
			return WorkspaceInfo{}, nil
		}
	}
	fs, err := openFolderStore(dir)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	if err := a.switchStore(ctx, fs); err != nil {
		return WorkspaceInfo{}, err
	}
	return infoOf(fs), nil
}

// SaveAsWorkspaceFolder writes this window's canvases and saved tables into a
// new workspace folder and switches to it. The frontend saves before calling
// and reloads after.
func (a *App) SaveAsWorkspaceFolder(ctx context.Context) (WorkspaceInfo, error) {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Save as Workspace Folder").
		SetMessage("Choose an empty folder for the workspace").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return WorkspaceInfo{}, err
	}
	return a.saveAsWorkspace(ctx, dir)
}

func (a *App) saveAsWorkspace(ctx context.Context, dir string) (WorkspaceInfo, error) {
	if isWorkspace(dir) {
		return WorkspaceInfo{}, fmt.Errorf("%s is already a workspace; use Open Workspace Folder instead", dir)
	}
	if !isEmptyDir(dir) && !confirm("Save the workspace into this folder?",
		fmt.Sprintf("%s already has files in it. sql.garden will add garden.yml, canvases/, data/, AGENTS.md and .gitignore. Existing files aren't touched.", dir),
		"Save Here") {
		return WorkspaceInfo{}, nil
	}
	cur := a.sess(ctx).store
	js, err := cur.LoadCanvasState()
	if err != nil {
		return WorkspaceInfo{}, fmt.Errorf("reading the current canvases: %w", err)
	}
	tables, err := cur.ListTableData()
	if err != nil {
		return WorkspaceInfo{}, fmt.Errorf("listing saved tables: %w", err)
	}

	fs, err := openFolderStore(dir)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	if js != "" {
		if err := fs.SaveCanvasState(js); err != nil {
			return WorkspaceInfo{}, err
		}
	}
	for _, t := range tables {
		if err := copyFileAtomic(t.path, fs.ParquetPath(t.name)); err != nil {
			return WorkspaceInfo{}, fmt.Errorf("copying table %q: %w", t.name, err)
		}
	}
	if err := a.switchStore(ctx, fs); err != nil {
		return WorkspaceInfo{}, err
	}
	return infoOf(fs), nil
}

// CloseWorkspaceFolder switches this window back to the app's own storage.
// The folder is left as it is. The frontend saves before calling and reloads after.
func (a *App) CloseWorkspaceFolder(ctx context.Context) error {
	return a.switchStore(ctx, appStore{a.persist})
}

// toolGetWorkspace is the get_workspace MCP tool.
func (a *App) toolGetWorkspace(ctx context.Context) string {
	info := infoOf(a.sess(ctx).store)
	if info.Kind != "folder" {
		return "Storage: app (the canvases are in sql.garden's own database, not a folder). The user can move them into a folder with File → Save as Workspace Folder."
	}
	return fmt.Sprintf("Storage: folder\nName: %s\nPath: %s\nThe canvases are plain files in this folder; see AGENTS.md there for the layout. If you edit files directly, the app stops saving and asks the user to reload, so prefer the canvas tools while the user is working in the app.", info.Name, info.Path)
}

// RecentWorkspace is an entry in File → Open Recent.
type RecentWorkspace struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
}

// ListRecentWorkspaces returns recently opened workspace folders, newest first.
func (a *App) ListRecentWorkspaces() []RecentWorkspace {
	var out []RecentWorkspace
	for _, p := range a.recentWorkspaces() {
		out = append(out, RecentWorkspace{Path: p, Name: filepath.Base(p), Exists: isWorkspace(p)})
	}
	return out
}

// switchStore gives the calling window a fresh session (new DuckDB engine)
// on st, remembers the choice, and retitles the window.
func (a *App) switchStore(ctx context.Context, st store) error {
	s, err := newSession(st)
	if err != nil {
		return err
	}
	old := a.bindSession(ctx, s)
	if old != nil && !a.sessionInUse(old) {
		old.close()
	}
	a.rememberWorkspace(st.Folder())
	if w, ok := ctx.Value(application.WindowKey).(application.Window); ok && w != nil {
		w.SetTitle(windowTitle(st))
	}
	if app := application.Get(); app != nil {
		app.Menu.Set(a.buildMenu()) // refresh Open Recent
	}
	return nil
}

func windowTitle(st store) string {
	if fs, ok := st.(*folderStore); ok {
		return fs.name + " — sql.garden"
	}
	return "sql.garden"
}

// startupStore is the store the first window opens with: the workspace folder
// that was open at the last quit, if it still exists, else app storage.
func (a *App) startupStore() store {
	if a.persist != nil {
		if dir, _ := a.persist.getSetting(settingLastWorkspace); dir != "" {
			if isWorkspace(dir) {
				fs, err := openFolderStore(dir)
				if err == nil {
					return fs
				}
				log.Printf("sql.garden: reopening workspace %s: %v", dir, err)
			} else {
				log.Printf("sql.garden: last workspace %s is gone; using app storage", dir)
			}
		}
	}
	return appStore{a.persist}
}

func (a *App) rememberWorkspace(dir string) {
	if a.persist == nil {
		return
	}
	_ = a.persist.saveSetting(settingLastWorkspace, dir)
	if dir == "" {
		return
	}
	recent := []string{dir}
	for _, p := range a.recentWorkspaces() {
		if p != dir && len(recent) < maxRecentWorkspaces {
			recent = append(recent, p)
		}
	}
	b, _ := json.Marshal(recent)
	_ = a.persist.saveSetting(settingRecentWorkspaces, string(b))
}

func (a *App) recentWorkspaces() []string {
	if a.persist == nil {
		return nil
	}
	raw, _ := a.persist.getSetting(settingRecentWorkspaces)
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func isWorkspace(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "garden.yml"))
	return err == nil
}

func isEmptyDir(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	defer f.Close()
	names, _ := f.Readdirnames(-1)
	for _, n := range names {
		if n != ".DS_Store" {
			return false
		}
	}
	return true
}

// confirm shows a native question dialog and reports whether the user chose ok.
func confirm(title, message, ok string) bool {
	app := application.Get()
	if app == nil {
		return false
	}
	answer := make(chan bool, 1)
	d := app.Dialog.Question().SetTitle(title).SetMessage(message)
	yes := d.AddButton(ok).OnClick(func() { answer <- true })
	no := d.AddButton("Cancel").OnClick(func() { answer <- false })
	d.SetDefaultButton(yes)
	d.SetCancelButton(no)
	d.Show()
	return <-answer
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
