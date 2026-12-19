package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBundledCLI(t *testing.T) {
	dir := t.TempDir()
	macos := filepath.Join(dir, "sql.garden.app", "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(macos, "sql.garden")

	if _, err := bundledCLI(exe); err == nil || !strings.Contains(err.Error(), "doesn't include") {
		t.Fatalf("no CLI in bundle: got %v", err)
	}
	cli := filepath.Join(macos, "sqlgarden")
	if err := os.WriteFile(cli, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := bundledCLI(exe); err != nil || got != cli {
		t.Fatalf("bundledCLI = %q, %v", got, err)
	}

	for exe, want := range map[string]string{
		"/usr/local/bin/sql.garden": "app bundle",
		"/private/var/folders/x/AppTranslocation/ABC/d/sql.garden.app/Contents/MacOS/sql.garden": "Applications folder",
		"/Volumes/sql.garden/sql.garden.app/Contents/MacOS/sql.garden":                           "Applications folder",
	} {
		if _, err := bundledCLI(exe); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("bundledCLI(%s) = %v, want %q", exe, err, want)
		}
	}
}

func TestLinkCLI(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app", "sqlgarden")
	link := filepath.Join(dir, "bin", "sqlgarden") // bin doesn't exist yet

	if err := linkCLI(target, link, false); err != nil {
		t.Fatalf("first link: %v", err)
	}
	if got, _ := os.Readlink(link); got != target {
		t.Fatalf("link points at %q", got)
	}
	if err := linkCLI(target, link, false); err != nil {
		t.Fatalf("linking again should be a no-op: %v", err)
	}

	other := filepath.Join(dir, "other")
	if err := linkCLI(other, link, false); !errors.Is(err, errOtherCLI) {
		t.Fatalf("link to another copy: got %v, want errOtherCLI", err)
	}
	if err := linkCLI(other, link, true); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if got, _ := os.Readlink(link); got != other {
		t.Fatalf("after replace, link points at %q", got)
	}

	file := filepath.Join(dir, "bin", "file")
	os.WriteFile(file, []byte("x"), 0o755)
	if err := linkCLI(target, file, false); !errors.Is(err, errOtherCLI) {
		t.Fatalf("regular file: got %v, want errOtherCLI", err)
	}
	if !strings.Contains(describeExisting(file), "copy") || !strings.Contains(describeExisting(link), other) {
		t.Errorf("describeExisting: %q / %q", describeExisting(file), describeExisting(link))
	}
}

func TestLinkCLINeedsAdmin(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a read-only folder")
	}
	ro := filepath.Join(t.TempDir(), "ro")
	os.Mkdir(ro, 0o555)
	t.Cleanup(func() { os.Chmod(ro, 0o755) })
	if err := linkCLI("/x/sqlgarden", filepath.Join(ro, "sqlgarden"), false); !errors.Is(err, errNeedsAdmin) {
		t.Fatalf("got %v, want errNeedsAdmin", err)
	}
}
