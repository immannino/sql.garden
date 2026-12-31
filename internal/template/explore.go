package template

import (
	"encoding/json"
	"fmt"
	"strings"

	"sql.garden/internal/workspace"
)

const (
	maxExploreTabs  = 8
	maxExplorePanes = 24
)

// explorePaneKinds are the cards a tab's pane can show.
var explorePaneKinds = map[string]bool{"query": true, "chart": true, "markdown": true, "test": true, "exercise": true, "data": true}

// parseExplore reads canvas.json's explore tabs, which may only show cards the
// canvas already has.
func parseExplore(raw json.RawMessage, nodes []workspace.CanvasAction) ([]workspace.ExploreLayout, []Problem) {
	var probs []Problem
	add := func(format string, a ...any) {
		probs = append(probs, Problem{File: "canvas.json", Message: fmt.Sprintf(format, a...)})
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		add("explore must be an array")
		return nil, probs
	}
	if len(items) > maxExploreTabs {
		add("explore has %d tabs; the limit is %d", len(items), maxExploreTabs)
	}
	cards := map[string]bool{}
	for _, n := range nodes {
		if explorePaneKinds[n.Type] {
			cards[n.NodeID] = true
		}
	}
	var tabs []workspace.ExploreLayout
	for i, item := range items {
		prefix := fmt.Sprintf("explore[%d]", i)
		obj, err := decodeJSONObject(item)
		if err != nil {
			add("%s: must be a JSON object", prefix)
			continue
		}
		probs = append(probs, checkUnknownKeys("canvas.json", prefix, obj, map[string]bool{"name": true, "dashboard": true, "rows": true})...)
		var tab workspace.ExploreLayout
		if err := json.Unmarshal(item, &tab); err != nil {
			add("%s: %v", prefix, err)
			continue
		}
		if strings.TrimSpace(tab.Name) == "" {
			add("%s: name is required", prefix)
		}
		panes := 0
		for _, row := range tab.Rows {
			if len(row) == 0 {
				add("%s: a row is empty", prefix)
			}
			for _, id := range row {
				panes++
				if !cards[id] {
					add("%s: %q isn't the nodeId of a card a tab can show", prefix, id)
				}
			}
		}
		if panes == 0 {
			add("%s: rows needs at least one node", prefix)
		}
		if panes > maxExplorePanes {
			add("%s has %d panes; the limit is %d", prefix, panes, maxExplorePanes)
		}
		tabs = append(tabs, tab)
	}
	return tabs, probs
}
