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
	os.Remove(path)

	// Non-string keychain values, empty keychain ids, and empty/non-string env
	// values must all fail validation.
	for name, body := range map[string]string{
		"non-string keychain on host": "connections:\n  - id: a\n    host: { keychain: 123 }\n",
		"non-string keychain on dsn":  "connections:\n  - id: a\n    dsn: { keychain: 123 }\n",
		"empty keychain id":           "connections:\n  - id: a\n    dsn: { keychain: 'sql.garden/connection:' }\n",
		"empty env on secret":         "connections:\n  - id: a\n    password: { env: '' }\n",
		"blank env on secret":         "connections:\n  - id: a\n    password: { env: '   ' }\n",
		"empty env on host":           "connections:\n  - id: a\n    host: { env: '' }\n",
		"non-string env on host":      "connections:\n  - id: a\n    host: { env: 42 }\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if probs := checkConnections(dir); len(probs) == 0 {
				t.Fatalf("%s: expected validation error, got none", name)
			}
		})
	}

	valid := "connections:\n  - id: a\n    host: { env: PG_HOST }\n    password: { env: PG_PASS }\n  - id: b\n    dsn: { keychain: 'sql.garden/connection:b' }\n"
	if err := os.WriteFile(path, []byte(valid), 0o644); err != nil {
		t.Fatal(err)
	}
	if probs := checkConnections(dir); len(probs) != 0 {
		t.Fatalf("valid references failed: %v", probs)
	}
}
