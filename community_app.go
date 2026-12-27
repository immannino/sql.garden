package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sql.garden/internal/appstate"
	"sql.garden/internal/template"
)

const (
	communityCatalogBaseURL = "https://immannino.github.io/sql.garden-templates/"

	communityHTTPTimeout    = 30 * time.Second
	communityMaxRedirects   = 10
	communityMaxCatalogSize = 1 << 20                // 1 MB
	communityMaxZipSize     = 6 << 20                // 6 MB
	communityMaxFiles       = 64                     // max files in a template zip
	communityMaxExtractSize = template.MaxTotalBytes // 5 MB actual decompressed bytes
)

var communityIDPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// communityConfig holds injectable hooks for tests (zero value uses production
// defaults: fixed HTTPS catalog, standard HTTP transport, app data cache, and
// native Wails windows).
type communityConfig struct {
	transport  http.RoundTripper
	baseURL    string
	cacheDir   string
	openWindow func(s *session)
}

// CommunityTemplate describes a published template in the community catalog.
type CommunityTemplate struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	License      string   `json:"license"`
	Tags         []string `json:"tags"`
	WebDataHosts []string `json:"webDataHosts"`
	Size         int64    `json:"size"`
}

type communityCatalog struct {
	Version   int                     `json:"version"`
	Templates []communityCatalogEntry `json:"templates"`
}

type communityCatalogEntry struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	License      string   `json:"license"`
	Tags         []string `json:"tags"`
	WebDataHosts []string `json:"webDataHosts"`
	Zip          string   `json:"zip"`
	Size         int64    `json:"size"`
	SHA256       string   `json:"sha256"`
}

func (a *App) communityCtx(ctx context.Context) context.Context {
	if ctx != nil {
		return ctx
	}
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) communityBaseURL() (*url.URL, error) {
	raw := a.community.baseURL
	if raw == "" {
		raw = communityCatalogBaseURL
	}
	if !strings.HasSuffix(raw, "/") {
		raw += "/"
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid catalog base URL: %w", err)
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("catalog base URL must use https with a host and no credentials")
	}
	return u, nil
}

func (a *App) communityHTTPClient(expectedHost string) *http.Client {
	return &http.Client{
		Transport: a.community.transport,
		Timeout:   communityHTTPTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= communityMaxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to non-HTTPS URL (%q) is not allowed", req.URL.Scheme)
			}
			if req.URL.User != nil {
				return errors.New("redirect with credentials is not allowed")
			}
			if !strings.EqualFold(req.URL.Host, expectedHost) {
				return fmt.Errorf("redirect to another host (%q) is not allowed", req.URL.Host)
			}
			return nil
		},
	}
}

func (a *App) communityFetchBytes(ctx context.Context, base *url.URL, file string, maxBytes int64) ([]byte, error) {
	target, err := base.Parse(file)
	if err != nil {
		return nil, fmt.Errorf("building request URL: %w", err)
	}
	if target.Scheme != "https" || target.User != nil || !strings.EqualFold(target.Host, base.Host) {
		return nil, errors.New("request URL must stay on the catalog HTTPS host")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sql.garden/"+appVersion)

	resp, err := a.communityHTTPClient(base.Host).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("download exceeds the %d byte limit", maxBytes)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("download exceeds the %d byte limit", maxBytes)
	}
	return data, nil
}

func (a *App) fetchCommunityCatalog(ctx context.Context) (*url.URL, []communityCatalogEntry, error) {
	base, err := a.communityBaseURL()
	if err != nil {
		return nil, nil, err
	}
	raw, err := a.communityFetchBytes(ctx, base, "templates.json", communityMaxCatalogSize)
	if err != nil {
		return nil, nil, fmt.Errorf("fetching template catalog: %w", err)
	}
	entries, err := parseCommunityCatalog(raw)
	if err != nil {
		return nil, nil, err
	}
	return base, entries, nil
}

func parseCommunityCatalog(raw []byte) ([]communityCatalogEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var cat communityCatalog
	if err := dec.Decode(&cat); err != nil {
		return nil, fmt.Errorf("invalid template catalog JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("invalid template catalog JSON: trailing data")
	}
	if cat.Version != 1 {
		return nil, fmt.Errorf("unsupported template catalog version %d", cat.Version)
	}

	seen := make(map[string]bool, len(cat.Templates))
	out := make([]communityCatalogEntry, 0, len(cat.Templates))
	for i, e := range cat.Templates {
		if !communityIDPattern.MatchString(e.ID) {
			return nil, fmt.Errorf("catalog entry %d has invalid id %q", i, e.ID)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("catalog has duplicate template id %q", e.ID)
		}
		seen[e.ID] = true

		if e.Zip != e.ID+".zip" {
			return nil, fmt.Errorf("template %q has invalid zip field %q", e.ID, e.Zip)
		}
		if e.Size <= 0 || e.Size > communityMaxZipSize {
			return nil, fmt.Errorf("template %q has invalid size %d", e.ID, e.Size)
		}
		sum, err := normalizeSHA256Hex(e.SHA256)
		if err != nil {
			return nil, fmt.Errorf("template %q has invalid checksum: %w", e.ID, err)
		}
		e.SHA256 = sum
		if strings.TrimSpace(e.Title) == "" {
			return nil, fmt.Errorf("template %q is missing a title", e.ID)
		}
		if e.Tags == nil {
			e.Tags = []string{}
		}
		if e.WebDataHosts == nil {
			e.WebDataHosts = []string{}
		}
		out = append(out, e)
	}
	return out, nil
}

func normalizeSHA256Hex(s string) (string, error) {
	if len(s) != 64 {
		return "", errors.New("must be 64 hex characters")
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return "", errors.New("must be valid hex")
	}
	return hex.EncodeToString(b), nil
}

// ListCommunityTemplates fetches and validates the published template catalog.
func (a *App) ListCommunityTemplates(ctx context.Context) ([]CommunityTemplate, error) {
	_, entries, err := a.fetchCommunityCatalog(a.communityCtx(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]CommunityTemplate, 0, len(entries))
	for _, e := range entries {
		out = append(out, CommunityTemplate{
			ID:           e.ID,
			Title:        e.Title,
			Description:  e.Description,
			Author:       e.Author,
			License:      e.License,
			Tags:         e.Tags,
			WebDataHosts: e.WebDataHosts,
			Size:         e.Size,
		})
	}
	return out, nil
}

// OpenCommunityTemplate downloads, verifies, extracts and opens a published
// template by its catalog id in a new locked template window.
func (a *App) OpenCommunityTemplate(ctx context.Context, id string) error {
	ctx = a.communityCtx(ctx)
	if !communityIDPattern.MatchString(id) {
		return fmt.Errorf("invalid template id %q", id)
	}

	base, entries, err := a.fetchCommunityCatalog(ctx)
	if err != nil {
		return err
	}
	var entry *communityCatalogEntry
	for i := range entries {
		if entries[i].ID == id {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("template %q was not found in the catalog", id)
	}
	if len(entry.WebDataHosts) > 0 {
		return fmt.Errorf("this template downloads data from %s, which the app can't do yet", strings.Join(entry.WebDataHosts, ", "))
	}

	cacheRoot, err := a.communityCacheRoot()
	if err != nil {
		return err
	}
	cachedDir, err := filepath.Abs(filepath.Join(cacheRoot, entry.ID+"-"+entry.SHA256))
	if err != nil {
		return err
	}
	if focusWindowShowing(a, storeKey(&templateStore{dir: cachedDir})) {
		return nil
	}

	zipBytes, err := a.communityFetchBytes(ctx, base, entry.ID+".zip", communityMaxZipSize)
	if err != nil {
		return fmt.Errorf("downloading template %q: %w", entry.ID, err)
	}
	if int64(len(zipBytes)) != entry.Size {
		return fmt.Errorf("template %q size mismatch: got %d bytes, expected %d", entry.ID, len(zipBytes), entry.Size)
	}
	gotSum := sha256.Sum256(zipBytes)
	gotHex := hex.EncodeToString(gotSum[:])
	if subtle.ConstantTimeCompare([]byte(gotHex), []byte(entry.SHA256)) != 1 {
		return fmt.Errorf("template %q checksum mismatch", entry.ID)
	}

	files, err := unpackCommunityZip(zipBytes)
	if err != nil {
		return fmt.Errorf("unpacking template %q: %w", entry.ID, err)
	}

	if err := ensureCachedTemplateDir(cacheRoot, cachedDir, entry.ID, files); err != nil {
		return fmt.Errorf("caching template %q: %w", entry.ID, err)
	}

	if focusWindowShowing(a, storeKey(&templateStore{dir: cachedDir})) {
		return nil
	}
	return a.openTemplateWindow(ctx, cachedDir)
}

// openTemplateWindow opens the template in dir, locked, in a new window, or
// focuses the window already showing it.
func (a *App) openTemplateWindow(ctx context.Context, dir string) error {
	if focusWindowShowing(a, storeKey(&templateStore{dir: dir})) {
		return nil
	}
	s, err := loadTemplate(ctx, dir)
	if err != nil {
		return err
	}
	if a.community.openWindow != nil {
		a.community.openWindow(s)
		return nil
	}
	app := application.Get()
	if app == nil {
		s.close()
		return errors.New("application window manager is not running")
	}
	a.newWindow(app, s)
	a.refreshMenu()
	return nil
}

func (a *App) communityCacheRoot() (string, error) {
	if a.community.cacheDir != "" {
		return a.community.cacheDir, nil
	}
	dir, err := appstate.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "community-templates"), nil
}

// unpackCommunityZip validates and reads every entry from a verified template
// zip into memory, enforcing file count, filename, file type, duplicate, and
// actual-bytes-read limits.
func unpackCommunityZip(zipBytes []byte) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	if len(zr.File) == 0 {
		return nil, errors.New("zip archive is empty")
	}
	if len(zr.File) > communityMaxFiles {
		return nil, fmt.Errorf("zip archive has %d files (max %d)", len(zr.File), communityMaxFiles)
	}

	files := make(map[string][]byte, len(zr.File))
	seenLower := make(map[string]string, len(zr.File))
	var totalRead int64

	for _, f := range zr.File {
		mode := f.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			return nil, fmt.Errorf("entry %q: symlinks are not allowed", f.Name)
		case mode.IsDir() || strings.HasSuffix(f.Name, "/"):
			return nil, fmt.Errorf("entry %q: folders are not allowed", f.Name)
		case !mode.IsRegular():
			return nil, fmt.Errorf("entry %q: only plain files are allowed", f.Name)
		}

		if err := validateCommunityZipFilename(f.Name); err != nil {
			return nil, err
		}

		lower := strings.ToLower(f.Name)
		if prev, dup := seenLower[lower]; dup {
			return nil, fmt.Errorf("duplicate file %q (conflicts with %q)", f.Name, prev)
		}
		seenLower[lower] = f.Name

		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("opening %q: %w", f.Name, err)
		}
		remaining := communityMaxExtractSize - totalRead
		data, readErr := io.ReadAll(io.LimitReader(rc, remaining+1))
		closeErr := rc.Close()
		if readErr != nil {
			return nil, fmt.Errorf("reading %q: %w", f.Name, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("closing %q: %w", f.Name, closeErr)
		}
		totalRead += int64(len(data))
		if totalRead > communityMaxExtractSize {
			return nil, fmt.Errorf("extracted contents exceed %d bytes", communityMaxExtractSize)
		}
		files[f.Name] = data
	}

	if _, ok := files["template.json"]; !ok {
		return nil, errors.New("template.json is missing")
	}
	if _, ok := files["canvas.json"]; !ok {
		return nil, errors.New("canvas.json is missing")
	}
	return files, nil
}

func validateCommunityZipFilename(name string) error {
	if name == "" || strings.TrimSpace(name) != name {
		return fmt.Errorf("invalid file name %q", name)
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] == 0x7f {
			return fmt.Errorf("file name %q contains control characters", name)
		}
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("file name %q must be a top-level file with no folders or backslashes", name)
	}
	if name == "." || name == ".." || strings.Contains(name, "..") {
		return fmt.Errorf("file name %q must not contain \"..\"", name)
	}
	if filepath.IsAbs(name) || (len(name) >= 2 && name[1] == ':') {
		return fmt.Errorf("file name %q must be relative", name)
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("disallowed file %q", name)
	}

	switch name {
	case "template.json", "canvas.json", "README.md":
		return nil
	}
	if strings.HasSuffix(strings.ToLower(name), ".csv") && len(name) > 4 {
		return nil
	}
	return fmt.Errorf("disallowed file %q (only template.json, canvas.json, README.md, and .csv files are allowed)", name)
}

func ensureCachedTemplateDir(cacheRoot, cachedDir, id string, files map[string][]byte) error {
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		return err
	}
	if dirMatchesFiles(cachedDir, files) {
		return nil
	}

	tmpDir, err := os.MkdirTemp(cacheRoot, ".tmp-"+id+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if tmpDir != "" {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	for name, data := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, name), data, 0o600); err != nil {
			return err
		}
	}

	// Validate before moving into the cache so an invalid template never lands
	// in the cache directory.
	res, err := template.Check(tmpDir, nil)
	if err != nil {
		return err
	}
	if !res.Valid() {
		var b strings.Builder
		for i, p := range res.Problems {
			if i == 5 {
				fmt.Fprintf(&b, "\n…and %d more", len(res.Problems)-i)
				break
			}
			fmt.Fprintf(&b, "\n%s", p)
		}
		return fmt.Errorf("invalid template:%s", b.String())
	}
	if len(res.Manifest.WebData) > 0 {
		return errors.New("this template downloads data from the web, which the app can't do yet")
	}

	// If a stale or tampered folder is already at cachedDir, move it aside
	// before renaming so the swap works on Windows as well as Unix.
	if _, err := os.Lstat(cachedDir); err == nil {
		stale := cachedDir + ".stale-" + fmt.Sprint(time.Now().UnixNano())
		if err := os.Rename(cachedDir, stale); err == nil {
			_ = os.RemoveAll(stale)
		} else {
			_ = os.RemoveAll(cachedDir)
		}
	}

	if err := os.Rename(tmpDir, cachedDir); err != nil {
		if dirMatchesFiles(cachedDir, files) {
			return nil
		}
		return err
	}
	tmpDir = ""
	return nil
}

func dirMatchesFiles(dir string, files map[string][]byte) bool {
	fi, err := os.Lstat(dir)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(files) {
		return false
	}
	for _, e := range entries {
		typ := e.Type()
		if typ&os.ModeSymlink != 0 || e.IsDir() || !typ.IsRegular() {
			return false
		}
		want, ok := files[e.Name()]
		if !ok {
			return false
		}
		info, err := e.Info()
		if err != nil || info.Size() != int64(len(want)) {
			return false
		}
		got, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || !bytes.Equal(got, want) {
			return false
		}
	}
	return true
}
