package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Opening a workspace folder handed to the app by the OS or another
// process: `sqlgarden open` (macOS: `open -b <bundle id> <folder>`), a
// folder dropped on the Dock icon, or the folder as a command-line argument
// (sql.garden <folder>, which on Windows and Linux a second launch forwards
// to the running app). Web pages can't do this, unlike sqlgarden:// links.

// openFromOS opens dir in a window, or brings forward the window showing it.
// Before the app has started it's queued, and opened once windows exist.
func (a *App) openFromOS(dir string) {
	if dir == "" {
		return
	}
	a.launchMu.Lock()
	if !a.started {
		a.launchOpen = append(a.launchOpen, dir)
		a.launchMu.Unlock()
		return
	}
	a.launchMu.Unlock()
	go a.openWorkspaceFromOS(dir)
}

// appStarted marks the app as started and returns the folders that arrived
// before it had.
func (a *App) appStarted() []string {
	a.launchMu.Lock()
	defer a.launchMu.Unlock()
	a.started = true
	queued := a.launchOpen
	a.launchOpen = nil
	return queued
}

// osFolderStore prepares a folder handed over by the OS: a workspace opens
// as it is; another folder becomes one if the user agrees.
func osFolderStore(dir string) (*folderStore, bool) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		log.Printf("sql.garden: not opening %s: not a folder", dir)
		return nil, false
	}
	if !isWorkspace(dir) && !confirmMakeWorkspace(dir) {
		return nil, false
	}
	fs, err := openFolderStore(dir)
	if err != nil {
		log.Printf("sql.garden: opening %s: %v", dir, err)
		return nil, false
	}
	return fs, true
}

// openWorkspaceFromOS opens the folder once the app is running.
func (a *App) openWorkspaceFromOS(dir string) {
	fs, ok := osFolderStore(dir)
	if !ok {
		return
	}
	if focusWindowShowing(a, storeKey(fs)) {
		return
	}
	if ok, err := a.admit(a.ctx, fs, true); !ok {
		a.reportErr(err)
		return
	}
	a.reportErr(a.openInNewWindow(fs))
	focusWindowShowing(a, storeKey(fs)) // new windows don't always come to the front
}

// folderArgs returns the command-line arguments that are folders, made
// absolute against wd. Flags and other arguments are ignored.
func folderArgs(args []string, wd string) []string {
	var out []string
	for _, arg := range args {
		if arg == "" || arg[0] == '-' {
			continue
		}
		if !filepath.IsAbs(arg) {
			arg = filepath.Join(wd, arg)
		}
		if fi, err := os.Stat(arg); err == nil && fi.IsDir() {
			out = append(out, arg)
		}
	}
	return out
}

// secondInstance handles a second launch on Windows and Linux: the new
// process exits and its folder arguments open here.
func (a *App) secondInstance(data application.SecondInstanceData) {
	args := data.Args
	if len(args) > 0 {
		args = args[1:] // the program itself
	}
	for _, dir := range folderArgs(args, data.WorkingDir) {
		a.openFromOS(dir)
	}
}
