package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"sql.garden/internal/template"
)

// Opening a shared workspace or a template from a git repository. The user's own git does
// the cloning, so their keys and credential helpers apply and sql.garden
// stores no tokens. What arrives is someone else's: its SQL is reviewed before
// anything runs, and it can't bring symlinks, hooks or submodules.

const cloneTimeout = 10 * time.Minute

// gitProtocols are the only transports git may use, redirects included.
var gitProtocols = "https:ssh"

// scpLike is git's short SSH form, user@host:path.
var scpLike = regexp.MustCompile(`^(?:[A-Za-z0-9_][A-Za-z0-9_.-]*@)?[A-Za-z0-9_][A-Za-z0-9_.-]+:[^:].*$`)

// parseGitURL accepts an https or ssh repository address and names the folder
// to clone it into.
func parseGitURL(raw string) (repo, name string, err error) {
	repo = strings.TrimSpace(raw)
	bad := errors.New("enter a repository's https or SSH address, such as https://github.com/team/queries.git")
	if repo == "" || strings.HasPrefix(repo, "-") || strings.ContainsFunc(repo, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return "", "", bad
	}
	var where string
	if strings.Contains(repo, "://") {
		u, err := url.Parse(repo)
		if err != nil || (u.Scheme != "https" && u.Scheme != "ssh") || u.Hostname() == "" || strings.HasPrefix(u.Hostname(), "-") {
			return "", "", bad
		}
		if _, hasPassword := u.User.Password(); hasPassword || (u.Scheme == "https" && u.User != nil) {
			// git would keep it in the clone's config.
			return "", "", errors.New("leave the token or password out of the address; git asks your credential helper for it")
		}
		where = u.Path
	} else if scpLike.MatchString(repo) {
		_, where, _ = strings.Cut(repo, ":")
	} else {
		return "", "", bad
	}
	name = strings.TrimSuffix(path.Base(strings.TrimRight(where, "/")), ".git")
	name = strings.TrimLeft(regexp.MustCompile(`[^A-Za-z0-9_.-]+`).ReplaceAllString(name, "-"), ".-")
	if name == "" {
		return "", "", bad
	}
	return repo, name, nil
}

// repoLink is what a pasted address points at.
type repoLink struct {
	repo, name string
	ref, sub   string // a folder within a branch or tag, from a browser address
}

// A folder's address as GitHub and GitLab show it in the browser.
var folderLink = regexp.MustCompile(`^(https://github\.com/[^/]+/[^/]+|https://[^?#]+?/-)/tree/([A-Za-z0-9_.][A-Za-z0-9_.-]*)/([^?#]+?)/?$`)

// parseRepoLink reads a repository address, or a folder's in the browser.
func parseRepoLink(raw string) (repoLink, error) {
	address := strings.TrimSpace(raw)
	var out repoLink
	if m := folderLink.FindStringSubmatch(address); m != nil {
		folder, err := url.PathUnescape(m[3])
		if err != nil || !filepath.IsLocal(filepath.FromSlash(folder)) {
			return out, errors.New("that link's folder isn't inside the repository")
		}
		address, out.ref, out.sub = strings.TrimSuffix(m[1], "/-"), m[2], filepath.FromSlash(folder)
	}
	repo, name, err := parseGitURL(address)
	out.repo, out.name = repo, name
	return out, err
}

// gitClone clones repo into dest, which must not exist, at ref if one is given.
func gitClone(ctx context.Context, repo, dest, ref string) error {
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	args := []string{"clone", "--quiet", "--no-recurse-submodules",
		// Kept in the clone's config, so later updates follow them too: a
		// symlink arrives as a plain file, and no hook runs.
		"-c", "core.symlinks=false", "-c", "core.hooksPath=" + os.DevNull}
	if ref != "" {
		args = append(args, "--branch="+ref)
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--", repo, dest)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+gitProtocols)
	var said bytes.Buffer
	cmd.Stderr = &said
	cmd.WaitDelay = time.Second
	hideConsole(cmd)
	if err := cmd.Run(); err != nil {
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return errors.New("git isn't installed, or isn't on the PATH")
		case ctx.Err() != nil:
			return fmt.Errorf("cloning took longer than %s", cloneTimeout)
		case said.Len() > 0:
			return fmt.Errorf("git: %s", strings.TrimSpace(said.String()))
		}
		return fmt.Errorf("git: %w", err)
	}
	return nil
}

// OpenedRepo says what an address turned out to hold.
type OpenedRepo struct {
	Path     string `json:"path"`     // the cloned workspace, for the window to open
	Template bool   `json:"template"` // a template, already opened in its own window
}

// openRepo clones link to a temporary folder to see what it is. A workspace
// goes where pickParent says, untrusted. A template's files are cached and
// opened locked. An empty result means the user cancelled.
func (a *App) openRepo(ctx context.Context, link repoLink, pickParent func() (string, error)) (OpenedRepo, error) {
	var none OpenedRepo
	tmp, err := os.MkdirTemp("", "sqlgarden-clone-")
	if err != nil {
		return none, err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // a temporary folder
	clone := filepath.Join(tmp, link.name)
	if err := gitClone(ctx, link.repo, clone, link.ref); err != nil {
		return none, err
	}
	dir := filepath.Join(clone, link.sub)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return none, fmt.Errorf("the repository has no folder %q", filepath.ToSlash(link.sub))
	}

	switch {
	case isWorkspace(dir):
		if link.sub != "" {
			return none, errors.New("a workspace has to be at its repository's root; only templates can be opened from a folder")
		}
		parent, err := pickParent()
		if err != nil || parent == "" {
			return none, err
		}
		dest, err := a.placeClone(clone, parent, link.name)
		return OpenedRepo{Path: dest}, err
	case exists(dir, "template.json"):
		name := link.name
		if link.sub != "" {
			name = filepath.Base(link.sub)
		}
		return OpenedRepo{Template: true}, a.openRepoTemplate(ctx, dir, name)
	}
	return none, errors.New("there's no sql.garden workspace (garden.yml) or template (template.json) there")
}

// placeClone moves a cloned workspace into a new folder under parent.
func (a *App) placeClone(clone, parent, name string) (string, error) {
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(parent, name)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s already exists; open it with Open Workspace Folder, or choose another place", dest)
	}
	if err := os.Rename(clone, dest); err != nil {
		// The temporary folder is on another disk.
		if err := os.CopyFS(dest, os.DirFS(clone)); err != nil {
			os.RemoveAll(dest) //nolint:errcheck // it's ours: it didn't exist
			return "", err
		}
	}
	// Whatever was at this path before, this content hasn't been seen.
	a.forgetTrust(dest)
	a.rememberClone(dest)
	return dest, nil
}

// templateFiles reads a template's files from dir, within the limits a
// downloaded template has. A repository holds other things too, such as a
// license, so only what a template can be made of is taken.
func templateFiles(dir string) (map[string][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	var total int64
	for _, e := range entries {
		name := e.Name()
		part := name == "template.json" || name == "canvas.json" || name == "README.md" || strings.HasSuffix(name, ".csv")
		if !part || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		if total += info.Size(); total > template.MaxTotalBytes || len(files) == communityMaxFiles {
			return nil, errors.New("that template is too big: it can have 64 files and 5 MB")
		}
		if files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// openRepoTemplate caches the template in dir and opens it in a new window,
// with file and network access off.
func (a *App) openRepoTemplate(ctx context.Context, dir, name string) error {
	files, err := templateFiles(dir)
	if err != nil {
		return err
	}
	// The folder is named for what's in it, so the same template is one window.
	sum := sha256.New()
	for _, f := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(sum, "%s\x00%d\x00", f, len(files[f]))
		sum.Write(files[f])
	}
	root, err := a.communityCacheRoot()
	if err != nil {
		return err
	}
	cached, err := filepath.Abs(filepath.Join(root, fmt.Sprintf("git-%s-%x", name, sum.Sum(nil))))
	if err != nil {
		return err
	}
	if err := ensureCachedTemplateDir(root, cached, name, files); err != nil {
		return err
	}
	return a.openTemplateWindow(ctx, cached)
}

// CloneWorkspace opens what a repository address holds: a shared workspace,
// cloned where the user says, or a template.
func (a *App) CloneWorkspace(ctx context.Context, address string) (OpenedRepo, error) {
	if a.locked(ctx) {
		return OpenedRepo{}, errors.New("a template window can't fetch anything; open the link from another window")
	}
	link, err := parseRepoLink(address)
	if err != nil {
		return OpenedRepo{}, err
	}
	return a.openRepo(ctx, link, pickCloneParent)
}

// forgetTrust makes dir a folder sql.garden hasn't seen.
func (a *App) forgetTrust(dir string) {
	a.reviewMu.Lock()
	defer a.reviewMu.Unlock()
	delete(a.trusted, dir)
	if a.persist == nil {
		return
	}
	for key, list := range map[string][]string{
		settingTrustedWorkspaces: a.trustedWorkspaces(),
		settingRecentWorkspaces:  a.recentWorkspaces(),
	} {
		b, _ := json.Marshal(slices.DeleteFunc(list, func(p string) bool { return p == dir }))
		_ = a.persist.SetSetting(key, string(b))
	}
	_ = a.persist.SetSetting(settingApprovedSQL+dir, "")
}
