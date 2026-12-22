package template

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeMinimalTemplate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       "Minimal",
		"description": "A minimal valid template.",
		"author":      "Tester",
		"license":     "MIT",
		"tags":        []string{"demo", "sql"},
	})
	writeJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
		"tables": []map[string]any{
			{"file": "items.csv", "name": "items", "nodeId": "tbl_items", "x": 0, "y": 0},
		},
		"nodes": []map[string]any{
			{"type": "query", "nodeId": "q_1", "name": "All", "sql": "SELECT * FROM items", "hasPosition": true, "x": 0, "y": 100},
		},
	})
	if err := os.WriteFile(filepath.Join(dir, "items.csv"), []byte("id,name\n1,a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func hasProblem(probs []Problem, substr string) bool {
	for _, p := range probs {
		if strings.Contains(p.String(), substr) {
			return true
		}
	}
	return false
}

func TestValidateWebDataURL(t *testing.T) {
	valid := []string{
		"https://example.com/data.csv",
		"https://raw.githubusercontent.com/org/repo/main/file.parquet",
		"https://data.sub.example.org/v1/export.json?raw=1",
		"https://Example.COM/path",
	}
	for _, u := range valid {
		if errs := ValidateWebDataURL(u); len(errs) != 0 {
			t.Errorf("ValidateWebDataURL(%q) = %v, want valid", u, errs)
		}
	}

	cases := []struct {
		name string
		url  string
		want string
	}{
		{"empty", "", "required"},
		{"http scheme", "http://example.com/data.csv", "https"},
		{"file scheme", "file:///etc/passwd", "https"},
		{"ftp scheme", "ftp://example.com/data.csv", "https"},
		{"credentials user:pass", "https://user:pass@example.com/data.csv", "credentials"},
		{"credentials user only", "https://user@example.com/data.csv", "credentials"},
		{"explicit port 8443", "https://example.com:8443/data.csv", "port"},
		{"explicit port 443", "https://example.com:443/data.csv", "port"},
		{"empty trailing colon port", "https://example.com:/data.csv", "port"},
		{"ipv4 loopback", "https://127.0.0.1/data.csv", "IP address"},
		{"ipv4 public", "https://93.184.216.34/data.csv", "IP address"},
		{"ipv4 link-local metadata", "https://169.254.169.254/latest/meta-data/", "IP address"},
		{"ipv6 loopback", "https://[::1]/data.csv", "IP address"},
		{"ipv6 address", "https://[2001:db8::1]/data.csv", "IP address"},
		{"decimal ip", "https://2130706433/data.csv", "IP address"},
		{"hex ip", "https://0x7f000001/data.csv", "IP address"},
		{"octal ip", "https://0177.0.0.1/data.csv", "IP address"},
		{"localhost", "https://localhost/data.csv", "localhost"},
		{"localhost trailing dot", "https://localhost./data.csv", "localhost"},
		{"subdomain of localhost", "https://api.localhost/data.csv", "localhost"},
		{"missing host", "https:///data.csv", "host name"},
		{"single-label host", "https://intranet/data.csv", "invalid host name"},
		{"whitespace", "https://example.com/my file.csv", "whitespace"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := ValidateWebDataURL(tc.url)
			if len(errs) == 0 {
				t.Fatalf("ValidateWebDataURL(%q) = valid, want error containing %q", tc.url, tc.want)
			}
			joined := strings.Join(errs, "; ")
			if !strings.Contains(joined, tc.want) {
				t.Errorf("ValidateWebDataURL(%q) = %q, want substring %q", tc.url, joined, tc.want)
			}
		})
	}
}

func TestReportsEveryProblemNotJustFirst(t *testing.T) {
	dir := t.TempDir()
	writeJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     2,
		"title":       strings.Repeat("a", 81),
		"description": "",
		"author":      "",
		"license":     "",
		"tags":        []string{"BadTag", "", "ok"},
		"bogusOne":    1,
		"bogusTwo":    2,
	})
	writeJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
		"extraKey": true,
		"tables":   []any{},
		"nodes": []map[string]any{
			{"type": "ingest", "nodeId": "i1", "name": "Bad", "unknownNodeField": 123},
		},
	})
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Check(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantSubstrs := []string{
		`template.json: unknown field "bogusOne"`,
		`template.json: unknown field "bogusTwo"`,
		`template.json: version must be 1`,
		`template.json: title is 81 characters (max 80)`,
		`template.json: description must not be empty`,
		`template.json: author must not be empty`,
		`template.json: license must not be empty`,
		`template.json: tags[0] ("BadTag") must be lowercase`,
		`template.json: tags[1] must not be empty`,
		`canvas.json: unknown field "extraKey"`,
		`canvas.json: nodes[0]: unknown field "unknownNodeField"`,
		`node kind "ingest" is not allowed`,
		`notes.txt: unexpected file`,
	}
	for _, want := range wantSubstrs {
		if !hasProblem(res.Problems, want) {
			t.Errorf("missing expected problem %q; got:\n%v", want, res.Problems)
		}
	}
}

func TestBoundaryLengthsAndTagCounts(t *testing.T) {
	dir := makeMinimalTemplate(t)
	writeJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       strings.Repeat("é", 80),
		"description": strings.Repeat("é", 300),
		"author":      "Tester",
		"license":     "CC-BY-4.0",
		"tags":        []string{"t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8"},
	})
	res, err := Check(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid() {
		t.Fatalf("expected valid at exact boundaries, got: %v", res.Problems)
	}

	// Exceed description length and tag count.
	writeJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       "Ok",
		"description": strings.Repeat("x", 301),
		"author":      "Tester",
		"license":     "MIT",
		"tags":        []string{"t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8", "t9"},
	})
	res, err = Check(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(res.Problems, "description is 301 characters (max 300)") {
		t.Errorf("missing description length problem: %v", res.Problems)
	}
	if !hasProblem(res.Problems, "tags has 9 items (max 8)") {
		t.Errorf("missing tags count problem: %v", res.Problems)
	}
}

func TestFolderRulesSymlinkSubfolderSizeAndPaths(t *testing.T) {
	t.Run("subfolder rejected", func(t *testing.T) {
		dir := makeMinimalTemplate(t)
		if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := Check(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !hasProblem(res.Problems, "sub: subfolders are not allowed") {
			t.Errorf("got %v", res.Problems)
		}
	})

	t.Run("symlink file rejected and not followed", func(t *testing.T) {
		dir := makeMinimalTemplate(t)
		outside := filepath.Join(t.TempDir(), "secret.csv")
		if err := os.WriteFile(outside, []byte("a\n1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, "items.csv")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "items.csv")); err != nil {
			t.Fatal(err)
		}
		loaded := false
		res, err := Check(dir, func() (Engine, error) {
			return &fakeEngine{onLoad: func(name, path string) error {
				loaded = true
				return nil
			}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !hasProblem(res.Problems, "items.csv: symlinks are not allowed") {
			t.Errorf("got %v", res.Problems)
		}
		if loaded {
			t.Error("symlinked CSV should never be passed to Engine.LoadCSV")
		}
	})

	t.Run("dot-dot and absolute paths rejected", func(t *testing.T) {
		dir := makeMinimalTemplate(t)
		writeJSON(t, filepath.Join(dir, "canvas.json"), map[string]any{
			"tables": []map[string]any{
				{"file": "../secret.csv", "name": "t1", "nodeId": "t_1"},
				{"file": "/etc/passwd", "name": "t2", "nodeId": "t_2"},
			},
			"nodes": []any{},
		})
		res, err := Check(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !hasProblem(res.Problems, `must not contain ".."`) {
			t.Errorf("missing '..' problem: %v", res.Problems)
		}
		if !hasProblem(res.Problems, `not an absolute path`) {
			t.Errorf("missing absolute path problem: %v", res.Problems)
		}
	})

	t.Run("total size over 5 MB rejected", func(t *testing.T) {
		dir := makeMinimalTemplate(t)
		big := make([]byte, MaxTotalBytes+1)
		for i := range big {
			big[i] = 'a'
		}
		if err := os.WriteFile(filepath.Join(dir, "items.csv"), big, 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := Check(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !hasProblem(res.Problems, "max 5 MB") {
			t.Errorf("missing 5 MB size problem: %v", res.Problems)
		}
	})
}

func TestWebDataOverlapAndTableConflict(t *testing.T) {
	dir := makeMinimalTemplate(t)
	writeJSON(t, filepath.Join(dir, "template.json"), map[string]any{
		"version":     1,
		"title":       "Conflict",
		"description": "Table in both places.",
		"author":      "Tester",
		"license":     "MIT",
		"webData": []map[string]any{
			{
				"table":  "items",
				"url":    "https://example.com/items.parquet",
				"format": "parquet",
				"sample": "items.csv",
			},
		},
	})
	res, err := Check(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasProblem(res.Problems, `listed in both webData and canvas.json tables`) {
		t.Errorf("missing overlap problem: %v", res.Problems)
	}
}

type fakeEngine struct {
	onLoad  func(name, path string) error
	onQuery func(sql string) ([][]any, error)
	locked  bool
}

func (f *fakeEngine) LoadCSV(name, path string) error {
	if f.onLoad != nil {
		return f.onLoad(name, path)
	}
	return nil
}

func (f *fakeEngine) LockDown() error {
	f.locked = true
	return nil
}

func (f *fakeEngine) Query(q string) ([][]any, error) {
	if f.onQuery != nil {
		return f.onQuery(q)
	}
	return nil, nil
}

func (f *fakeEngine) Close() error { return nil }
