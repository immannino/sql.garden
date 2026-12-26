package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sql.garden/internal/release"
)

func TestExtraArgumentsAreRefused(t *testing.T) {
	app := t.TempDir()
	for _, args := range [][]string{
		{"env", "create", "--app-dir", app, "a", "b"},
		{"env", "rm", "--app-dir", app, "a", "b"},
		{"env", "use", "--app-dir", app, "a", "b"},
		{"env", "use", "--app-dir", app, "--none", "a"},
		{"env", "show", "--app-dir", app, "a", "b"},
		{"config", "get", "--app-dir", app, "theme", "x"},
		{"config", "unset", "--app-dir", app, "theme", "x"},
	} {
		if code, _, stderr := runCLI(args...); code != exitUsage || !strings.Contains(stderr, "usage") {
			t.Errorf("%v: %d %q", args, code, stderr)
		}
	}
}

func TestReadStateDBPathWithURICharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a?b#c%20.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Skip(err) // Windows can't name a file this
	}
	_, _, _, err := readStateDB(path)
	// An empty file opens and has no table; a mangled path isn't found at all.
	if err == nil || !strings.Contains(err.Error(), "no such table") {
		t.Fatalf("err = %v", err)
	}
}

func TestOversizedBinaryIsRefused(t *testing.T) {
	defer func() { maxDownload = release.MaxDownload }()
	maxDownload = 4
	if _, err := readBinary("sqlgarden", strings.NewReader("12345")); err == nil {
		t.Fatal("installed half a binary")
	}
	if b, err := readBinary("sqlgarden", strings.NewReader("1234")); err != nil || string(b) != "1234" {
		t.Fatalf("%q %v", b, err)
	}
}
