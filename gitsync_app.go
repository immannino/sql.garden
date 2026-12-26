package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Syncing a shared workspace with its repository, keeping the user's edits.
// Files only the repository changed are updated; files changed on both sides
// are kept or replaced as the user chooses. Nothing is committed or pushed:
// the user's edits stay uncommitted on top of the repository's latest commit.
//
// git runs programs named in a repository's config, so this only touches
// folders sql.garden cloned, whose config it wrote.

const settingClonedWorkspaces = "workspace_cloned"

// SharedChanges is what a sync would do.
type SharedChanges struct {
	Commit    string   `json:"commit"`    // the repository's commit this describes
	Incoming  []string `json:"incoming"`  // files that would be updated
	Conflicts []string `json:"conflicts"` // files changed here and there
}

func (a *App) clonedWorkspaces() []string {
	if a.persist == nil {
		return nil
	}
	raw, _ := a.persist.Setting(settingClonedWorkspaces)
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func (a *App) rememberClone(dir string) {
	if all := a.clonedWorkspaces(); a.persist != nil && !slices.Contains(all, dir) {
		b, _ := json.Marshal(append(all, dir))
		_ = a.persist.SetSetting(settingClonedWorkspaces, string(b))
	}
}

func (a *App) sharedFolder(ctx context.Context) (string, error) {
	if a.locked(ctx) {
		return "", errors.New("a template window can't fetch anything")
	}
	dir := a.sess(ctx).store.Folder()
	if dir == "" || !slices.Contains(a.clonedWorkspaces(), dir) {
		return "", errors.New("only a workspace opened with Open from Git URL can be synced here; use git for this one")
	}
	return dir, nil
}

// git runs in a cloned workspace and returns what it printed.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{
		"--literal-pathspecs", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false",
	}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+gitProtocols)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	cmd.WaitDelay = time.Second
	hideConsole(cmd)
	if err := cmd.Run(); err != nil {
		if said.Len() > 0 {
			return "", fmt.Errorf("git: %s", strings.TrimSpace(said.String()))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return out.String(), nil
}

// sharedChanges compares the folder with commit, which must be ahead of it.
func sharedChanges(ctx context.Context, dir, commit string) (SharedChanges, []string, error) {
	out := SharedChanges{Commit: commit, Incoming: []string{}, Conflicts: []string{}}
	if _, err := git(ctx, dir, "merge-base", "--is-ancestor", "HEAD", commit); err != nil {
		return out, nil, errors.New("this folder has commits the repository doesn't; bring them together with git")
	}
	theirs, err := git(ctx, dir, "diff", "--name-only", "--no-renames", "-z", "HEAD", commit)
	if err != nil {
		return out, nil, err
	}
	status, err := git(ctx, dir, "status", "--porcelain", "--no-renames", "--untracked-files=all", "-z")
	if err != nil {
		return out, nil, err
	}
	mine := map[string]bool{}
	for _, entry := range strings.Split(status, "\x00") {
		if len(entry) > 3 {
			mine[entry[3:]] = true
		}
	}
	tracked, err := git(ctx, dir, "ls-tree", "-r", "--name-only", "-z", "HEAD")
	if err != nil {
		return out, nil, err
	}
	inHead := map[string]bool{}
	for _, p := range strings.Split(tracked, "\x00") {
		inHead[p] = true
	}
	var update []string // theirs-only: safe to take
	for _, p := range strings.Split(theirs, "\x00") {
		switch {
		case p == "":
		// An untracked file is yours too, even one git ignores.
		case !mine[p] && (inHead[p] || !exists(dir, p)):
			update = append(update, p)
			out.Incoming = append(out.Incoming, p)
		default:
			same, err := sameAsCommit(ctx, dir, commit, p)
			if err != nil {
				return out, nil, err
			}
			if !same {
				out.Conflicts = append(out.Conflicts, p)
			}
		}
	}
	return out, update, nil
}

func exists(dir, path string) bool {
	_, err := os.Lstat(filepath.Join(dir, path))
	return err == nil
}

// blob is the hash of a file in commit, or "" if it has none there.
func blob(ctx context.Context, dir, commit, path string) (string, error) {
	line, err := git(ctx, dir, "ls-tree", commit, "--", path)
	if fields := strings.Fields(line); len(fields) >= 3 {
		return fields[2], err
	}
	return "", err
}

// sameAsCommit says whether the file here is already what commit has.
func sameAsCommit(ctx context.Context, dir, commit, path string) (bool, error) {
	there, err := blob(ctx, dir, commit, path)
	if err != nil {
		return false, err
	}
	if !exists(dir, path) {
		return there == "", nil
	}
	here, err := git(ctx, dir, "hash-object", "--", path)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(here) == there, nil
}

// takeTheirs makes the file here what commit has, deleting it if commit did.
func takeTheirs(ctx context.Context, dir, commit, path string) error {
	there, err := blob(ctx, dir, commit, path)
	if err != nil {
		return err
	}
	if there == "" {
		err := os.Remove(filepath.Join(dir, path))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	_, err = git(ctx, dir, "checkout", commit, "--", path)
	return err
}

// applyShared brings the folder to commit. keepMine names the conflicting
// files to keep; every other conflict takes the repository's version, so it
// has to have been listed as one the user saw.
func applyShared(ctx context.Context, dir, commit string, seen, keepMine []string) error {
	changes, update, err := sharedChanges(ctx, dir, commit)
	if err != nil {
		return err
	}
	for _, p := range changes.Conflicts {
		if !slices.Contains(seen, p) {
			return fmt.Errorf("%s changed while you were choosing; check again", p)
		}
		if !slices.Contains(keepMine, p) {
			update = append(update, p)
		}
	}
	for _, p := range update {
		if err := takeTheirs(ctx, dir, commit, p); err != nil {
			return err
		}
	}
	// Move to their commit without touching files: kept edits stay as edits.
	_, err = git(ctx, dir, "reset", "--quiet", "--mixed", commit)
	return err
}

// CheckSharedWorkspace fetches this window's repository and says what a sync
// would change. Nothing in the folder changes.
func (a *App) CheckSharedWorkspace(ctx context.Context) (SharedChanges, error) {
	dir, err := a.sharedFolder(ctx)
	if err != nil {
		return SharedChanges{}, err
	}
	if _, err := git(ctx, dir, "fetch", "--quiet", "--no-recurse-submodules"); err != nil {
		return SharedChanges{}, err
	}
	commit, err := git(ctx, dir, "rev-parse", "--verify", "@{upstream}^{commit}")
	if err != nil {
		return SharedChanges{}, err
	}
	changes, _, err := sharedChanges(ctx, dir, strings.TrimSpace(commit))
	return changes, err
}

// SyncSharedWorkspace applies what CheckSharedWorkspace showed. The window
// saves first and reloads afterwards, which reviews any new SQL.
func (a *App) SyncSharedWorkspace(ctx context.Context, shown SharedChanges, keepMine []string) error {
	dir, err := a.sharedFolder(ctx)
	if err != nil {
		return err
	}
	return applyShared(ctx, dir, shown.Commit, shown.Conflicts, keepMine)
}
