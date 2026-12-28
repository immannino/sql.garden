package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"sql.garden/internal/workspace"
)

// Trusting a folder covers the SQL seen in it. When a folder's files bring SQL
// that the user has neither approved nor saved from the app (a git pull, say),
// the window shows it before anything runs.

const settingApprovedSQL = "workspace_sql:" // + the folder

type approvedSQL struct {
	Keys   []string `json:"keys"`
	Always bool     `json:"always,omitempty"` // the user asked not to be asked
}

var errSQLUnderReview = errors.New("not saved: this folder's new SQL is waiting for review")

// codeKeys identifies each piece of code in a node: what runs, where, and how
// often. Moving, renaming or resizing a card changes none of them.
func codeKeys(n workspace.Node) []string {
	var keys []string
	add := func(field string, code any) {
		s, _ := code.(string)
		if s == "" {
			return
		}
		b, _ := json.Marshal([]any{n["kind"], field, s, n["connection"], n["mode"], n["targetTable"], n["interval"]})
		sum := sha256.Sum256(b)
		keys = append(keys, hex.EncodeToString(sum[:12]))
	}
	// A query card's timer. Added only when set, so cards without one keep the
	// keys already approved.
	if every, _ := n["refreshInterval"].(float64); every > 0 {
		add("timer", fmt.Sprint(every, " ", n["sql"], n["connection"]))
	}
	for _, f := range []string{"sql", "url", "sourceSql"} {
		add(f, n[f])
	}
	checks, _ := n["checks"].([]any)
	for _, c := range checks {
		if check, ok := c.(map[string]any); ok {
			add("referenceSql", check["referenceSql"])
			add("expression", check["expression"])
		}
	}
	casts, _ := n["columnCasts"].(map[string]any)
	for _, column := range slices.Sorted(maps.Keys(casts)) {
		if cast, ok := casts[column].(map[string]any); ok {
			add("cast "+column, fmt.Sprint(cast["type"], " ", cast["expr"]))
		}
	}
	return keys
}

func stateNodes(state string) []workspace.Node {
	var st workspace.State
	if state == "" || json.Unmarshal([]byte(state), &st) != nil {
		return nil
	}
	var nodes []workspace.Node
	for _, c := range st.Canvases {
		nodes = append(nodes, c.Nodes...)
	}
	return append(nodes, st.ExploreCode()...)
}

func (a *App) approved(dir string) (approvedSQL, bool) {
	var out approvedSQL
	raw, err := a.persist.Setting(settingApprovedSQL + dir)
	if err != nil || raw == "" || json.Unmarshal([]byte(raw), &out) != nil {
		return approvedSQL{}, false
	}
	return out, true
}

// approveSQL adds the state's code to what's approved for dir.
func (a *App) approveSQL(dir, state string, always bool) {
	if a.persist == nil {
		return
	}
	a.reviewMu.Lock()
	defer a.reviewMu.Unlock()
	cur, existed := a.approved(dir)
	keys := slices.Clone(cur.Keys)
	for _, n := range stateNodes(state) {
		keys = append(keys, codeKeys(n)...)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	if existed && !always && slices.Equal(keys, cur.Keys) {
		return // nothing new: the app saves often
	}
	b, _ := json.Marshal(approvedSQL{Keys: keys, Always: cur.Always || always})
	_ = a.persist.SetSetting(settingApprovedSQL+dir, string(b))
}

// UnapprovedSQL returns, as a JSON array, the cards of a just-loaded canvas
// state that bring SQL the user hasn't seen, or "" when there's none. While
// there is some, the folder isn't saved to.
func (a *App) UnapprovedSQL(ctx context.Context, state string) string {
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok || a.persist == nil {
		return ""
	}
	seen, existed := a.approved(fs.dir)
	// A folder trusted before this was recorded starts from what it has now.
	if !existed || seen.Always {
		if !existed {
			a.approveSQL(fs.dir, state, false)
		}
		fs.held.Store(false)
		return ""
	}
	var changed []workspace.Node
	for _, n := range stateNodes(state) {
		if slices.ContainsFunc(codeKeys(n), func(k string) bool { return !slices.Contains(seen.Keys, k) }) {
			changed = append(changed, n)
		}
	}
	fs.held.Store(len(changed) > 0)
	if len(changed) == 0 {
		return ""
	}
	b, _ := json.Marshal(changed)
	return string(b)
}

// ApproveSQL records that the user looked at the state's SQL and wants it run.
// With always, this folder isn't reviewed again.
func (a *App) ApproveSQL(ctx context.Context, state string, always bool) {
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok {
		return
	}
	a.approveSQL(fs.dir, state, always)
	fs.held.Store(false)
}
