package main

// sqlgarden upgrade: replace this binary with the latest release, checked
// against the release's SHA256SUMS. Homebrew installs are left to brew.

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

const releasesRepo = "immannino/sql.garden"

// Replaced in tests.
var (
	releasesAPI = "https://api.github.com/repos/" + releasesRepo + "/releases"
	httpClient  = &http.Client{Timeout: 2 * time.Minute}
	executable  = os.Executable
)

const maxDownload = 200 << 20

type release struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func upgradeCommand() *cli.Command {
	return &cli.Command{
		Name:  "upgrade",
		Usage: "Update sqlgarden to the latest release",
		Description: "Downloads the release for this platform from GitHub, checks it against the release's\n" +
			"checksums file and replaces this program. If Homebrew installed it, use brew upgrade instead.",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "check", Usage: "only say whether a newer version exists (exit 1 if it does)"},
			&cli.StringFlag{Name: "version", Usage: "install this `tag` instead of the latest, e.g. v0.3.0"},
			&cli.BoolFlag{Name: "force", Usage: "reinstall even if it's the same version, or this is a development build"},
		},
		Action: upgradeAction,
	}
}

func upgradeAction(ctx context.Context, cmd *cli.Command) error {
	self, err := executable()
	if err != nil {
		return exit(exitFailed, "finding this program: %v", err)
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}

	rel, err := fetchRelease(ctx, cmd.String("version"))
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	newer := compareVersions(rel.TagName, version) > 0
	w := out(cmd)

	if cmd.Bool("check") {
		if newer {
			fmt.Fprintf(w, "sqlgarden %s is available (you have %s): %s\n", rel.TagName, version, rel.HTMLURL)
			return exit(exitFailed, "")
		}
		fmt.Fprintf(w, "sqlgarden %s is the latest\n", version)
		return nil
	}
	if brewManaged(self) {
		if !newer {
			fmt.Fprintf(w, "sqlgarden %s is the latest\n", version)
			return nil
		}
		return exit(exitUsage, "Homebrew installed this copy (%s); update it with: brew upgrade sqlgarden", self)
	}
	if app := enclosingApp(self); app != "" {
		if !newer {
			fmt.Fprintf(w, "sqlgarden %s is the latest\n", version)
			return nil
		}
		return exit(exitUsage, "this copy comes with the sql.garden app (%s) and updates with it; install the new app from %s", app, rel.HTMLURL)
	}
	if !cmd.Bool("force") {
		if version == "dev" {
			return exit(exitUsage, "this is a development build; pass --force to replace it with %s", rel.TagName)
		}
		if !newer && cmd.String("version") == "" {
			fmt.Fprintf(w, "sqlgarden %s is the latest\n", version)
			return nil
		}
		if compareVersions(rel.TagName, version) == 0 {
			fmt.Fprintf(w, "sqlgarden %s is already installed\n", version)
			return nil
		}
	}

	name, err := assetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	archive, err := download(ctx, rel, name)
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	sums, err := download(ctx, rel, "SHA256SUMS")
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	if err := verify(name, archive, sums); err != nil {
		return exit(exitFailed, "%v", err)
	}
	bin, err := extractBinary(name, archive)
	if err != nil {
		return exit(exitFailed, "%v", err)
	}
	if err := replaceExecutable(self, bin); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return exit(exitFailed, "can't write to %s; run sudo sqlgarden upgrade, or keep sqlgarden in a folder you own", filepath.Dir(self))
		}
		return exit(exitFailed, "replacing %s: %v", self, err)
	}
	fmt.Fprintf(w, "updated sqlgarden %s → %s (%s)\n", version, rel.TagName, self)
	return nil
}

func fetchRelease(ctx context.Context, tag string) (release, error) {
	u := releasesAPI + "/latest"
	if tag != "" {
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
		u = releasesAPI + "/tags/" + tag
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "sqlgarden/"+version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return release{}, fmt.Errorf("checking for releases: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound && tag != "":
		return release{}, fmt.Errorf("no release %s", tag)
	case resp.StatusCode != http.StatusOK:
		return release{}, fmt.Errorf("checking for releases: GitHub answered %s", resp.Status)
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return release{}, fmt.Errorf("reading the release: %w", err)
	}
	return r, nil
}

func download(ctx context.Context, rel release, name string) ([]byte, error) {
	for _, a := range rel.Assets {
		if a.Name != name {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "sqlgarden/"+version)
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", name, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("downloading %s: %s", name, resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", name, err)
		}
		if len(b) > maxDownload {
			return nil, fmt.Errorf("downloading %s: larger than expected", name)
		}
		return b, nil
	}
	return nil, fmt.Errorf("release %s has no %s", rel.TagName, name)
}

func assetName(goos, goarch string) (string, error) {
	switch {
	case goos == "darwin":
		return "sqlgarden-macos-universal.zip", nil
	case goos == "windows" && goarch == "amd64":
		return "sqlgarden-windows-amd64.zip", nil
	case goos == "linux" && goarch == "amd64":
		return "sqlgarden-linux-amd64.tar.gz", nil
	}
	return "", fmt.Errorf("there's no release build for %s/%s; build from source (see the docs)", goos, goarch)
}

// verify checks data against its line in a SHA256SUMS file.
func verify(name string, data, sums []byte) error {
	got := sha256.Sum256(data)
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			if !strings.EqualFold(f[0], hex.EncodeToString(got[:])) {
				return fmt.Errorf("%s doesn't match the release's checksum; not installing it", name)
			}
			return nil
		}
	}
	return fmt.Errorf("the release's checksums file doesn't list %s; not installing it", name)
}

func extractBinary(name string, archive []byte) ([]byte, error) {
	want := "sqlgarden"
	if strings.Contains(name, "windows") {
		want = "sqlgarden.exe"
	}
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", name, err)
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == want && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, maxDownload))
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", name, err)
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("opening %s: %w", name, err)
			}
			if filepath.Base(h.Name) == want && h.Typeflag == tar.TypeReg {
				return io.ReadAll(io.LimitReader(tr, maxDownload))
			}
		}
	}
	return nil, fmt.Errorf("%s has no %s in it", name, want)
}

// replaceExecutable writes the new binary next to the old one and renames it
// into place. Windows can't replace a running program, but it can rename it,
// so the old one moves aside first (and is removed on the next upgrade).
func replaceExecutable(self string, bin []byte) error {
	dir := filepath.Dir(self)
	tmp, err := os.CreateTemp(dir, ".sqlgarden-upgrade-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(bin); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := self + ".old"
		_ = os.Remove(old)
		if err := os.Rename(self, old); err != nil {
			return err
		}
		if err := os.Rename(tmp.Name(), self); err != nil {
			_ = os.Rename(old, self)
			return err
		}
		return nil
	}
	return os.Rename(tmp.Name(), self)
}

// brewManaged reports whether Homebrew installed the program at path.
func brewManaged(path string) bool {
	p := filepath.ToSlash(path)
	return strings.Contains(p, "/Cellar/") || strings.Contains(p, "/Caskroom/")
}

// enclosingApp returns the macOS app bundle path contains (the CLI the app
// ships at sql.garden.app/Contents/MacOS/sqlgarden), or "".
func enclosingApp(path string) string {
	p := filepath.ToSlash(path)
	if i := strings.Index(p, ".app/Contents/MacOS/"); i >= 0 {
		return filepath.FromSlash(p[:i+len(".app")])
	}
	return ""
}

// compareVersions compares release tags like v0.3.1 (missing parts count as
// 0). Anything that doesn't parse, such as "dev", is older than any release.
func compareVersions(a, b string) int {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	switch {
	case !okA && !okB:
		return 0
	case !okA:
		return -1
	case !okB:
		return 1
	}
	for i := range 3 {
		if pa[i] != pb[i] {
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(s, "v")
	s, _, _ = strings.Cut(s, "-")
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}
