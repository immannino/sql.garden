package template

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

const maxViews = 20

var viewKeys = structJSONKeys(reflect.TypeOf(workspace.View{}))

// parseViews reads canvas.json's named views, which may only list cards the
// canvas already has. A view holds no code: card ids and how they're laid out.
func parseViews(raw json.RawMessage, tables []sampledata.Table, nodes []workspace.CanvasAction) ([]workspace.View, []Problem) {
	var probs []Problem
	add := func(format string, a ...any) {
		probs = append(probs, Problem{File: "canvas.json", Message: fmt.Sprintf(format, a...)})
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		add("views must be an array")
		return nil, probs
	}
	if len(items) > maxViews {
		add("views has %d entries; the limit is %d", len(items), maxViews)
	}
	cards := map[string]bool{}
	for _, t := range tables {
		cards[t.NodeID] = true
	}
	for _, n := range nodes {
		cards[n.NodeID] = true
	}
	delete(cards, "")
	sections := map[string]bool{}
	for _, n := range nodes {
		if n.Type == "section" {
			sections[n.NodeID] = true
		}
	}

	var views []workspace.View
	ids := map[string]bool{}
	for i, item := range items {
		prefix := fmt.Sprintf("views[%d]", i)
		obj, err := decodeJSONObject(item)
		if err != nil {
			add("%s: must be a JSON object", prefix)
			continue
		}
		probs = append(probs, checkUnknownKeys("canvas.json", prefix, obj, viewKeys)...)
		var v workspace.View
		if err := json.Unmarshal(item, &v); err != nil {
			add("%s: %v", prefix, err)
			continue
		}
		switch {
		case v.ID == "":
			add("%s: id is required", prefix)
		case ids[v.ID]:
			add("%s: duplicate id %q", prefix, v.ID)
		}
		ids[v.ID] = true
		if strings.TrimSpace(v.Name) == "" {
			add("%s: name is required", prefix)
		}
		if v.Kind != "" && v.Kind != "dashboard" {
			add("%s: kind must be \"dashboard\" or left out", prefix)
		}
		if len(v.Cards) == 0 {
			add("%s: cards needs at least one node", prefix)
		}
		for _, id := range v.Cards {
			if !cards[id] {
				add("%s: %q isn't the nodeId of a card", prefix, id)
			}
		}
		if v.Follows != "" && !sections[v.Follows] {
			add("%s: follows %q, which isn't the nodeId of a section", prefix, v.Follows)
		}
		for _, id := range v.Beside {
			if !slices.Contains(v.Cards, id) {
				add("%s: beside lists %q, which isn't in cards", prefix, id)
			}
		}
		for id, show := range v.Show {
			if show != "result" && show != "sql" {
				add("%s: show for %q must be \"result\" or \"sql\"", prefix, id)
			}
		}
		for id, width := range v.Widths {
			if width < 3 || width > 12 {
				add("%s: width for %q must be 3 to 12", prefix, id)
			}
		}
		if v.Every != 0 && v.Every != 30 && v.Every != 60 && v.Every != 300 {
			add("%s: every must be 30, 60 or 300", prefix)
		}
		views = append(views, v)
	}
	return views, probs
}

// exportViews keeps the parts of each view that refer to exported cards, and
// leaves out a view with none of its cards exported.
func exportViews(views []workspace.View, exported map[string]bool) ([]workspace.View, []string) {
	var (
		out     []workspace.View
		omitted []string
	)
	for _, v := range views {
		kept := map[string]bool{}
		var cards, beside []string
		for _, id := range v.Cards {
			if exported[id] {
				kept[id] = true
				cards = append(cards, id)
			}
		}
		if len(cards) == 0 {
			omitted = append(omitted, fmt.Sprintf("View %q (none of its cards are exported)", v.Name))
			continue
		}
		for _, id := range v.Beside {
			if kept[id] {
				beside = append(beside, id)
			}
		}
		show := map[string]string{}
		for id, s := range v.Show {
			if kept[id] {
				show[id] = s
			}
		}
		widths := map[string]int{}
		for id, w := range v.Widths {
			if kept[id] {
				widths[id] = w
			}
		}
		v.Cards, v.Beside, v.Show, v.Widths = cards, beside, show, widths
		if !exported[v.Follows] {
			v.Follows = ""
		}
		out = append(out, v)
	}
	if len(out) > maxViews {
		omitted = append(omitted, fmt.Sprintf("%d view(s) beyond the %d-view limit", len(out)-maxViews, maxViews))
		out = out[:maxViews]
	}
	return out, omitted
}
