package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"sql.garden/internal/workspace"
)

// version is set at release build time (-ldflags "-X main.version=v1.2.3").
var version = "dev"

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // lint errors, or tests failed
	exitUsage  = 2
	exitBroken = 3 // the workspace couldn't be read at all
)

func main() {
	log.SetFlags(0) // appstate's warnings, without timestamps
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args and runs the command, returning the exit code. Commands
// report failure with cli.Exit(message, code); anything else is a usage error.
func run(args []string, stdout, stderr io.Writer) int {
	root := newRoot()
	root.Writer, root.ErrWriter = stdout, stderr
	err := root.Run(context.Background(), append([]string{"sqlgarden"}, args...))
	if err == nil {
		return exitOK
	}
	var ec cli.ExitCoder
	if errors.As(err, &ec) {
		if msg := ec.Error(); msg != "" {
			fmt.Fprintln(stderr, "sqlgarden:", msg)
		}
		return ec.ExitCode()
	}
	fmt.Fprintln(stderr, "sqlgarden:", err)
	return exitUsage
}

var workspaceFlag = &cli.StringFlag{
	Name:    "workspace",
	Aliases: []string{"w"},
	Usage:   "the workspace `folder` (default: the one containing the current folder)",
}

func newRoot() *cli.Command {
	lint := &cli.Command{
		Name:      "lint",
		Usage:     "Check a workspace for errors: file format, references, test settings, secrets",
		ArgsUsage: "[folder]",
		Action:    lintAction,
	}
	test := &cli.Command{
		Name:      "test",
		Usage:     "Run the workspace's test nodes; exits with 1 if any fail",
		ArgsUsage: "[folder]",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "canvas", Usage: "only run tests on this canvas `folder`"},
			&cli.BoolFlag{Name: "json", Usage: "print results as JSON"},
			&cli.StringFlag{Name: "on", Usage: "run server tests on this saved Postgres `connection`, read-only"},
			appDirFlag,
		},
		Action: testAction,
	}
	return &cli.Command{
		Name:                  "sqlgarden",
		Usage:                 "work with sql.garden workspaces from the command line",
		Version:               version,
		EnableShellCompletion: true,
		Suggest:               true,
		HideHelpCommand:       true,
		Flags:                 []cli.Flag{workspaceFlag},
		Action:                rootAction,
		ExitErrHandler:        func(context.Context, *cli.Command, error) {}, // run() reports errors
		Commands: []*cli.Command{
			{
				Name:      "init",
				Usage:     "Create a workspace in a folder (default: the current one)",
				ArgsUsage: "[folder]",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "name", Usage: "workspace `name` (default: the folder name)"},
					&cli.StringFlag{Name: "template", Aliases: []string{"t"}, Usage: "what to start with: " + templateNames, Value: "blank"},
					&cli.BoolFlag{Name: "open", Usage: "open it in sql.garden afterwards"},
					appFlag,
				},
				Action: initAction,
			},
			{
				Name:      "open",
				Usage:     "Open the workspace in sql.garden (starting the app if needed)",
				ArgsUsage: "[folder]",
				Flags:     []cli.Flag{appFlag},
				Action:    openAction,
			},
			newCommand(),
			runCommand(),
			test,
			lint,
			auditCommand(),
			templateCommand(),
			infoCommand(),
			lsCommand(),
			connectionCommand(),
			configCommand(),
			envCommand(),
			upgradeCommand(),
			{
				Name:      "import",
				Usage:     "Copy the desktop app's saved canvases and tables into a workspace",
				ArgsUsage: "<state.db> [folder]",
				Description: "state.db is in the app's data folder (on macOS: ~/Library/Application Support/sql.garden/state.db).\n" +
					"It is only read. Connections are written to connections.yml without secrets.",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "name", Usage: "workspace `name` (default: the folder name)"},
					&cli.BoolFlag{Name: "force", Usage: "write into a folder that is already a workspace"},
				},
				Action: importAction,
			},
			{
				Name:  "version",
				Usage: "Print the version and the workspace format it reads and writes",
				Action: func(_ context.Context, cmd *cli.Command) error {
					fmt.Fprintf(cmd.Root().Writer, "sqlgarden %s (workspace format %d)\n", version, workspace.FormatVersion)
					return nil
				},
			},
			// Earlier names, kept so existing scripts keep working.
			hiddenAlias("validate", lint),
			hiddenAlias("check", test),
		},
	}
}

// rootAction runs when no command matched: with no arguments it shows the
// help, otherwise the first argument is an unknown command.
func rootAction(_ context.Context, cmd *cli.Command) error {
	if cmd.NArg() == 0 {
		return cli.ShowRootCommandHelp(cmd)
	}
	name := cmd.Args().First()
	if s := suggest(cmd.Commands, name); s != "" {
		return exit(exitUsage, "unknown command %q. Did you mean %q?\nRun sqlgarden --help to see the commands.", name, s)
	}
	return exit(exitUsage, "unknown command %q\nRun sqlgarden --help to see the commands.", name)
}

// suggest returns the visible command closest to name, if it's close.
func suggest(cmds []*cli.Command, name string) string {
	best, bestD := "", 3 // at most two edits away
	for _, c := range cmds {
		if c.Hidden {
			continue
		}
		if d := editDistance(name, c.Name); d < bestD {
			best, bestD = c.Name, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func hiddenAlias(name string, of *cli.Command) *cli.Command {
	return &cli.Command{Name: name, Hidden: true, ArgsUsage: of.ArgsUsage, Usage: of.Usage, Flags: of.Flags, Action: of.Action}
}

// out and errw are the command's writers (the root's, set by run).
func out(cmd *cli.Command) io.Writer  { return cmd.Root().Writer }
func errw(cmd *cli.Command) io.Writer { return cmd.Root().ErrWriter }

// exit returns a cli.ExitCoder for code, with an optional message.
func exit(code int, format string, a ...any) error {
	if format == "" {
		return cli.Exit("", code)
	}
	return cli.Exit(fmt.Sprintf(format, a...), code)
}

// workspaceDir resolves which workspace a command acts on: the folder given
// as an argument, else --workspace, else the nearest folder at or above the
// current one that has a garden.yml (like git finds a repository).
func workspaceDir(cmd *cli.Command, arg string) (string, error) {
	if arg == "" {
		arg = cmd.String("workspace")
	}
	if arg != "" {
		return arg, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "garden.yml")); err == nil {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			return "", exit(exitUsage, "%s is not inside a workspace (no garden.yml here or above); pass a folder or -w, or run sqlgarden init", wd)
		}
	}
}

// oneArg returns the command's single optional positional argument.
func oneArg(cmd *cli.Command) (string, error) {
	switch cmd.NArg() {
	case 0:
		return "", nil
	case 1:
		return cmd.Args().First(), nil
	}
	return "", exit(exitUsage, "%s takes at most one folder; got %d arguments", cmd.Name, cmd.NArg())
}
