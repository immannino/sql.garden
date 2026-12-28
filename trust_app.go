package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strconv"

	"sql.garden/internal/workspace"
)

// A workspace's queries and charts run when it opens, with access to files
// and the network. So a folder sql.garden hasn't opened before isn't loaded
// until the user has seen its SQL. Trust is per folder; SQL that arrives later
// is reviewed by itself (sqlreview_app.go).

const settingTrustedWorkspaces = "workspace_trusted"

// WorkspaceReview is a folder waiting for the user to look at its SQL.
type WorkspaceReview struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	State string `json:"state"` // the canvases, as LoadCanvasState returns them
}

type workspaceReview struct {
	WorkspaceReview
	newWindow bool
	digest    [sha256.Size]byte
	taken     bool // a window is showing it
}

func (a *App) isTrusted(dir string) bool {
	a.reviewMu.Lock()
	ok := a.trusted[dir]
	a.reviewMu.Unlock()
	return ok || slices.Contains(a.trustedWorkspaces(), dir) || slices.Contains(a.recentWorkspaces(), dir)
}

func (a *App) trustedWorkspaces() []string {
	if a.persist == nil {
		return nil
	}
	raw, _ := a.persist.Setting(settingTrustedWorkspaces)
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func (a *App) trustWorkspace(dir string) {
	a.reviewMu.Lock()
	defer a.reviewMu.Unlock()
	if a.trusted == nil {
		a.trusted = map[string]bool{}
	}
	a.trusted[dir] = true
	if a.persist == nil {
		return
	}
	if all := a.trustedWorkspaces(); !slices.Contains(all, dir) {
		b, _ := json.Marshal(append(all, dir))
		_ = a.persist.SetSetting(settingTrustedWorkspaces, string(b))
	}
}

// admit says whether fs may open now. If not, it's queued for review and the
// window that asked is told; approving it opens it, in a new window if
// newWindow.
func (a *App) admit(ctx context.Context, fs *folderStore, newWindow bool) (bool, error) {
	if a.isTrusted(fs.dir) {
		return true, nil
	}
	state, err := fs.LoadCanvasState()
	if err != nil {
		return false, err
	}
	if !hasCards(state) {
		a.trustWorkspace(fs.dir) // nothing that could run
		a.approveSQL(fs.dir, state, false)
		return true, nil
	}
	a.reviewMu.Lock()
	a.reviewSeq++
	r := &workspaceReview{
		WorkspaceReview: WorkspaceReview{ID: strconv.Itoa(a.reviewSeq), Path: fs.dir, State: state},
		newWindow:       newWindow,
		digest:          sha256.Sum256([]byte(state)),
	}
	a.reviews = append(slices.DeleteFunc(a.reviews, func(o *workspaceReview) bool { return o.Path == fs.dir }), r)
	a.reviewMu.Unlock()

	if w := windowOf(ctx); w != nil {
		w.EmitEvent("workspace:review")
	} else {
		emitToCurrent("workspace:review")
	}
	return false, nil
}

func hasCards(state string) bool {
	var st workspace.State
	if state == "" || json.Unmarshal([]byte(state), &st) != nil {
		return false
	}
	return len(st.ExploreCode()) > 0 || slices.ContainsFunc(st.Canvases, func(c workspace.Canvas) bool { return len(c.Nodes) > 0 })
}

// TakeWorkspaceReview returns the next folder to review, or nil.
func (a *App) TakeWorkspaceReview() *WorkspaceReview {
	a.reviewMu.Lock()
	defer a.reviewMu.Unlock()
	for _, r := range a.reviews {
		if !r.taken {
			r.taken = true
			out := r.WorkspaceReview
			return &out
		}
	}
	return nil
}

func (a *App) removeReview(id string) *workspaceReview {
	a.reviewMu.Lock()
	defer a.reviewMu.Unlock()
	i := slices.IndexFunc(a.reviews, func(r *workspaceReview) bool { return r.ID == id })
	if i < 0 {
		return nil
	}
	r := a.reviews[i]
	a.reviews = slices.Delete(a.reviews, i, i+1)
	return r
}

// DismissWorkspaceReview leaves a reviewed folder unopened.
func (a *App) DismissWorkspaceReview(id string) { a.removeReview(id) }

// ApproveWorkspaceReview trusts a reviewed folder and opens it. The result
// has Kind "" when the calling window stays as it is: the folder opened in
// another window, or changed since the review and is up for review again.
func (a *App) ApproveWorkspaceReview(ctx context.Context, id string) (WorkspaceInfo, error) {
	r := a.removeReview(id)
	if r == nil {
		return WorkspaceInfo{}, nil
	}
	fs, err := openFolderStore(r.Path)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	state, err := fs.LoadCanvasState()
	if err != nil {
		return WorkspaceInfo{}, err
	}
	if sha256.Sum256([]byte(state)) != r.digest {
		// Up for review again, unless nothing is left that could run.
		if ok, err := a.admit(ctx, fs, r.newWindow); !ok || err != nil {
			return WorkspaceInfo{}, err
		}
	} else {
		a.trustWorkspace(fs.dir)
		a.approveSQL(fs.dir, state, false)
	}
	if focusWindowShowing(a, storeKey(fs)) {
		return WorkspaceInfo{}, nil
	}
	if r.newWindow {
		return WorkspaceInfo{}, a.openInNewWindow(fs)
	}
	if err := a.switchStore(ctx, fs); err != nil {
		return WorkspaceInfo{}, err
	}
	return infoOf(fs), nil
}
