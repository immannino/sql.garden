package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// revealTarget is the file to select when showing a workspace's folder. A file
// inside it, never the folder itself: asking macOS to open a folder named like
// an app would run it.
func revealTarget(st store) (string, error) {
	switch s := st.(type) {
	case *folderStore:
		return filepath.Join(s.dir, "garden.yml"), nil
	case *templateStore:
		return filepath.Join(s.dir, "template.json"), nil
	}
	return "", errors.New("this window has no folder")
}

// RevealWorkspace shows this window's workspace or template folder in the
// system's file manager.
func (a *App) RevealWorkspace(ctx context.Context) error {
	path, err := revealTarget(a.sess(ctx).store)
	if err != nil {
		return err
	}
	return application.Get().Env.OpenFileManager(path, true)
}
