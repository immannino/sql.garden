package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"sql.garden/internal/workspace"
)

// someoneElses makes a workspace folder with one query.
func someoneElses(t *testing.T, query string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "theirs")
	writeQuery(t, dir, query)
	return dir
}

func writeQuery(t *testing.T, dir, query string) {
	t.Helper()
	err := workspace.Write(dir, workspace.State{
		Version: 2, ActiveCanvasID: "main",
		Canvases: []workspace.Canvas{{ID: "main", Name: "Main", Nodes: workspace.NodesFromActions(
			[]workspace.CanvasAction{{Type: "query", NodeID: "q1", Name: "q", SQL: query}})}},
	}, workspace.WriteOptions{Name: "theirs"})
	if err != nil {
		t.Fatal(err)
	}
}

func trustTestApp(t *testing.T) *App {
	t.Helper()
	s, err := newSession(appStore{})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: bg}
	a.setActive(s)
	t.Cleanup(func() { a.sess(bg).close() })
	return a
}

func TestUnknownWorkspaceWaitsForReview(t *testing.T) {
	a := trustTestApp(t)
	dir := someoneElses(t, "SELECT * FROM read_text('/etc/hosts')")

	info, err := a.OpenWorkspacePath(bg, dir)
	if err != nil || info.Kind != "" || storeKey(a.sess(bg).store) != "app" {
		t.Fatalf("opened without review: %+v, %v", info, err)
	}
	r := a.TakeWorkspaceReview()
	if r == nil || a.TakeWorkspaceReview() != nil {
		t.Fatal("want exactly one review")
	}
	var st workspace.State
	if err := json.Unmarshal([]byte(r.State), &st); err != nil || len(st.Canvases[0].Nodes) != 1 {
		t.Fatalf("review state %s: %v", r.State, err)
	}

	a.DismissWorkspaceReview(r.ID)
	if info, err := a.ApproveWorkspaceReview(bg, r.ID); err != nil || info.Kind != "" {
		t.Fatalf("approved a dismissed review: %+v, %v", info, err)
	}
	if info, _ := a.OpenWorkspacePath(bg, dir); info.Kind != "" {
		t.Fatal("dismissing trusted the folder")
	}

	r = a.TakeWorkspaceReview()
	info, err = a.ApproveWorkspaceReview(bg, r.ID)
	if err != nil || info.Kind != "folder" {
		t.Fatalf("approve: %+v, %v", info, err)
	}
	// Asked once: not again, even after the files change.
	if !a.isTrusted(info.Path) {
		t.Error("folder not remembered")
	}
}

func TestReviewAgainIfFilesChangedMeanwhile(t *testing.T) {
	a := trustTestApp(t)
	dir := someoneElses(t, "SELECT 1")
	a.OpenWorkspacePath(bg, dir) //nolint:errcheck
	r := a.TakeWorkspaceReview()

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	writeQuery(t, dir, "COPY (SELECT 1) TO '/tmp/x'")
	info, err := a.ApproveWorkspaceReview(bg, r.ID)
	if err != nil || info.Kind != "" || a.isTrusted(r.Path) {
		t.Fatalf("opened what wasn't reviewed: %+v, %v", info, err)
	}
	if next := a.TakeWorkspaceReview(); next == nil || next.State == r.State {
		t.Fatal("want a review of the new contents")
	}
}

func TestEmptyFolderNeedsNoReview(t *testing.T) {
	a := trustTestApp(t)
	info, err := a.OpenWorkspacePath(bg, t.TempDir())
	if err != nil || info.Kind != "folder" || a.TakeWorkspaceReview() != nil {
		t.Fatalf("%+v, %v", info, err)
	}
}

func TestApprovingAFolderEmptiedSinceReviewOpensIt(t *testing.T) {
	a := trustTestApp(t)
	dir := someoneElses(t, "SELECT 1")
	a.OpenWorkspacePath(bg, dir) //nolint:errcheck
	r := a.TakeWorkspaceReview()

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	empty := workspace.State{Version: 2, ActiveCanvasID: "main", Canvases: []workspace.Canvas{{ID: "main", Name: "Main"}}}
	if err := workspace.Write(dir, empty, workspace.WriteOptions{Name: "theirs"}); err != nil {
		t.Fatal(err)
	}
	info, err := a.ApproveWorkspaceReview(bg, r.ID)
	if err != nil || info.Kind == "" || !a.isTrusted(r.Path) {
		t.Fatalf("not opened: %+v, %v", info, err)
	}
}

