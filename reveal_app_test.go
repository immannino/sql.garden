package main

import (
	"path/filepath"
	"testing"
)

func TestRevealTargetIsAFileInTheFolder(t *testing.T) {
	dir := filepath.Join("some", "Thing.app")
	for name, c := range map[string]struct {
		st   store
		want string
	}{
		"workspace": {&folderStore{dir: dir}, filepath.Join(dir, "garden.yml")},
		"template":  {&templateStore{dir: dir}, filepath.Join(dir, "template.json")},
	} {
		if got, err := revealTarget(c.st); err != nil || got != c.want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := revealTarget(nil); err == nil {
		t.Error("a window without a folder has nothing to show")
	}
}
