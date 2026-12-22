package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"sql.garden/internal/release"
)

func TestDownloadProgress(t *testing.T) {
	var got []int
	p := downloadProgress("app", func(n int) { got = append(got, n) })
	p("SHA256SUMS", 5, 10) // not the app
	p("app", 5, -1)        // size unknown
	for _, done := range []int64{1, 2, 500, 501, 1000} {
		p("app", done, 1000)
	}
	if want := []int{0, 50, 100}; !slices.Equal(got, want) {
		t.Fatalf("percentages = %v, want %v", got, want)
	}
}

// fakeBundle makes a minimal .app with a marker file.
func fakeBundle(t *testing.T, dir, marker string) string {
	t.Helper()
	app := filepath.Join(dir, "sql.garden.app")
	for _, p := range []string{"Contents/MacOS", "Contents/Resources"} {
		if err := os.MkdirAll(filepath.Join(app, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"Contents/Info.plist": "<plist/>", "Contents/MacOS/sql.garden": "#!/bin/sh\n", "Contents/Resources/marker": marker}
	for p, s := range files {
		if err := os.WriteFile(filepath.Join(app, p), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// zipBundle zips app the way the release does (ditto -c -k --keepParent).
func zipBundle(t *testing.T, app string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "app.zip")
	if b, err := exec.Command("/usr/bin/ditto", "-c", "-k", "--keepParent", app, out).CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v %s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readMarker(t *testing.T, app string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(app, "Contents/Resources/marker"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReplaceAppSwapsBundle(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle update")
	}
	apps := t.TempDir()
	current := fakeBundle(t, apps, "old")
	next := zipBundle(t, fakeBundle(t, t.TempDir(), "new"))

	orig := checkSignature
	t.Cleanup(func() { checkSignature = orig })
	checkSignature = func(cur, nxt string) error { return nil }

	stage, _ := os.MkdirTemp(apps, ".sql.garden-update-*")
	if err := replaceApp("darwin", current, stage, next); err != nil {
		t.Fatal(err)
	}
	if got := readMarker(t, current); got != "new" {
		t.Fatalf("after update the app has %q, want new", got)
	}
	if got := readMarker(t, filepath.Join(stage, "old.app")); got != "old" {
		t.Fatalf("old copy has %q, want old", got)
	}
}

func TestReplaceAppKeepsBundleWhenSignatureFails(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle update")
	}
	apps := t.TempDir()
	current := fakeBundle(t, apps, "old")
	next := zipBundle(t, fakeBundle(t, t.TempDir(), "new"))

	// The real check: the fake update isn't signed.
	stage, _ := os.MkdirTemp(apps, ".sql.garden-update-*")
	err := replaceApp("darwin", current, stage, next)
	if err == nil || !strings.Contains(err.Error(), "not installing") {
		t.Fatalf("err = %v, want a signature error", err)
	}
	if got := readMarker(t, current); got != "old" {
		t.Fatalf("app has %q after a refused update, want old", got)
	}
}

func TestReplaceAppWindowsRenamesRunningProgram(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "sql.garden.exe")
	if err := os.WriteFile(self, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	stage, _ := os.MkdirTemp(dir, ".sql.garden-update-*")
	if err := replaceApp("windows", self, stage, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(self); string(b) != "new" {
		t.Fatalf("program is %q, want new", b)
	}
	if b, _ := os.ReadFile(filepath.Join(stage, "old-sql.garden.exe")); string(b) != "old" {
		t.Fatalf("old copy is %q, want old", b)
	}
}

func TestInstallTarget(t *testing.T) {
	apps := t.TempDir()
	app := fakeBundle(t, apps, "x")
	exe := filepath.Join(app, "Contents/MacOS/sql.garden")
	got, err := installTarget("darwin", exe)
	if err != nil {
		t.Fatal(err)
	}
	if real, _ := filepath.EvalSymlinks(app); got != real {
		t.Fatalf("target = %q, want %q", got, real)
	}
	if _, err := installTarget("darwin", filepath.Join(apps, "sql.garden")); err == nil {
		t.Fatal("a program outside a bundle should not be updatable")
	}
	if _, err := installTarget("linux", exe); err == nil {
		t.Fatal("linux has no app download")
	}
	tr := "/private/var/folders/x/AppTranslocation/ABC/d/sql.garden.app/Contents/MacOS/sql.garden"
	if _, err := installTarget("darwin", tr); err == nil || !strings.Contains(err.Error(), "Applications") {
		t.Fatalf("translocated: err = %v", err)
	}
}

// The whole flow against a fake release: download, checksum, swap, relaunch, quit.
func TestInstallUpdate(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle update")
	}
	apps := t.TempDir()
	current := fakeBundle(t, apps, "old")
	archive := zipBundle(t, fakeBundle(t, t.TempDir(), "new"))
	sum := sha256.Sum256(archive)
	sums := fmt.Sprintf("%s  sql.garden-macos-universal.zip\n", hex.EncodeToString(sum[:]))

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v99.0.0","html_url":"x","assets":[
			  {"name":"sql.garden-macos-universal.zip","browser_download_url":%q},
			  {"name":"SHA256SUMS","browser_download_url":%q}]}`, srv.URL+"/zip", srv.URL+"/sums")
		case "/zip":
			w.Write(archive)
		case "/sums":
			w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	origClient, origExe, origSig, origRelaunch, origQuit := updateClient, appExecutable, checkSignature, relaunch, quitApp
	t.Cleanup(func() {
		updateClient, appExecutable, checkSignature, relaunch, quitApp = origClient, origExe, origSig, origRelaunch, origQuit
	})
	updateClient = release.Client{API: srv.URL + "/releases", HTTP: srv.Client(), UserAgent: "test"}
	appExecutable = func() (string, error) { return filepath.Join(current, "Contents/MacOS/sql.garden"), nil }
	checkSignature = func(cur, nxt string) error { return nil }
	var relaunched, quit bool
	relaunch = func(goos string, pid int, target, stage string) error { relaunched = true; return nil }
	quitApp = func() { quit = true }

	a := newTestApp(t)
	if err := a.InstallUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readMarker(t, current); got != "new" || !relaunched || !quit {
		t.Fatalf("marker %q relaunched %v quit %v", got, relaunched, quit)
	}

	// A file that doesn't match its checksum is refused and nothing changes.
	archive = append(bytes.Clone(archive), 0)
	relaunched, quit = false, false
	err := a.InstallUpdate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checksum") || relaunched || quit {
		t.Fatalf("tampered download: err %v relaunched %v quit %v", err, relaunched, quit)
	}
	if got := readMarker(t, current); got != "new" {
		t.Fatalf("app changed after a refused update: %q", got)
	}
}
