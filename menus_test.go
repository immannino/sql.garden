package main

import "testing"

// The menu bar is built from frontend/src/lib/menus.json; a mistake there
// would only show at startup, so check the file here.
func TestMenuSpec(t *testing.T) {
	spec, err := loadMenuSpec()
	if err != nil {
		t.Fatalf("menus.json: %v", err)
	}
	if len(spec.Menus) == 0 {
		t.Fatal("menus.json has no menus")
	}
	ids := map[string]bool{}
	accels := map[string]string{}
	for _, md := range spec.Menus {
		if md.Role != "" {
			if _, ok := menuRoles[md.Role]; !ok {
				t.Errorf("menu %q: unknown role %q", md.Title, md.Role)
			}
			continue
		}
		for _, it := range md.Items {
			switch {
			case it.Sep:
			case it.Role != "":
				if _, ok := menuRoles[it.Role]; !ok {
					t.Errorf("%s: unknown role %q", md.Title, it.Role)
				}
			default:
				if it.ID == "" || it.Label == "" {
					t.Errorf("%s: item %+v needs an id and a label", md.Title, it)
				}
				if ids[it.ID] {
					t.Errorf("%s: id %q is used twice", md.Title, it.ID)
				}
				ids[it.ID] = true
				if it.Accel != "" {
					if other, dup := accels[it.Accel]; dup {
						t.Errorf("%s and %s share %s", other, it.ID, it.Accel)
					}
					accels[it.Accel] = it.ID
				}
			}
		}
	}
	// Items Go handles itself must exist, or their code is dead.
	for _, id := range []string{"install-cli", "new-window", "workspace-open-new-window", "template-open", "open-recent", "workspace-close"} {
		if !ids[id] {
			t.Errorf("menus.json lost %q, which menus.go handles", id)
		}
	}
}

func TestMenuDefsForExcludesInstallCLIOnNonMac(t *testing.T) {
	spec, err := loadMenuSpec()
	if err != nil {
		t.Fatal(err)
	}
	hasItem := func(defs []menuDef, title, id string) bool {
		for _, md := range defs {
			if title != "" && md.Title != title {
				continue
			}
			for _, it := range md.Items {
				if it.ID == id {
					return true
				}
			}
		}
		return false
	}
	macDefs := menuDefsFor(spec, true)
	if !hasItem(macDefs, "sql.garden", "install-cli") {
		t.Fatal("macOS menu should include install-cli")
	}
	otherDefs := menuDefsFor(spec, false)
	if hasItem(otherDefs, "", "install-cli") {
		t.Fatal("non-macOS menu must not include macOS-only install-cli")
	}
	if !hasItem(otherDefs, "File", "settings") {
		t.Fatal("non-macOS File menu should still include settings")
	}
}
