package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// menusJSON describes the menu bar. The frontend reads the same file for its
// keyboard shortcuts, the web sandbox's menu bar and the Help panel.
//
//go:embed frontend/src/lib/menus.json
var menusJSON []byte

type menuSpec struct {
	Menus []menuDef `json:"menus"`
}

type menuDef struct {
	Title string        `json:"title"`
	Mac   bool          `json:"mac"`
	Role  string        `json:"role"`
	Items []menuItemDef `json:"items"`
}

type menuItemDef struct {
	Sep   bool   `json:"-"`
	ID    string `json:"id"`
	Label string `json:"label"`
	Accel string `json:"accel"`
	Role  string `json:"role"`
	URL   string `json:"url"`
}

// UnmarshalJSON reads "-" as a separator.
func (d *menuItemDef) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if s != "-" {
			return fmt.Errorf("menu item %q: only \"-\" may be a string", s)
		}
		d.Sep = true
		return nil
	}
	type plain menuItemDef
	return json.Unmarshal(b, (*plain)(d))
}

// menuRoles are the platform's own items that menus.json may name.
var menuRoles = map[string]application.Role{
	"about":       application.About,
	"services":    application.ServicesMenu,
	"hide":        application.Hide,
	"hide-others": application.HideOthers,
	"unhide":      application.UnHide,
	"quit":        application.Quit,
	"cut":         application.Cut,
	"copy":        application.Copy,
	"paste":       application.Paste,
	"select-all":  application.SelectAll,
	"window":      application.WindowMenu,
}

func loadMenuSpec() (menuSpec, error) {
	var s menuSpec
	err := json.Unmarshal(menusJSON, &s)
	return s, err
}

func (a *App) buildMenu() *application.Menu {
	m := application.NewMenu()
	spec, err := loadMenuSpec()
	if err != nil {
		// menus_test.go keeps this from shipping; fall back to the bare roles.
		m.AddRole(application.EditMenu)
		m.AddRole(application.WindowMenu)
		return m
	}
	mac := runtime.GOOS == "darwin"
	var appItems []menuItemDef // the macOS app menu's own items, elsewhere put at the end of File
	for _, md := range spec.Menus {
		if md.Mac && !mac {
			for _, it := range md.Items {
				if it.ID != "" {
					appItems = append(appItems, it)
				}
			}
			continue
		}
		if md.Role != "" {
			m.AddRole(menuRoles[md.Role])
			continue
		}
		sub := m.AddSubmenu(md.Title)
		items := md.Items
		if md.Title == "File" && len(appItems) > 0 {
			items = append(append(items, menuItemDef{Sep: true}), appItems...)
		}
		for _, it := range items {
			a.addMenuItem(sub, it)
		}
	}
	return m
}

func (a *App) addMenuItem(menu *application.Menu, it menuItemDef) {
	switch {
	case it.Sep:
		menu.AddSeparator()
	case it.Role != "":
		menu.AddRole(menuRoles[it.Role])
	case it.ID == "open-recent":
		recent := menu.AddSubmenu(it.Label)
		recents := a.ListRecentWorkspaces()
		for _, r := range recents {
			path := r.Path
			recent.Add(r.Name + " — " + tildePath(path)).
				SetEnabled(r.Exists).
				OnClick(func(*application.Context) { emitToCurrent("menu:workspace-open-recent", path) })
		}
		if len(recents) == 0 {
			recent.Add("No Recent Workspaces").SetEnabled(false)
		}
	default:
		item := menu.Add(it.Label)
		if it.Accel != "" {
			item.SetAccelerator(it.Accel)
		}
		item.OnClick(a.menuAction(it))
		if it.ID == "workspace-close" {
			item.SetEnabled(a.activeFolder() != "")
		}
	}
}

// menuAction is what clicking an item does: Go-only items run here, links
// open in the browser, and everything else goes to the window as menu:<id>.
func (a *App) menuAction(it menuItemDef) func(*application.Context) {
	switch {
	case it.URL != "":
		url := it.URL
		return func(*application.Context) {
			if app := application.Get(); app != nil {
				_ = app.Browser.OpenURL(url)
			}
		}
	case it.ID == "install-cli":
		return func(*application.Context) { go a.menuInstallCLI() }
	case it.ID == "new-window":
		return func(*application.Context) { go a.menuNewWindow() }
	case it.ID == "workspace-open-new-window":
		return func(*application.Context) { go a.menuOpenFolderInNewWindow() }
	case it.ID == "template-open":
		return func(*application.Context) { go a.menuOpenTemplate() }
	}
	return emit("menu:" + it.ID)
}
