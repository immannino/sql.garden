package main

import (
	"testing"
	"time"
)

func TestEveryMCPToolTakesWorkspace(t *testing.T) {
	for _, tool := range mcpToolDefs {
		name := tool["name"].(string)
		props, _ := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
		_, has := props["workspace"]
		if name == "list_workspaces" && has {
			t.Errorf("list_workspaces shouldn't take workspace")
		}
		if name != "list_workspaces" && !has {
			t.Errorf("%s has no workspace parameter", name)
		}
	}
}

func TestCanvasActionsGoToTheTargetWindow(t *testing.T) {
	ms := &mcpServer{}
	subs := map[string]chan CanvasAction{}
	for _, w := range []string{"window-1", "window-2", ""} {
		ch := make(chan CanvasAction, 4)
		subs[w] = ch
		ms.subs.Store(w+"-sub", canvasSub{ch: ch, window: w})
	}
	got := func(w string) int {
		n := 0
		for {
			select {
			case <-subs[w]:
				n++
			case <-time.After(10 * time.Millisecond):
				return n
			}
		}
	}

	ms.pushCanvas(CanvasAction{Type: "fit_view"}, "window-2")
	if got("window-1") != 0 || got("window-2") != 1 || got("") != 1 {
		t.Fatal("a targeted action should reach only its window (and unnamed subscribers)")
	}
	ms.pushCanvas(CanvasAction{Type: "fit_view"}, "")
	if got("window-1") != 1 || got("window-2") != 1 {
		t.Fatal("an untargeted action should reach every window")
	}
}

func TestMCPWorkspaceArgument(t *testing.T) {
	a := &App{}
	a.bindWindow(1, "window-1", &session{store: appStore{}})
	ms := &mcpServer{app: a}
	if out := ms.callTool("list_canvases", map[string]any{"workspace": "missing"}); out[:6] != "Error:" {
		t.Fatalf("unknown workspace: %q", out)
	}
	if out := ms.callTool("get_workspace", map[string]any{"workspace": "app"}); out[:13] != "Storage: app " {
		t.Fatalf("get_workspace on app: %q", out)
	}
}
