package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The macOS app ships the sqlgarden CLI next to its own executable
// (sql.garden.app/Contents/MacOS/sqlgarden). Install Command Line Tool links
// it into a folder on the default PATH, so the CLI updates with the app.

// A var so a test build can point it elsewhere with -ldflags -X.
var cliLinkPath = "/usr/local/bin/sqlgarden"

var (
	errNeedsAdmin = errors.New("needs administrator rights")
	// errOtherCLI means something else is already at the link path: a file,
	// or a link to another copy (a download, or Homebrew's).
	errOtherCLI = errors.New("another sqlgarden is installed there")
)

// bundledCLI returns the path of the CLI inside the app bundle that exe (the
// app's own executable, links resolved) belongs to.
func bundledCLI(exe string) (string, error) {
	if !strings.Contains(exe, ".app/Contents/MacOS/") {
		return "", errors.New("sql.garden isn't running from an app bundle")
	}
	// Gatekeeper runs quarantined apps from a random read-only copy; a link
	// to it would break as soon as the app quits.
	if strings.Contains(exe, "/AppTranslocation/") {
		return "", errors.New("move sql.garden to your Applications folder, open it from there, and try again")
	}
	if strings.HasPrefix(exe, "/Volumes/") {
		return "", errors.New("copy sql.garden to your Applications folder, open it from there, and try again")
	}
	cli := filepath.Join(filepath.Dir(exe), "sqlgarden")
	if st, err := os.Stat(cli); err != nil || st.IsDir() {
		return "", errors.New("this copy of sql.garden doesn't include the command-line tool; download it from the release page instead")
	}
	return cli, nil
}

// linkCLI makes link a symlink to target. It leaves an existing link to target
// alone, and replaces something else only when replace is set.
func linkCLI(target, link string, replace bool) error {
	if fi, err := os.Lstat(link); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			if cur, err := os.Readlink(link); err == nil && cur == target {
				return nil
			}
		}
		if !replace {
			return errOtherCLI
		}
		if err := os.Remove(link); err != nil {
			return permissionAware(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return permissionAware(err)
	}
	return permissionAware(os.Symlink(target, link))
}

func permissionAware(err error) error {
	if err != nil && errors.Is(err, os.ErrPermission) {
		return errNeedsAdmin
	}
	return err
}

// linkCLIAsAdmin does what linkCLI does through macOS's administrator
// password prompt. The paths go in as arguments, never into the script.
// It returns errCanceled if the user cancels the prompt.
var errCanceled = errors.New("canceled")

func linkCLIAsAdmin(target, link string) error {
	script := []string{
		"on run argv",
		`do shell script "mkdir -p " & quoted form of item 3 of argv & " && ln -sfn " & quoted form of item 1 of argv & " " & quoted form of item 2 of argv with administrator privileges`,
		"end run",
	}
	args := []string{}
	for _, l := range script {
		args = append(args, "-e", l)
	}
	args = append(args, target, link, filepath.Dir(link))
	out, err := exec.Command("/usr/bin/osascript", args...).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "-128") { // User canceled.
			return errCanceled
		}
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// describeExisting says what's at path, for the replace question.
func describeExisting(path string) string {
	if dest, err := os.Readlink(path); err == nil {
		if strings.Contains(dest, "/Cellar/") || strings.Contains(dest, "/Caskroom/") {
			return "Homebrew's sqlgarden (" + dest + ")"
		}
		return "a link to " + dest
	}
	return "a copy of sqlgarden"
}

// menuInstallCLI runs Install Command Line Tool: link, or ask before
// replacing another copy, or ask macOS for an administrator password.
func (a *App) menuInstallCLI() {
	dialogs := application.Get().Dialog
	fail := func(msg string) {
		dialogs.Error().SetTitle("Couldn't install the command-line tool").SetMessage(msg).Show()
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fail(err.Error())
		return
	}
	cli, err := bundledCLI(exe)
	if err != nil {
		fail(err.Error())
		return
	}

	install := func(replace bool) {
		err := linkCLI(cli, cliLinkPath, replace)
		if errors.Is(err, errNeedsAdmin) {
			err = linkCLIAsAdmin(cli, cliLinkPath)
		}
		switch {
		case errors.Is(err, errCanceled):
			return
		case err != nil:
			fail(err.Error())
			return
		}
		dialogs.Info().SetTitle("Command-line tool installed").
			SetMessage("sqlgarden is installed at " + cliLinkPath + " and updates with the app.\n\nOpen a new terminal window and run sqlgarden to get started.").
			Show()
	}

	err = linkCLI(cli, cliLinkPath, false)
	switch {
	case err == nil:
		install(false) // already linked, or just linked: say so
	case errors.Is(err, errOtherCLI):
		q := dialogs.Question().SetTitle("Replace the existing sqlgarden?").
			SetMessage(cliLinkPath + " is " + describeExisting(cliLinkPath) + ". Replace it with the one that comes with sql.garden?")
		replace := q.AddButton("Replace")
		replace.OnClick(func() { go install(true) })
		cancel := q.AddButton("Cancel")
		q.SetDefaultButton(replace).SetCancelButton(cancel).Show()
	case errors.Is(err, errNeedsAdmin):
		install(false)
	default:
		fail(err.Error())
	}
}
