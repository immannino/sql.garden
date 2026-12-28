package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/urfave/cli/v3"
)

// bundleID is the macOS app's bundle identifier.
const bundleID = "com.wails.sql-garden"

// launcher starts a program and returns without waiting for it to exit
// (macOS `open` itself returns once the app has the folder). Tests replace it.
var launcher = func(name string, args ...string) error {
	c := exec.Command(name, args...)
	if runtime.GOOS == "darwin" {
		out, err := c.CombinedOutput()
		if err != nil {
			if msg := strings.TrimSpace(string(out)); msg != "" {
				return fmt.Errorf("%s", msg)
			}
			return err
		}
		return nil
	}
	return c.Start()
}

var appFlag = &cli.StringFlag{
	Name:    "app",
	Usage:   "the sql.garden app to open it with (an .app on macOS, the program elsewhere)",
	Sources: cli.EnvVars("SQLGARDEN_APP"),
}

func openAction(_ context.Context, cmd *cli.Command) error {
	arg, err := oneArg(cmd)
	if err != nil {
		return err
	}
	dir, err := workspaceDir(cmd, arg)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "garden.yml")); err != nil {
		return exit(exitUsage, "%s is not a workspace; create one with sqlgarden init", dir)
	}
	return openInApp(cmd, dir)
}

// openInApp asks the desktop app to open dir: it opens in a window, or the
// window already showing it comes to the front. The app starts if needed.
func openInApp(cmd *cli.Command, dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	app := cmd.String("app")
	if app == "" && runtime.GOOS == "darwin" {
		// The CLI that comes with the app opens that app.
		if self, err := os.Executable(); err == nil {
			if real, err := filepath.EvalSymlinks(self); err == nil {
				app = enclosingApp(real)
			}
		}
	}
	name, args, err := appCommand(runtime.GOOS, app, abs)
	if err != nil {
		return exit(exitUsage, "%v", err)
	}
	if err := launcher(name, args...); err != nil {
		return exit(exitFailed, "opening sql.garden: %v", err)
	}
	fmt.Fprintf(out(cmd), "opened %s in sql.garden\n", abs)
	return nil
}

// appCommand is the command that hands dir to the app on goos.
func appCommand(goos, app, dir string) (string, []string, error) {
	if goos == "darwin" {
		if app != "" {
			return "open", []string{"-a", app, dir}, nil
		}
		return "open", []string{"-b", bundleID, dir}, nil
	}
	if app == "" {
		app = findApp(goos)
	}
	if app == "" {
		if goos == "windows" {
			return "", nil, errors.New("can't find sql.garden.exe; pass --app <path> or set SQLGARDEN_APP")
		}
		return "", nil, errors.New("the sql.garden desktop app isn't available for this platform; pass --app <path> if you have a build")
	}
	return app, []string{dir}, nil
}

// findApp looks for the desktop app: next to this program, then on PATH.
func findApp(goos string) string {
	name := "sql.garden"
	if goos == "windows" {
		name += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(self), name); fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if goos == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			if p := filepath.Join(local, "Programs", "sql.garden", name); fileExists(p) {
				return p
			}
		}
	}
	return ""
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
