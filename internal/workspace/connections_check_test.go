package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckConnectionsProblems(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "connections.yml")
	if probs := checkConnections(dir); len(probs) != 0 {
		t.Fatalf("no file: %v", probs)
	}
	os.WriteFile(path, []byte("connections:\n  - id: a\n    password: { env: 5 }\n"), 0o644)
	if probs := checkConnections(dir); len(probs) != 1 {
		t.Fatalf("number as a variable name: %v", probs)
	}
	os.Remove(path)
	os.Mkdir(path, 0o755) // there, but can't be read
	if probs := checkConnections(dir); len(probs) != 1 {
		t.Fatalf("unreadable: %v", probs)
	}
}
