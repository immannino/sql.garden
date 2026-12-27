package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Opening a shared workspace from a git repository. The user's own git does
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

// gitClone clones repo into dest, which must not exist.
func gitClone(ctx context.Context, repo, dest string) error {
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--no-recurse-submodules",
		// Kept in the clone's config, so later updates follow them too: a
		// symlink arrives as a plain file, and no hook runs.
		"-c", "core.symlinks=false", "-c", "core.hooksPath="+os.DevNull,
		"--", repo, dest)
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

// cloneWorkspace clones repo into a new folder under parent and leaves it
// untrusted. A repository that isn't a workspace is removed again.
func (a *App) cloneWorkspace(ctx context.Context, repo, name, parent string) (string, error) {
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(parent, name)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s already exists; open it with Open Workspace Folder, or choose another place", dest)
	}
	if err := gitClone(ctx, repo, dest); err != nil {
		os.RemoveAll(dest) //nolint:errcheck // it's ours: it didn't exist
		return "", err
	}
	if !isWorkspace(dest) {
		os.RemoveAll(dest) //nolint:errcheck
		return "", errors.New("that repository isn't a sql.garden workspace: it has no garden.yml at its root")
	}
	// Whatever was at this path before, this content hasn't been seen.
	a.forgetTrust(dest)
	a.rememberClone(dest)
	return dest, nil
}

// CloneWorkspace asks where to put a shared workspace, clones it there and
// returns the folder, or "" if cancelled. The window then opens it like any
// folder it hasn't seen.
func (a *App) CloneWorkspace(ctx context.Context, address string) (string, error) {
	if a.locked(ctx) {
		return "", errors.New("a template window can't fetch anything; open the repository from another window")
	}
	repo, name, err := parseGitURL(address)
	if err != nil {
		return "", err
	}
	parent, err := pickCloneParent()
	if err != nil || parent == "" {
		return "", err
	}
	return a.cloneWorkspace(ctx, repo, name, parent)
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
