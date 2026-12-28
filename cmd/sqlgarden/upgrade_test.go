package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"sql.garden/internal/release"
)

// fakeReleases serves a GitHub-like releases API with one release whose
// archive holds newBinary. corrupt makes the checksum not match.
func fakeReleases(t *testing.T, tag string, newBinary []byte, corrupt bool) {
	t.Helper()
	name, err := assetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	var archive bytes.Buffer
	if strings.HasSuffix(name, ".zip") {
		zw := zip.NewWriter(&archive)
		bin := "sqlgarden"
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		f, _ := zw.Create(bin)
		f.Write(newBinary)
		zw.Close()
	} else {
		gz := gzip.NewWriter(&archive)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "sqlgarden", Mode: 0o755, Size: int64(len(newBinary)), Typeflag: tar.TypeReg})
		tw.Write(newBinary)
		tw.Close()
		gz.Close()
	}
	sum := sha256.Sum256(archive.Bytes())
	hexsum := hex.EncodeToString(sum[:])
	if corrupt {
		hexsum = strings.Repeat("0", 64)
	}
	sums := fmt.Sprintf("%s  %s\n%s  other.zip\n", hexsum, name, strings.Repeat("1", 64))

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest", "/releases/tags/" + tag:
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": tag, "html_url": "https://example.test/" + tag,
				"assets": []map[string]string{
					{"name": name, "browser_download_url": srv.URL + "/dl/" + name},
					{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/dl/SHA256SUMS"},
				},
			})
		case "/dl/" + name:
			w.Write(archive.Bytes())
		case "/dl/SHA256SUMS":
			w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	origAPI, origClient := releasesAPI, httpClient
	releasesAPI, httpClient = srv.URL+"/releases", srv.Client()
	t.Cleanup(func() { releasesAPI, httpClient = origAPI, origClient })
}

// fakeSelf makes the CLI think it is the file at dir/name.
func fakeSelf(t *testing.T, dir string) string {
	t.Helper()
	self := filepath.Join(dir, "sqlgarden")
	os.WriteFile(self, []byte("old binary"), 0o755)
	orig := executable
	executable = func() (string, error) { return self, nil }
	t.Cleanup(func() { executable = orig })
	return self
}

func setVersion(t *testing.T, v string) {
	orig := version
	version = v
	t.Cleanup(func() { version = orig })
}

func TestUpgrade(t *testing.T) {
	fakeReleases(t, "v0.5.0", []byte("new binary"), false)
	self := fakeSelf(t, t.TempDir())
	setVersion(t, "v0.4.1")

	if code, stdout, _ := runCLI("upgrade", "--check"); code != 1 || !strings.Contains(stdout, "v0.5.0 is available") {
		t.Fatalf("check: %d %s", code, stdout)
	}
	if b, _ := os.ReadFile(self); string(b) != "old binary" {
		t.Fatal("--check changed the binary")
	}
	if code, stdout, stderr := runCLI("upgrade"); code != 0 || !strings.Contains(stdout, "v0.4.1 → v0.5.0") {
		t.Fatalf("upgrade: %d %s %s", code, stdout, stderr)
	}
	if b, _ := os.ReadFile(self); string(b) != "new binary" {
		t.Fatalf("binary = %q", b)
	}
	if fi, _ := os.Stat(self); runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		t.Fatal("new binary isn't executable")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(self), ".sqlgarden-upgrade-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}

	setVersion(t, "v0.5.0")
	if code, stdout, _ := runCLI("upgrade"); code != 0 || !strings.Contains(stdout, "is the latest") {
		t.Fatalf("up to date: %d %s", code, stdout)
	}
	if code, _, _ := runCLI("upgrade", "--check"); code != 0 {
		t.Fatalf("check when up to date: %d", code)
	}
}

func TestUpgradeRefusals(t *testing.T) {
	fakeReleases(t, "v0.5.0", []byte("new binary"), true)
	self := fakeSelf(t, t.TempDir())

	setVersion(t, "dev")
	if code, _, stderr := runCLI("upgrade"); code != 2 || !strings.Contains(stderr, "development build") {
		t.Fatalf("dev build: %d %s", code, stderr)
	}
	setVersion(t, "v0.4.0")
	if code, _, stderr := runCLI("upgrade"); code != 1 || !strings.Contains(stderr, "doesn't match") {
		t.Fatalf("bad checksum: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(self); string(b) != "old binary" {
		t.Fatal("a binary with a bad checksum was installed")
	}
	if code, _, stderr := runCLI("upgrade", "--version", "v9.9.9"); code != 1 || !strings.Contains(stderr, "no release v9.9.9") {
		t.Fatalf("missing tag: %d %s", code, stderr)
	}

	brewDir := filepath.Join(t.TempDir(), "Cellar", "sqlgarden", "0.4.0", "bin")
	os.MkdirAll(brewDir, 0o755)
	fakeSelf(t, brewDir)
	if code, _, stderr := runCLI("upgrade"); code != 2 || !strings.Contains(stderr, "brew upgrade sqlgarden") {
		t.Fatalf("brew: %d %s", code, stderr)
	}

	appDir := filepath.Join(t.TempDir(), "sql.garden.app", "Contents", "MacOS")
	os.MkdirAll(appDir, 0o755)
	bundled := fakeSelf(t, appDir)
	if code, _, stderr := runCLI("upgrade"); code != 2 || !strings.Contains(stderr, "updates with it") {
		t.Fatalf("bundled with the app: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(bundled); string(b) != "old binary" {
		t.Fatal("the app's own copy was replaced")
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "v0.2.9", 1}, {"v0.3.0", "0.3.0", 0}, {"v0.3", "v0.3.0", 0},
		{"v0.10.0", "v0.9.9", 1}, {"v1.0.0", "dev", 1}, {"dev", "v0.1.0", -1}, {"v0.3.1-rc1", "v0.3.1", 0},
	} {
		if got := release.Compare(c.a, c.b); got != c.want {
			t.Errorf("release.Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestVerify(t *testing.T) {
	data := []byte("x")
	sum := sha256.Sum256(data)
	good := hex.EncodeToString(sum[:]) + " *a.zip\n"
	if err := release.Verify("a.zip", data, []byte(good)); err != nil {
		t.Fatal(err)
	}
	if err := release.Verify("b.zip", data, []byte(good)); err == nil {
		t.Fatal("an unlisted file passed")
	}
}

func TestExtractBinaryTarGz(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "sqlgarden", Mode: 0o755, Size: 3, Typeflag: tar.TypeReg})
	tw.Write([]byte("bin"))
	tw.Close()
	gz.Close()
	got, err := extractBinary("sqlgarden-linux-amd64.tar.gz", buf.Bytes())
	if err != nil || string(got) != "bin" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestEnclosingApp(t *testing.T) {
	for in, want := range map[string]string{
		"/Applications/sql.garden.app/Contents/MacOS/sqlgarden":  "/Applications/sql.garden.app",
		"/Users/me/Apps/sql.garden.app/Contents/MacOS/sqlgarden": "/Users/me/Apps/sql.garden.app",
		"/usr/local/bin/sqlgarden":                               "",
		"/opt/homebrew/Cellar/sqlgarden/0.4.0/bin/sqlgarden":     "",
	} {
		if got := enclosingApp(in); got != want {
			t.Errorf("enclosingApp(%s) = %q, want %q", in, got, want)
		}
	}
}
