package main

import (
	"fmt"
	"slices"
	"strings"
)

// maxExploreCards is how many cards one Explore tab takes, as in templates.
const maxExploreCards = 24

// toolAddExploreTab asks the window to show cards in an Explore tab. The tabs
// live in the window, and cards just added may not be saved yet, so the ids
// aren't looked up here.
func toolAddExploreTab(input map[string]any, actions *[]CanvasAction) string {
	name, _ := input["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return "error: name is required"
	}
	list, _ := input["rows"].([]any)
	var rows [][]string
	var seen []string
	for _, r := range list {
		cells, ok := r.([]any)
		if !ok {
			return "error: rows must be a list of lists of card ids"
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
			seen = append(seen, id)
			row = append(row, id)
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	if len(seen) == 0 {
		return "error: rows needs at least one card id"
	}
	if len(seen) > maxExploreCards {
		return fmt.Sprintf("error: an Explore tab takes up to %d cards", maxExploreCards)
	}
	dashboard, _ := input["dashboard"].(bool)
	*actions = append(*actions, CanvasAction{Type: "add_explore_tab", Name: name, Rows: rows, Dashboard: dashboard})
	cards := "cards"
	if len(seen) == 1 {
		cards = "card"
	}
	return fmt.Sprintf("Added Explore tab %q with %d %s", name, len(seen), cards)
}
