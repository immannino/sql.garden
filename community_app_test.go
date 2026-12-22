package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func httpResponse(status int, body []byte, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

type zipEntrySpec struct {
	name string
	body []byte
	mode os.FileMode // 0 means default regular file
}

func makeZip(t *testing.T, entries []zipEntrySpec) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		var (
			w   io.Writer
			err error
		)
		if e.mode != 0 {
			fh := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
			fh.SetMode(e.mode)
			w, err = zw.CreateHeader(fh)
		} else {
			w, err = zw.Create(e.name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func validTemplateZipEntries() []zipEntrySpec {
	canvas, _ := json.Marshal(map[string]any{
		"tables": []any{map[string]any{"file": "runs.csv", "name": "runs", "nodeId": "t1", "x": 0, "y": 0}},
		"nodes":  []any{map[string]any{"type": "query", "nodeId": "q1", "name": "total", "sql": "SELECT sum(km) AS total_km FROM runs"}},
	})
	return []zipEntrySpec{
		{name: "template.json", body: []byte(`{"version":1,"title":"Running Log","description":"Track weekly runs","author":"Ada","license":"CC0-1.0","tags":["fitness"]}`)},
		{name: "canvas.json", body: canvas},
		{name: "runs.csv", body: []byte("day,km\nMon,5\nWed,10\n")},
		{name: "README.md", body: []byte("# Running Log\n")},
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func makeCatalogJSON(t *testing.T, templates []map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"version":   1,
		"templates": templates,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func validCatalogEntry(id string, zipBytes []byte) map[string]any {
	return map[string]any{
		"id":           id,
		"title":        "Running Log",
		"description":  "Track weekly runs",
		"author":       "Ada",
		"license":      "CC0-1.0",
		"tags":         []string{"fitness"},
		"webDataHosts": []string{},
		"zip":          id + ".zip",
		"size":         len(zipBytes),
		"sha256":       sha256Hex(zipBytes),
	}
}

func newTestCommunityApp(t *testing.T, rt http.RoundTripper) (*App, *[]*session) {
	t.Helper()
	var opened []*session
	var a *App
	a = &App{
		ctx: bg,
		community: communityConfig{
			transport: rt,
			cacheDir:  t.TempDir(),
			openWindow: func(s *session) {
				opened = append(opened, s)
				a.bindWindow(uint(len(opened)), fmt.Sprintf("w%d", len(opened)), s)
			},
		},
	}
	t.Cleanup(func() {
		for _, s := range opened {
			s.close()
		}
	})
	return a, &opened
}

func TestCommunityTemplateGoodOpensLockedAndReusesCache(t *testing.T) {
	zipBytes := makeZip(t, validTemplateZipEntries())
	catJSON := makeCatalogJSON(t, []map[string]any{validCatalogEntry("running-log", zipBytes)})

	var requested []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		switch r.URL.String() {
		case communityCatalogBaseURL + "templates.json":
			return httpResponse(http.StatusOK, catJSON, nil), nil
		case communityCatalogBaseURL + "running-log.zip":
			return httpResponse(http.StatusOK, zipBytes, nil), nil
		default:
			return httpResponse(http.StatusNotFound, nil, nil), nil
		}
	})

	a, opened := newTestCommunityApp(t, rt)

	list, err := a.ListCommunityTemplates(bg)
	if err != nil {
		t.Fatalf("ListCommunityTemplates: %v", err)
	}
	if len(list) != 1 || list[0].ID != "running-log" || list[0].Title != "Running Log" || list[0].Author != "Ada" {
		t.Fatalf("unexpected catalog list: %+v", list)
	}

	if err := a.OpenCommunityTemplate(bg, "running-log"); err != nil {
		t.Fatalf("OpenCommunityTemplate: %v", err)
	}
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want 1", len(*opened))
	}

	// Verify the opened template session works and is locked.
	a.setActive((*opened)[0])
	res, err := a.Query(bg, `SELECT CAST(sum(km) AS BIGINT) AS total_km FROM runs`)
	if err != nil {
		t.Fatalf("querying template table: %v", err)
	}
	if res.Rows[0]["total_km"] != int64(15) {
		t.Fatalf("got total_km=%v (%T), want int64(15)", res.Rows[0]["total_km"], res.Rows[0]["total_km"])
	}
	if _, err := a.Query(bg, `SET enable_external_access=true`); err == nil {
		t.Fatal("template engine was not locked")
	}

	// Calling OpenCommunityTemplate again while open focuses the existing window
	// instead of opening a second one.
	if err := a.OpenCommunityTemplate(bg, "running-log"); err != nil {
		t.Fatalf("re-opening while open: %v", err)
	}
	if len(*opened) != 1 {
		t.Fatalf("opened %d windows, want 1 (should focus existing)", len(*opened))
	}

	// Verify cached folder exists under cacheDir keyed by id and checksum.
	cachedDir := filepath.Join(a.community.cacheDir, "running-log-"+sha256Hex(zipBytes))
	infoBefore, err := os.Stat(filepath.Join(cachedDir, "runs.csv"))
	if err != nil {
		t.Fatalf("expected cached file: %v", err)
	}

	// Closing and reopening when cache still matches reuses the existing folder.
	a.windowClosed(1)
	if err := a.OpenCommunityTemplate(bg, "running-log"); err != nil {
		t.Fatalf("re-opening with valid cache: %v", err)
	}
	if len(*opened) != 2 {
		t.Fatalf("opened %d windows, want 2", len(*opened))
	}
	infoAfter, err := os.Stat(filepath.Join(cachedDir, "runs.csv"))
	if err != nil || !os.SameFile(infoBefore, infoAfter) {
		t.Fatalf("expected valid cache folder to be reused without re-extracting")
	}

	// Close the window, tamper with the cached folder, and reopen: the tampered
	// folder must NOT be reused — it must be replaced from the verified zip.
	a.windowClosed(2)
	if err := os.WriteFile(filepath.Join(cachedDir, "runs.csv"), []byte("day,km\nMon,999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenCommunityTemplate(bg, "running-log"); err != nil {
		t.Fatalf("re-opening after tamper: %v", err)
	}
	if len(*opened) != 3 {
		t.Fatalf("opened %d windows, want 3", len(*opened))
	}
	a.setActive((*opened)[2])
	res, err = a.Query(bg, `SELECT CAST(sum(km) AS BIGINT) AS total_km FROM runs`)
	if err != nil {
		t.Fatalf("querying re-extracted template: %v", err)
	}
	if res.Rows[0]["total_km"] != int64(15) {
		t.Fatalf("tampered cache was reused: got total_km=%v, want 15", res.Rows[0]["total_km"])
	}
}

func TestCommunityTemplateWebDataHostsRejected(t *testing.T) {
	zipBytes := makeZip(t, validTemplateZipEntries())
	entry := validCatalogEntry("remote-data", zipBytes)
	entry["webDataHosts"] = []string{"data.example.org"}
	catJSON := makeCatalogJSON(t, []map[string]any{entry})

	zipFetched := false
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "templates.json") {
			return httpResponse(http.StatusOK, catJSON, nil), nil
		}
		zipFetched = true
		return httpResponse(http.StatusOK, zipBytes, nil), nil
	})
	a, _ := newTestCommunityApp(t, rt)

	list, err := a.ListCommunityTemplates(bg)
	if err != nil {
		t.Fatalf("ListCommunityTemplates: %v", err)
	}
	if len(list) != 1 || len(list[0].WebDataHosts) != 1 || list[0].WebDataHosts[0] != "data.example.org" {
		t.Fatalf("unexpected webDataHosts: %+v", list)
	}
	err = a.OpenCommunityTemplate(bg, "remote-data")
	if err == nil || !strings.Contains(err.Error(), "data.example.org") {
		t.Fatalf("got error %v, want error mentioning data.example.org", err)
	}
	if zipFetched {
		t.Fatal("zip should not be fetched when webDataHosts is non-empty")
	}
}

func TestCommunityTemplateBadChecksumAndSize(t *testing.T) {
	zipBytes := makeZip(t, validTemplateZipEntries())

	t.Run("wrong checksum", func(t *testing.T) {
		entry := validCatalogEntry("running-log", zipBytes)
		entry["sha256"] = strings.Repeat("0", 64)
		catJSON := makeCatalogJSON(t, []map[string]any{entry})
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "templates.json") {
				return httpResponse(http.StatusOK, catJSON, nil), nil
			}
			return httpResponse(http.StatusOK, zipBytes, nil), nil
		})
		a, opened := newTestCommunityApp(t, rt)
		err := a.OpenCommunityTemplate(bg, "running-log")
		if err == nil || !strings.Contains(err.Error(), "checksum") {
			t.Fatalf("got %v, want checksum error", err)
		}
		if len(*opened) != 0 {
			t.Fatal("window opened despite bad checksum")
		}
	})

	t.Run("wrong size", func(t *testing.T) {
		entry := validCatalogEntry("running-log", zipBytes)
		entry["size"] = len(zipBytes) + 10
		catJSON := makeCatalogJSON(t, []map[string]any{entry})
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "templates.json") {
				return httpResponse(http.StatusOK, catJSON, nil), nil
			}
			return httpResponse(http.StatusOK, zipBytes, nil), nil
		})
		a, opened := newTestCommunityApp(t, rt)
		err := a.OpenCommunityTemplate(bg, "running-log")
		if err == nil || !strings.Contains(err.Error(), "size mismatch") {
			t.Fatalf("got %v, want size mismatch error", err)
		}
		if len(*opened) != 0 {
			t.Fatal("window opened despite wrong size")
		}
	})
}

func TestCommunityTemplateOversizeDownload(t *testing.T) {
	t.Run("oversize catalog", func(t *testing.T) {
		huge := bytes.Repeat([]byte(" "), communityMaxCatalogSize+10)
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			resp := httpResponse(http.StatusOK, huge, nil)
			resp.ContentLength = -1 // simulate chunked response with unknown length
			return resp, nil
		})
		a, _ := newTestCommunityApp(t, rt)
		if _, err := a.ListCommunityTemplates(bg); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Fatalf("got %v, want oversize limit error", err)
		}
	})

	t.Run("oversize zip streamed without content-length", func(t *testing.T) {
		zipBytes := makeZip(t, validTemplateZipEntries())
		catJSON := makeCatalogJSON(t, []map[string]any{validCatalogEntry("running-log", zipBytes)})
		oversize := bytes.Repeat([]byte("A"), communityMaxZipSize+64)
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "templates.json") {
				return httpResponse(http.StatusOK, catJSON, nil), nil
			}
			resp := httpResponse(http.StatusOK, oversize, nil)
			resp.ContentLength = -1 // lie/omit Content-Length to test LimitReader
			return resp, nil
		})
		a, opened := newTestCommunityApp(t, rt)
		if err := a.OpenCommunityTemplate(bg, "running-log"); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Fatalf("got %v, want oversize limit error", err)
		}
		if len(*opened) != 0 {
			t.Fatal("window opened despite oversize download")
		}
	})
}

func TestCommunityTemplateHostileZips(t *testing.T) {
	base := validTemplateZipEntries()

	tests := []struct {
		name    string
		entries []zipEntrySpec
		wantErr string
	}{
		{
			name:    "dot-dot path traversal",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "../evil.csv", body: []byte("a\n1\n")}),
			wantErr: "top-level",
		},
		{
			name:    "backslash in filename",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: `sub\evil.csv`, body: []byte("a\n1\n")}),
			wantErr: "backslashes",
		},
		{
			name:    "subfolder entry",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "sub/runs.csv", body: []byte("a\n1\n")}),
			wantErr: "top-level",
		},
		{
			name:    "directory entry",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "sub/", mode: os.ModeDir | 0o755}),
			wantErr: "folders",
		},
		{
			name:    "symlink entry",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "link.csv", body: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777}),
			wantErr: "symlinks",
		},
		{
			name:    "disallowed file",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "install.sh", body: []byte("#!/bin/sh\n")}),
			wantErr: "disallowed",
		},
		{
			name:    "duplicate file differing only by case",
			entries: append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "RUNS.CSV", body: []byte("day,km\nMon,1\n")}),
			wantErr: "duplicate",
		},
		{
			name: "too many files",
			entries: func() []zipEntrySpec {
				out := append([]zipEntrySpec{}, base...)
				for i := 0; i <= communityMaxFiles; i++ {
					out = append(out, zipEntrySpec{name: fmt.Sprintf("f%03d.csv", i), body: []byte("a\n1\n")})
				}
				return out
			}(),
			wantErr: "max 64",
		},
		{
			name: "zip bomb exceeding 5 MB actual decompressed bytes",
			entries: func() []zipEntrySpec {
				// Highly compressible >5 MB payload: tiny zip, huge decompressed stream.
				bomb := bytes.Repeat([]byte("0"), communityMaxExtractSize+1024)
				return append(append([]zipEntrySpec{}, base...), zipEntrySpec{name: "bomb.csv", body: bomb})
			}(),
			wantErr: "exceed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			zipBytes := makeZip(t, tc.entries)
			if int64(len(zipBytes)) > communityMaxZipSize {
				t.Fatalf("test zip unexpectedly exceeded zip download cap: %d", len(zipBytes))
			}
			catJSON := makeCatalogJSON(t, []map[string]any{validCatalogEntry("hostile", zipBytes)})
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "templates.json") {
					return httpResponse(http.StatusOK, catJSON, nil), nil
				}
				return httpResponse(http.StatusOK, zipBytes, nil), nil
			})
			a, opened := newTestCommunityApp(t, rt)
			err := a.OpenCommunityTemplate(bg, "hostile")
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantErr)) {
				t.Fatalf("got error %v, want error containing %q", err, tc.wantErr)
			}
			if len(*opened) != 0 {
				t.Fatal("window opened for hostile zip")
			}
		})
	}
}

func TestCommunityTemplateBadIDAndZipField(t *testing.T) {
	zipBytes := makeZip(t, validTemplateZipEntries())

	t.Run("bad id argument rejected before network", func(t *testing.T) {
		called := false
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			called = true
			return httpResponse(http.StatusOK, nil, nil), nil
		})
		a, _ := newTestCommunityApp(t, rt)
		for _, bad := range []string{"", "../evil", "UPPER", "has_underscore", "a/b", strings.Repeat("a", 65)} {
			if err := a.OpenCommunityTemplate(bg, bad); err == nil {
				t.Errorf("OpenCommunityTemplate(%q): expected error", bad)
			}
		}
		if called {
			t.Fatal("network should not be called for invalid ids")
		}
	})

	t.Run("bad id in catalog", func(t *testing.T) {
		entry := validCatalogEntry("running-log", zipBytes)
		entry["id"] = "../escape"
		entry["zip"] = "../escape.zip"
		catJSON := makeCatalogJSON(t, []map[string]any{entry})
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return httpResponse(http.StatusOK, catJSON, nil), nil
		})
		a, _ := newTestCommunityApp(t, rt)
		if _, err := a.ListCommunityTemplates(bg); err == nil || !strings.Contains(err.Error(), "invalid id") {
			t.Fatalf("got %v, want invalid id error", err)
		}
	})

	for _, badZip := range []string{
		"../running-log.zip",
		"sub/running-log.zip",
		"https://evil.example.com/running-log.zip",
		"other.zip",
		"",
	} {
		t.Run("bad zip field "+badZip, func(t *testing.T) {
			entry := validCatalogEntry("running-log", zipBytes)
			entry["zip"] = badZip
			catJSON := makeCatalogJSON(t, []map[string]any{entry})
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return httpResponse(http.StatusOK, catJSON, nil), nil
			})
			a, _ := newTestCommunityApp(t, rt)
			if _, err := a.ListCommunityTemplates(bg); err == nil || !strings.Contains(err.Error(), "invalid zip") {
				t.Fatalf("zip=%q: got %v, want invalid zip error", badZip, err)
			}
			if err := a.OpenCommunityTemplate(bg, "running-log"); err == nil || !strings.Contains(err.Error(), "invalid zip") {
				t.Fatalf("zip=%q: got %v, want invalid zip error", badZip, err)
			}
		})
	}
}

func TestCommunityTemplateRedirects(t *testing.T) {
	zipBytes := makeZip(t, validTemplateZipEntries())
	catJSON := makeCatalogJSON(t, []map[string]any{validCatalogEntry("running-log", zipBytes)})

	t.Run("redirect to another host on catalog", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return httpResponse(http.StatusFound, nil, map[string]string{
				"Location": "https://evil.example.com/templates.json",
			}), nil
		})
		a, _ := newTestCommunityApp(t, rt)
		if _, err := a.ListCommunityTemplates(bg); err == nil || !strings.Contains(err.Error(), "another host") {
			t.Fatalf("got %v, want redirect to another host error", err)
		}
	})

	t.Run("redirect to another host on zip", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "templates.json") {
				return httpResponse(http.StatusOK, catJSON, nil), nil
			}
			return httpResponse(http.StatusFound, nil, map[string]string{
				"Location": "https://evil.example.com/running-log.zip",
			}), nil
		})
		a, opened := newTestCommunityApp(t, rt)
		if err := a.OpenCommunityTemplate(bg, "running-log"); err == nil || !strings.Contains(err.Error(), "another host") {
			t.Fatalf("got %v, want redirect to another host error", err)
		}
		if len(*opened) != 0 {
			t.Fatal("window opened despite cross-host redirect")
		}
	})

	t.Run("redirect downgrade to HTTP", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return httpResponse(http.StatusFound, nil, map[string]string{
				"Location": "http://immannino.github.io/sql.garden-templates/templates.json",
			}), nil
		})
		a, _ := newTestCommunityApp(t, rt)
		if _, err := a.ListCommunityTemplates(bg); err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
			t.Fatalf("got %v, want non-HTTPS redirect error", err)
		}
	})
}
