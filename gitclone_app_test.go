package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

func TestParseGitURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/team/queries.git":    "queries",
		"  https://example.com/a/b/My Queries  ": "",
		"ssh://git@example.com:2222/team/q/":     "q",
		"git@github.com:team/q.git":              "q",
		"myhost:team/.hidden":                    "hidden",
	} {
		_, name, err := parseGitURL(raw)
		if name != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", raw, name, err)
		}
	}
	for _, bad := range []string{
		"", "--upload-pack=touch /tmp/x", "file:///etc", "/srv/repo", "http://example.com/q", "git://example.com/q",
		"ext::sh -c id", "ext::sh", `C:\repo`, "https://token@example.com/q", "https://u:p@example.com/q",
		"ssh://u:p@example.com/q", "ssh://-oProxyCommand=x/q", "https://example.com/..",
	} {
		if _, _, err := parseGitURL(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// repoWith commits the files (and a symlink) to a new repository.
func repoWith(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "link")); err != nil {
		t.Skip("no symlinks")
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "x"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return dir
}

func TestCloneWorkspace(t *testing.T) {
	src := t.TempDir()
	if err := workspace.Init(src, "shared"); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(src, "garden.yml"))
	if err != nil {
		t.Fatal(err)
	}
	repo := repoWith(t, map[string]string{"garden.yml": string(manifest)})
	a := trustTestApp(t)
	db, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a.persist = db
	parent := t.TempDir()

	// Only https and ssh: a path on this machine is refused by git itself.
	if _, err := a.cloneWorkspace(bg, repo, "local", parent); err == nil {
		t.Fatal("cloned over the file transport")
	}
	defer func(old string) { gitProtocols = old }(gitProtocols)
	gitProtocols = "file"

	// A path trusted before is not trusted for what gets cloned there.
	resolved, _ := filepath.EvalSymlinks(parent)
	dest := filepath.Join(resolved, "shared")
	a.rememberWorkspace(dest)
	a.approveSQL(dest, "", true)
	got, err := a.cloneWorkspace(bg, repo, "shared", parent)
	if err != nil || got != dest {
		t.Fatal(got, err)
	}
	if a.isTrusted(dest) || slices.Contains(a.recentWorkspaces(), dest) {
		t.Fatal("still trusted")
	}
	if _, ok := a.approved(dest); ok {
		t.Fatal("SQL still approved")
	}
	if fi, err := os.Lstat(filepath.Join(dest, "link")); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("the symlink arrived as one: %v", err)
	}
	if _, err := a.cloneWorkspace(bg, repo, "shared", parent); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("over an existing folder: %v", err)
	}

	other := repoWith(t, map[string]string{"README.md": "hi"})
	if _, err := a.cloneWorkspace(bg, other, "other", parent); err == nil || !strings.Contains(err.Error(), "garden.yml") {
		t.Fatalf("not a workspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(parent, "other")); !os.IsNotExist(err) {
		t.Fatal("it was left behind")
	}
}
