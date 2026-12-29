package main

import (
	"os"
	"testing"
)

func TestWriteReportIsPrivate(t *testing.T) {
	path, err := writeReport("<p>hi</p>")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	if data, _ := os.ReadFile(path); string(data) != "<p>hi</p>" {
		t.Fatalf("wrote %q", data)
	}
}
