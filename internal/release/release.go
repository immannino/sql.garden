// Package release finds sql.garden's GitHub releases, downloads their files
// and checks them against the release's SHA256SUMS. The sqlgarden CLI uses it
// to upgrade itself and the app uses it to update itself.
package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// Repo is where releases are published.
const Repo = "immannino/sql.garden"

// MaxDownload caps a single release file.
const MaxDownload = 200 << 20

// Client talks to the releases API. Tests point API and HTTP at a fake server.
type Client struct {
	API       string // e.g. https://api.github.com/repos/immannino/sql.garden/releases
	HTTP      *http.Client
	UserAgent string
	// Progress, if set, is called as a file downloads, with the bytes so far
	// and the file's size (-1 if the server didn't say).
	Progress func(name string, done, total int64)
}

// DefaultAPI is the GitHub releases API for Repo.
const DefaultAPI = "https://api.github.com/repos/" + Repo + "/releases"

// Release is the part of a GitHub release this package uses.
type Release struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Fetch returns the latest release, or the one tagged tag (with or without
// its leading v).
func (c Client) Fetch(ctx context.Context, tag string) (Release, error) {
	u := c.API + "/latest"
	if tag != "" {
		if !strings.HasPrefix(tag, "v") {
			tag = "v" + tag
		}
		u = c.API + "/tags/" + tag
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("checking for releases: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound && tag != "":
		return Release{}, fmt.Errorf("no release %s", tag)
	case resp.StatusCode != http.StatusOK:
		return Release{}, fmt.Errorf("checking for releases: GitHub answered %s", resp.Status)
	}
	var r Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return Release{}, fmt.Errorf("reading the release: %w", err)
	}
	return r, nil
}

// Has reports whether the release has a file called name.
func (r Release) Has(name string) bool {
	for _, a := range r.Assets {
		if a.Name == name {
			return true
		}
	}
	return false
}

// Download returns the release's file called name.
func (c Client) Download(ctx context.Context, rel Release, name string) ([]byte, error) {
	for _, a := range rel.Assets {
		if a.Name != name {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.UserAgent)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", name, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("downloading %s: %s", name, resp.Status)
		}
		var body io.Reader = resp.Body
		if c.Progress != nil {
			body = &progressReader{r: body, report: func(done int64) { c.Progress(name, done, resp.ContentLength) }}
		}
		b, err := io.ReadAll(io.LimitReader(body, MaxDownload+1))
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", name, err)
		}
		if len(b) > MaxDownload {
			return nil, fmt.Errorf("downloading %s: larger than expected", name)
		}
		return b, nil
	}
	return nil, fmt.Errorf("release %s has no %s", rel.TagName, name)
}

// progressReader reports how much of r has been read.
type progressReader struct {
	r      io.Reader
	done   int64
	report func(done int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		p.report(p.done)
	}
	return n, err
}

// DownloadVerified downloads the file called name and the release's
// SHA256SUMS, and returns the file only if it matches its checksum.
func (c Client) DownloadVerified(ctx context.Context, rel Release, name string) ([]byte, error) {
	data, err := c.Download(ctx, rel, name)
	if err != nil {
		return nil, err
	}
	sums, err := c.Download(ctx, rel, "SHA256SUMS")
	if err != nil {
		return nil, err
	}
	if err := Verify(name, data, sums); err != nil {
		return nil, err
	}
	return data, nil
}

// Verify checks data against its line in a SHA256SUMS file.
func Verify(name string, data, sums []byte) error {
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

// Compare compares release tags like v0.3.1 (missing parts count as 0).
// Anything that doesn't parse, such as "dev", is older than any release.
func Compare(a, b string) int {
	pa, okA := parse(a)
	pb, okB := parse(b)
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

func parse(s string) ([3]int, bool) {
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
