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

	link := repoLink{repo: repo, name: "shared"}
	in := func(dir string) func() (string, error) { return func() (string, error) { return dir, nil } }
	// Only https and ssh: a path on this machine is refused by git itself.
	if _, err := a.openRepo(bg, link, in(parent)); err == nil {
		t.Fatal("cloned over the file transport")
	}
	defer func(old string) { gitProtocols = old }(gitProtocols)
	gitProtocols = "file"

	// A path trusted before is not trusted for what gets cloned there.
	resolved, _ := filepath.EvalSymlinks(parent)
	dest := filepath.Join(resolved, "shared")
	a.rememberWorkspace(dest)
	a.approveSQL(dest, "", true)
	got, err := a.openRepo(bg, link, in(parent))
	if err != nil || got.Path != dest || got.Template {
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
	if _, err := a.openRepo(bg, link, in(parent)); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("over an existing folder: %v", err)
	}
	if got, err := a.openRepo(bg, repoLink{repo: repo, name: "cancelled"}, in("")); err != nil || got.Path != "" {
		t.Fatal("cancelling", got, err)
	}

	other := repoWith(t, map[string]string{"README.md": "hi"})
	if _, err := a.openRepo(bg, repoLink{repo: other, name: "other"}, in(parent)); err == nil || !strings.Contains(err.Error(), "garden.yml") {
		t.Fatalf("neither: %v", err)
	}
}

func TestOpenTemplateFromARepository(t *testing.T) {
	src := testTemplate(t, "SELECT * FROM orders")
	tmpl := map[string]string{}
	for _, name := range []string{"template.json", "canvas.json", "orders.csv"} {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		tmpl[name] = string(b) // one at the root
		tmpl["templates/sales/"+name] = strings.Replace(string(b), "Shop", "Sales", 1)
	}
	repo := repoWith(t, tmpl)
	defer func(old string) { gitProtocols = old }(gitProtocols)
	gitProtocols = "file"
	a := trustTestApp(t)
	a.community.cacheDir = t.TempDir()
	var opened []*session
	a.community.openWindow = func(s *session) { opened = append(opened, s) }
	noAsking := func() (string, error) { t.Fatal("a template needs no folder"); return "", nil }

	for _, sub := range []string{"", filepath.Join("templates", "sales")} {
		got, err := a.openRepo(bg, repoLink{repo: repo, name: "repo", sub: sub}, noAsking)
		// The root also has a folder, a symlink and .git, which stay behind.
		if err != nil || !got.Template {
			t.Fatal(got, err)
		}
	}
	if len(opened) != 2 {
		t.Fatalf("opened %d windows", len(opened))
	}
	for _, s := range opened {
		defer s.close()
		if _, err := s.duck.Exec("SELECT * FROM read_csv_auto('/etc/hosts')"); err == nil {
			t.Fatal("the template's engine isn't locked")
		}
	}
}

func TestParseRepoLink(t *testing.T) {
	for raw, want := range map[string]repoLink{
		"https://github.com/o/r":                         {repo: "https://github.com/o/r", name: "r"},
		"https://github.com/o/r/tree/main/a/b%20c/":      {repo: "https://github.com/o/r", name: "r", ref: "main", sub: filepath.Join("a", "b c")},
		"https://gitlab.example.com/g/p/-/tree/v1/sales": {repo: "https://gitlab.example.com/g/p", name: "p", ref: "v1", sub: "sales"},
	} {
		if got, err := parseRepoLink(raw); err != nil || got != want {
			t.Errorf("%s: %+v %v", raw, got, err)
		}
	}
	for _, bad := range []string{"https://github.com/o/r/tree/main/../x", "https://github.com/o/r/tree/main/%2e%2e/x", "https://github.com/o/r/tree/-x/y"} {
		if got, err := parseRepoLink(bad); err == nil && got.ref != "" {
			t.Errorf("%s was accepted: %+v", bad, got)
		}
	}
}

func TestSyncKeepsYourEdits(t *testing.T) {
	repo := repoWith(t, map[string]string{"theirs.sql": "1", "both.sql": "1", "mine.sql": "1", "gone.sql": "1", "kept.sql": "1", "same.sql": "1", ".gitignore": "local.sql\n"})
	defer func(old string) { gitProtocols = old }(gitProtocols)
	gitProtocols = "file"
	dir := filepath.Join(t.TempDir(), "clone")
	if err := gitClone(bg, repo, dir, ""); err != nil {
		t.Fatal(err)
	}
	write := func(root, name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "y"}} {
			if _, err := git(bg, repo, args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Upstream changes five files and adds one; here, four change and one is new.
	for _, f := range []string{"theirs.sql", "both.sql", "kept.sql", "same.sql", "new.sql"} {
		write(repo, f, "2")
	}
	os.Remove(filepath.Join(repo, "gone.sql"))
	// Upstream starts tracking a file that is ignored, and present, here.
	write(repo, "local.sql", "2")
	if _, err := git(bg, repo, "add", "-f", "local.sql"); err != nil {
		t.Fatal(err)
	}
	commit()
	write(dir, "local.sql", "mine")
	write(dir, "both.sql", "mine")
	write(dir, "kept.sql", "mine")
	write(dir, "same.sql", "2")
	write(dir, "mine.sql", "mine")
	write(dir, "draft.sql", "mine")

	if _, err := git(bg, dir, "fetch", "--quiet"); err != nil {
		t.Fatal(err)
	}
	head, err := git(bg, dir, "rev-parse", "@{upstream}")
	if err != nil {
		t.Fatal(err)
	}
	head = strings.TrimSpace(head)
	changes, _, err := sharedChanges(bg, dir, head)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gone.sql", "new.sql", "theirs.sql"}; !slices.Equal(changes.Incoming, want) {
		t.Fatalf("incoming %v", changes.Incoming)
	}
	if want := []string{"both.sql", "kept.sql", "local.sql"}; !slices.Equal(changes.Conflicts, want) {
		t.Fatalf("conflicts %v", changes.Conflicts)
	}
	if err := applyShared(bg, dir, head, []string{"both.sql"}, nil); err == nil {
		t.Fatal("replaced a file the user wasn't asked about")
	}
	if err := applyShared(bg, dir, head, changes.Conflicts, []string{"kept.sql", "local.sql"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"theirs.sql": "2", "both.sql": "2", "new.sql": "2", "same.sql": "2", "kept.sql": "mine", "local.sql": "mine", "mine.sql": "mine", "draft.sql": "mine", "gone.sql": ""} {
		got, _ := os.ReadFile(filepath.Join(dir, name))
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	// What's left as edits is exactly the user's own work.
	status, _ := git(bg, dir, "status", "--porcelain")
	if status != " M kept.sql\n M local.sql\n M mine.sql\n?? draft.sql\n" {
		t.Errorf("status %q", status)
	}
	if after, _ := git(bg, dir, "rev-parse", "HEAD"); strings.TrimSpace(after) != head {
		t.Error("not at their commit")
	}
}
