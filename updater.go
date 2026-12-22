package main

// Updating the app in place: download the latest release's app, check it
// against the release's SHA256SUMS (and on macOS its code signature), put it
// where the running app is, then quit and open the new one.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sql.garden/internal/release"
)

// Replaced in tests.
var (
	updateClient   = release.Client{API: release.DefaultAPI, HTTP: &http.Client{Timeout: 5 * time.Minute}, UserAgent: "sql.garden/" + appVersion}
	appExecutable  = os.Executable
	checkSignature = checkMacSignature
	relaunch       = relaunchAfterExit
	quitApp        = func() { application.Get().Quit() }
)

// appAsset is the release file with the app for this platform.
func appAsset(goos string) string {
	switch goos {
	case "darwin":
		return "sql.garden-macos-universal.zip"
	case "windows":
		return "sql.garden.exe"
	}
	return ""
}

// installTarget is what an update replaces: the .app bundle on macOS, the
// program itself on Windows. It returns why not when it can't update in place.
func installTarget(goos, exe string) (string, error) {
	if appVersion == "dev" || strings.HasPrefix(appVersion, "v0.0.0") {
		return "", errors.New("this is a development build")
	}
	if appAsset(goos) == "" {
		return "", fmt.Errorf("there's no app download for %s", goos)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	target := exe
	if goos == "darwin" {
		target = enclosingAppBundle(exe)
		if target == "" {
			return "", errors.New("sql.garden isn't running from an app bundle")
		}
		if strings.Contains(target, "/AppTranslocation/") {
			return "", errors.New("macOS is running sql.garden from a temporary copy; move it to your Applications folder first")
		}
	}
	// The update is staged next to the target and renamed into place.
	probe, err := os.CreateTemp(filepath.Dir(target), ".sql.garden-update-probe-*")
	if err != nil {
		return "", fmt.Errorf("can't write to %s", filepath.Dir(target))
	}
	probe.Close()
	os.Remove(probe.Name())
	return target, nil
}

// enclosingAppBundle returns the .app that contains path, or "".
func enclosingAppBundle(path string) string {
	p := filepath.ToSlash(path)
	if i := strings.Index(p, ".app/Contents/MacOS/"); i >= 0 {
		return filepath.FromSlash(p[:i+len(".app")])
	}
	return ""
}

// InstallUpdate downloads the latest release, checks it, replaces this copy
// of the app with it, and restarts. It returns only if something went wrong;
// then nothing has changed. The calling window is sent update:progress events
// while the app downloads.
func (a *App) InstallUpdate(window context.Context) error {
	exe, err := appExecutable()
	if err != nil {
		return err
	}
	target, err := installTarget(runtime.GOOS, exe)
	if err != nil {
		return err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	rel, err := updateClient.Fetch(ctx, "")
	if err != nil {
		return err
	}
	if release.Compare(rel.TagName, appVersion) <= 0 {
		return fmt.Errorf("sql.garden %s is the latest", appVersion)
	}
	client := updateClient
	client.Progress = downloadProgress(appAsset(runtime.GOOS), func(percent int) { sendProgress(window, percent) })
	data, err := client.DownloadVerified(ctx, rel, appAsset(runtime.GOOS))
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".sql.garden-update-*")
	if err != nil {
		return err
	}
	if err := replaceApp(runtime.GOOS, target, stage, data); err != nil {
		os.RemoveAll(stage)
		return err
	}
	if err := relaunch(runtime.GOOS, os.Getpid(), target, stage); err != nil {
		return fmt.Errorf("installed %s, but couldn't restart; quit and open sql.garden again: %w", rel.TagName, err)
	}
	quitApp()
	return nil
}

// downloadProgress turns byte counts for the file called name into percentages,
// reporting each one once. A file of unknown size reports nothing.
func downloadProgress(name string, report func(percent int)) func(string, int64, int64) {
	last := -1
	return func(file string, done, total int64) {
		if file != name || total <= 0 {
			return
		}
		if p := int(min(done, total) * 100 / total); p != last {
			last = p
			report(p)
		}
	}
}

// sendProgress tells the window that started the update how far it is.
func sendProgress(window context.Context, percent int) {
	if w, ok := window.Value(application.WindowKey).(application.Window); ok {
		w.EmitEvent("update:progress", percent)
	}
}

// replaceApp puts the downloaded app (data) where target is, using stage (a
// new folder next to target) for the download and the old copy. On any error
// target is left as it was.
func replaceApp(goos, target, stage string, data []byte) error {
	if goos == "windows" {
		next := filepath.Join(stage, filepath.Base(target))
		if err := os.WriteFile(next, data, 0o755); err != nil {
			return err
		}
		// Windows can't overwrite a running program but can rename it.
		old := filepath.Join(stage, "old-"+filepath.Base(target))
		if err := os.Rename(target, old); err != nil {
			return err
		}
		if err := os.Rename(next, target); err != nil {
			_ = os.Rename(old, target)
			return err
		}
		return nil
	}

	zipPath := filepath.Join(stage, "update.zip")
	if err := os.WriteFile(zipPath, data, 0o644); err != nil {
		return err
	}
	unpacked := filepath.Join(stage, "new")
	// ditto keeps the bundle's symlinks and extended attributes, which the
	// code signature covers.
	if out, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, unpacked).CombinedOutput(); err != nil {
		return fmt.Errorf("unpacking the update: %v: %s", err, bytes.TrimSpace(out))
	}
	next := filepath.Join(unpacked, filepath.Base(target))
	if _, err := os.Stat(filepath.Join(next, "Contents", "Info.plist")); err != nil {
		return fmt.Errorf("the update has no %s in it", filepath.Base(target))
	}
	if err := checkSignature(target, next); err != nil {
		return err
	}
	old := filepath.Join(stage, "old.app")
	if err := os.Rename(target, old); err != nil {
		return err
	}
	if err := os.Rename(next, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return nil
}

// checkMacSignature requires next to have a valid code signature, pass
// Gatekeeper, and be signed by the same team as the running app.
func checkMacSignature(current, next string) error {
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", next).CombinedOutput(); err != nil {
		return fmt.Errorf("the update's code signature isn't valid; not installing it: %s", bytes.TrimSpace(out))
	}
	if out, err := exec.Command("/usr/sbin/spctl", "--assess", "--type", "execute", next).CombinedOutput(); err != nil {
		return fmt.Errorf("macOS wouldn't open the update; not installing it: %s", bytes.TrimSpace(out))
	}
	have, want := teamID(next), teamID(current)
	if want == "" || have != want {
		return fmt.Errorf("the update isn't signed by the same developer as this app; not installing it")
	}
	return nil
}

// teamID is the TeamIdentifier of a signed bundle, or "".
func teamID(bundle string) string {
	out, _ := exec.Command("/usr/bin/codesign", "-dv", "--verbose=2", bundle).CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "TeamIdentifier="); ok && v != "not set" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// relaunchAfterExit starts a small detached process that waits for this one
// to exit, opens the updated app and removes the staging folder.
func relaunchAfterExit(goos string, pid int, target, stage string) error {
	var cmd *exec.Cmd
	if goos == "windows" {
		ps := fmt.Sprintf(`Wait-Process -Id %d -ErrorAction SilentlyContinue; Start-Process -FilePath '%s'; Remove-Item -Recurse -Force -LiteralPath '%s' -ErrorAction SilentlyContinue`,
			pid, strings.ReplaceAll(target, "'", "''"), strings.ReplaceAll(stage, "'", "''"))
		cmd = exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	} else {
		cmd = exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; /usr/bin/open "$2"; rm -rf "$3"`,
			"sh", fmt.Sprint(pid), target, stage)
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// cleanUpOldUpdates removes staging folders an update left next to the app
// (a relaunch removes its own; this catches one that didn't run).
func cleanUpOldUpdates() {
	exe, err := appExecutable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	if b := enclosingAppBundle(exe); b != "" {
		dir = filepath.Dir(b)
	}
	old, _ := filepath.Glob(filepath.Join(dir, ".sql.garden-update-*"))
	for _, p := range old {
		if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > time.Minute {
			os.RemoveAll(p)
		}
	}
}
