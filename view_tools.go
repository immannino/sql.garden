package main

// The assistant's and MCP's tools for named views of a canvas. The frontend
// holds the views, so changes go to it as actions and reads come from the
// saved state.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"sql.garden/internal/workspace"
)

// Cards a view row can hold, matching MAX_IN_ROW in the frontend.
const maxViewRow = 4

type savedView struct {
	CanvasID, CanvasName string
	workspace.View
}

func (a *App) savedViews(ctx context.Context) []savedView {
	st := a.sess(ctx).store
	if st == nil {
		return nil
	}
	raw, err := st.LoadCanvasState()
	if err != nil || raw == "" {
		return nil
	}
	var state struct {
		Canvases []struct {
			ID    string           `json:"id"`
			Name  string           `json:"name"`
			Views []workspace.View `json:"views"`
		} `json:"canvases"`
	}
	if json.Unmarshal([]byte(raw), &state) != nil {
		return nil
	}
	var views []savedView
	for _, c := range state.Canvases {
		for _, v := range c.Views {
			views = append(views, savedView{c.ID, c.Name, v})
		}
	}
	return views
}

func (a *App) toolListViews(ctx context.Context, canvasID string) string {
	var sb strings.Builder
	for _, v := range a.savedViews(ctx) {
		if canvasID != "" && v.CanvasID != canvasID {
			continue
		}
		kind := v.Kind
		if kind == "" {
			kind = "document"
		}
		// Rows as add_view takes them.
		var rows [][]string
		for _, id := range v.Cards {
			if len(rows) > 0 && slices.Contains(v.Beside, id) {
				rows[len(rows)-1] = append(rows[len(rows)-1], id)
			} else {
				rows = append(rows, []string{id})
			}
		}
		b, _ := json.Marshal(rows)
		follows := ""
		if v.Follows != "" {
			follows = fmt.Sprintf(" follows_section=%q", v.Follows)
		}
		fmt.Fprintf(&sb, "%s name=%q canvas=%q%s rows=%s\n", kind, v.Name, v.CanvasID, follows, b)
	}
	if sb.Len() == 0 {
		return "No named views. Each canvas still has its own document of all its cards."
	}
	return sb.String()
}

func (a *App) toolAddView(ctx context.Context, input map[string]any, actions *[]CanvasAction) string {
	name, _ := input["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return "error: name is required"
	}
	kind, _ := input["kind"].(string)
	if kind == "" {
		kind = "document"
	}
	if kind != "document" && kind != "dashboard" {
		return `error: kind must be "document" or "dashboard"`
	}
	list, _ := input["rows"].([]any)
	known := a.canvasNodes(ctx)
	var rows [][]string
	var seen []string
	for _, r := range list {
		cells, ok := r.([]any)
		if !ok {
			return "error: rows must be a list of lists of card ids"
		}
		if len(cells) > maxViewRow {
			return fmt.Sprintf("error: a row takes up to %d cards", maxViewRow)
		}
		var row []string
		for _, c := range cells {
			id, ok := c.(string)
			if !ok || id == "" {
				return "error: rows must be a list of lists of card ids"
			}
			if slices.Contains(seen, id) {
				return fmt.Sprintf("error: card %q is listed twice", id)
			}
			if _, ok := known[id]; !ok {
				return fmt.Sprintf("error: no card with id %q; see list_canvas_nodes", id)
			}
			seen = append(seen, id)
			row = append(row, id)
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	canvasID, _ := input["canvas_id"].(string)
	if follows, _ := input["follows_section"].(string); follows != "" {
		if len(seen) > 0 {
			return "error: give rows or follows_section, not both"
		}
		if n, ok := known[follows]; !ok || n.Kind != "section" {
			return fmt.Sprintf("error: no section with id %q; see list_canvas_nodes", follows)
		}
		*actions = append(*actions, CanvasAction{Type: "add_view", Name: name, CanvasID: canvasID, Follows: follows, Dashboard: kind == "dashboard"})
		return fmt.Sprintf("Saved %s view %q, following section %q", kind, name, follows)
	}
	if len(seen) == 0 {
		return "error: rows needs at least one card id"
	}
	*actions = append(*actions, CanvasAction{Type: "add_view", Name: name, CanvasID: canvasID, Rows: rows, Dashboard: kind == "dashboard"})
	cards := "cards"
	if len(seen) == 1 {
		cards = "card"
	}
	return fmt.Sprintf("Saved %s view %q with %d %s", kind, name, len(seen), cards)
}

func (a *App) toolRemoveView(input map[string]any, actions *[]CanvasAction) string {
	name, _ := input["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return "error: name is required"
	}
	canvasID, _ := input["canvas_id"].(string)
	*actions = append(*actions, CanvasAction{Type: "remove_view", Name: name, CanvasID: canvasID})
	return fmt.Sprintf("Removing view %q; its cards stay on the canvas", name)
}
