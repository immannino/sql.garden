package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"sql.garden/internal/workspace"
)

func TestConfigSetNonSecretFromEnvAndStdin(t *testing.T) {
	_, _ = useTestState(t)

	t.Setenv("SQG_THEME", "dark")
	if code, stdout, stderr := runCLI("config", "set", "theme", "--from-env", "SQG_THEME"); code != 0 || stdout != "theme = dark\n" {
		t.Fatalf("set --from-env: %d %q %q", code, stdout, stderr)
	}
	stdin = strings.NewReader("light\n")
	if code, stdout, stderr := runCLI("config", "set", "theme", "--stdin"); code != 0 || stdout != "theme = light\n" {
		t.Fatalf("set --stdin: %d %q %q", code, stdout, stderr)
	}
	if code, _, stderr := runCLI("config", "set", "theme", "dark", "--from-env", "SQG_THEME"); code != exitUsage || !strings.Contains(stderr, "not both") {
		t.Fatalf("both arg and --from-env: %d %q", code, stderr)
	}
	if code, _, stderr := runCLI("config", "set", "theme", "dark", "--stdin"); code != exitUsage || !strings.Contains(stderr, "not both") {
		t.Fatalf("both arg and --stdin: %d %q", code, stderr)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestTestActionJSONEmptyResultsAndEncodeError(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.Init(dir, "empty"); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI("test", "--json", dir)
	if code != exitOK {
		t.Fatalf("empty test --json: %d %s %s", code, stdout, stderr)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout)
	}
	if got := strings.TrimSpace(string(payload["results"])); got != "[]" {
		t.Fatalf("results = %s, want []", got)
	}

	var errBuf bytes.Buffer
	if code := run([]string{"test", "--json", dir}, failWriter{}, &errBuf); code != exitFailed {
		t.Fatalf("broken stdout: exit %d, want %d (stderr=%q)", code, exitFailed, errBuf.String())
	}
}

func TestLoadWorkspaceWithGlobMetacharsInPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws[1]")
	if err := workspace.Init(dir, "bracketed"); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	pq := filepath.Join(dataDir, "items.parquet")
	if _, err := db.Exec(`COPY (SELECT 42 AS n) TO ` + literal(pq) + ` (FORMAT PARQUET)`); err != nil {
		t.Fatal(err)
	}

	st, _, _, err := workspace.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	warns := loadWorkspace(db, dir, st)
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	var n int
	if err := db.QueryRow(`SELECT n FROM items`).Scan(&n); err != nil || n != 42 {
		t.Fatalf("items n = %d, err = %v", n, err)
	}
}

func TestConnectionOfHandlesMissingFields(t *testing.T) {
	cases := []struct {
		node workspace.Node
		want string
	}{
		{workspace.Node{}, ""},
		{workspace.Node{"connection": nil}, ""},
		{workspace.Node{"connection": map[string]any{"catalog": "prod"}}, "prod"},
		{workspace.Node{"connection": map[string]any{"schema": "public"}}, "public"},
		{workspace.Node{"connection": map[string]any{"catalog": "prod", "schema": "public"}}, "prod.public"},
		{workspace.Node{"connection": map[string]any{"catalog": "prod", "schema": ""}}, "prod"},
		{workspace.Node{"connection": map[string]any{}}, "map[]"},
	}
	for _, tc := range cases {
		if got := connectionOf(tc.node); got != tc.want {
			t.Errorf("connectionOf(%v) = %q, want %q", tc.node, got, tc.want)
		}
	}
}

func TestJSONValueHandlesNaNAndInf(t *testing.T) {
	var out, errBuf bytes.Buffer
	rows := [][]any{
		{math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), []any{math.NaN()}, map[string]any{"x": math.Inf(1)}},
	}
	cols := []string{"nan", "pinf", "ninf", "f32", "arr", "obj"}
	if err := printRows(&out, &errBuf, "json", cols, rows, 1); err != nil {
		t.Fatalf("printRows json failed on NaN/Inf: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if decoded[0]["nan"] != "NaN" || decoded[0]["pinf"] != "+Inf" || decoded[0]["ninf"] != "-Inf" || decoded[0]["f32"] != "NaN" {
		t.Fatalf("unexpected decoded values: %+v", decoded[0])
	}
}

func TestPrintRowsUTF8TruncationAndAlignment(t *testing.T) {
	// 30 two-byte runes = 60 bytes, <= 60 runes -> must not be truncated.
	thirty := strings.Repeat("é", 30)
	// 65 two-byte runes -> truncated to 57 runes + "..." and valid UTF-8.
	sixtyFive := strings.Repeat("é", 65)

	var out, errBuf bytes.Buffer
	if err := printRows(&out, &errBuf, "table", []string{"k", "v"}, [][]any{
		{thirty, "a"},
		{sixtyFive, "b"},
	}, 2); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !utf8.ValidString(text) {
		t.Fatalf("table output contains invalid UTF-8: %q", text)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d:\n%s", len(lines), text)
	}
	if !strings.HasPrefix(lines[2], thirty+"  ") {
		t.Fatalf("30-rune string should not be truncated: %q", lines[2])
	}
	wantTrunc := strings.Repeat("é", 57) + "..."
	if !strings.HasPrefix(lines[3], wantTrunc+"  ") {
		t.Fatalf("65-rune string truncated wrong: %q", lines[3])
	}
	// Column 2 must line up by rune count, not byte count.
	col2Idx := func(line string) int {
		return utf8.RuneCountInString(line[:strings.LastIndex(line, " ")+1])
	}
	if col2Idx(lines[2]) != col2Idx(lines[3]) {
		t.Fatalf("columns misaligned:\n%s", text)
	}
}

func TestCIWorkflowUsesSudo(t *testing.T) {
	if !strings.Contains(ciWorkflow, "sudo tar -xz -C /usr/local/bin sqlgarden") {
		t.Fatalf("ciWorkflow missing sudo for /usr/local/bin:\n%s", ciWorkflow)
	}
}

func TestLauncherEmptyOutputReturnsError(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-specific launcher branch")
	}
	err := launcher("/usr/bin/false")
	if err == nil || strings.TrimSpace(err.Error()) == "" {
		t.Fatalf("expected non-empty error from failing command with no output, got %v", err)
	}
}
