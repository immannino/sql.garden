package main

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"sql.garden/internal/appstate"
)

// ── env ──────────────────────────────────────────────────────────────────────
//
// Environments are named sets of variables kept by the desktop app. The
// active one resolves the { env: NAME } references in a workspace's
// connections.yml; values that aren't in it come from the process environment.

func envCommand() *cli.Command {
	envArg := func(cmd *cli.Command, usage string) (string, error) {
		if cmd.NArg() < 1 {
			return "", exit(exitUsage, "usage: %s", usage)
		}
		name := cmd.Args().First()
		if err := appstate.ValidEnvironmentName(name); err != nil {
			return "", exit(exitUsage, "%v", err)
		}
		return name, nil
	}
	notFound := func(err error) error {
		if errors.Is(err, appstate.ErrNoEnvironment) || errors.Is(err, appstate.ErrNoVariable) {
			return exit(exitUsage, "%v (see sqlgarden env list)", err)
		}
		return err
	}
	return &cli.Command{
		Name:    "env",
		Aliases: []string{"environment", "environments"},
		Usage:   "Manage environments: named sets of variables, such as dev and prod, for workspace connections",
		Description: "A workspace's connections.yml refers to secrets and other per-machine values as { env: NAME }.\n" +
			"The active environment supplies those values; anything it doesn't set comes from the process environment.\n" +
			"Secret values go to the OS credential store and are never printed. A running app picks changes up within a second.",
		Flags: []cli.Flag{appDirFlag},
		Commands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List environments (* marks the active one)",
				Flags:   []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print as JSON"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					return withState(cmd, func(db *appstate.DB) error {
						names, err := db.Environments()
						if err != nil {
							return err
						}
						active, err := db.ActiveEnvironment()
						if err != nil {
							return err
						}
						type row struct {
							Name      string `json:"name"`
							Active    bool   `json:"active"`
							Variables int    `json:"variables"`
						}
						rows := make([]row, 0, len(names))
						for _, n := range names {
							vars, err := db.Variables(n, false)
							if err != nil {
								return err
							}
							rows = append(rows, row{n, n == active, len(vars)})
						}
						if cmd.Bool("json") {
							return printJSON(cmd, rows)
						}
						if len(rows) == 0 {
							fmt.Fprintln(out(cmd), "no environments; add a variable with: sqlgarden env set <environment> <NAME> <value>")
							return nil
						}
						tw := tabwriter.NewWriter(out(cmd), 0, 0, 2, ' ', 0)
						fmt.Fprintln(tw, "  NAME\tVARIABLES")
						for _, r := range rows {
							mark := " "
							if r.Active {
								mark = "*"
							}
							fmt.Fprintf(tw, "%s %s\t%d\n", mark, r.Name, r.Variables)
						}
						return tw.Flush()
					})
				},
			},
			{
				Name:      "show",
				Usage:     "Show an environment's variables (default: the active one); secrets show as (secret)",
				ArgsUsage: "[environment]",
				Flags:     []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print as JSON"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 {
						return exit(exitUsage, "usage: sqlgarden env show [environment]")
					}
					return withState(cmd, func(db *appstate.DB) error {
						name := cmd.Args().First()
						if name == "" {
							active, err := db.ActiveEnvironment()
							if err != nil {
								return err
							}
							if active == "" {
								return exit(exitUsage, "no environment is active; name one, or pick one with sqlgarden env use <environment>")
							}
							name = active
						}
						vars, err := db.Variables(name, false)
						if err != nil {
							return notFound(err)
						}
						if cmd.Bool("json") {
							return printJSON(cmd, map[string]any{"name": name, "variables": vars})
						}
						if len(vars) == 0 {
							fmt.Fprintf(out(cmd), "%s has no variables\n", name)
							return nil
						}
						tw := tabwriter.NewWriter(out(cmd), 0, 0, 2, ' ', 0)
						for _, v := range vars {
							val := v.Value
							if v.Secret {
								val = "(secret)"
							}
							fmt.Fprintf(tw, "%s\t%s\n", v.Name, val)
						}
						return tw.Flush()
					})
				},
			},
			{
				Name:      "use",
				Usage:     "Make an environment the active one (--none for none)",
				ArgsUsage: "<environment>",
				Flags:     []cli.Flag{&cli.BoolFlag{Name: "none", Usage: "make no environment active"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 || (cmd.Bool("none") && cmd.NArg() > 0) {
						return exit(exitUsage, "usage: sqlgarden env use <environment> (or --none)")
					}
					if cmd.Bool("none") {
						return withState(cmd, func(db *appstate.DB) error {
							if err := db.SetActiveEnvironment(""); err != nil {
								return err
							}
							fmt.Fprintln(out(cmd), "no environment is active")
							return nil
						})
					}
					name, err := envArg(cmd, "sqlgarden env use <environment> (or --none)")
					if err != nil {
						return err
					}
					return withState(cmd, func(db *appstate.DB) error {
						if err := db.SetActiveEnvironment(name); err != nil {
							return notFound(err)
						}
						fmt.Fprintf(out(cmd), "%s is now the active environment\n", name)
						return nil
					})
				},
			},
			{
				Name:      "create",
				Usage:     "Add an empty environment (set also creates one)",
				ArgsUsage: "<environment>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 {
						return exit(exitUsage, "usage: sqlgarden env create <environment>")
					}
					name, err := envArg(cmd, "sqlgarden env create <environment>")
					if err != nil {
						return err
					}
					return withState(cmd, func(db *appstate.DB) error {
						if ok, err := db.HasEnvironment(name); err != nil {
							return err
						} else if ok {
							return exit(exitUsage, "%s already exists", name)
						}
						if err := db.CreateEnvironment(name); err != nil {
							return err
						}
						fmt.Fprintf(out(cmd), "created %s\n", name)
						return nil
					})
				},
			},
			{
				Name:      "set",
				Usage:     "Set a variable in an environment, creating the environment if needed",
				ArgsUsage: "<environment> <NAME> [value]",
				Description: "Names that look like secrets (…PASSWORD, …TOKEN, …KEY, …SECRET, …DSN) are stored as secrets, and so is\n" +
					"anything set with --secret. A secret's value never goes on the command line: give it with --from-env VAR\n" +
					"or --stdin, or type it at the prompt.",
				Flags: append([]cli.Flag{
					&cli.BoolFlag{Name: "secret", Usage: "store the value as a secret, whatever its name"},
				}, secretFlags("value")...),
				Action: func(_ context.Context, cmd *cli.Command) error {
					const usage = "sqlgarden env set <environment> <NAME> <value>"
					env, err := envArg(cmd, usage)
					if err != nil {
						return err
					}
					if cmd.NArg() < 2 {
						return exit(exitUsage, "usage: %s", usage)
					}
					name := cmd.Args().Get(1)
					if err := appstate.ValidVariableName(name); err != nil {
						return exit(exitUsage, "%v", err)
					}
					secret := cmd.Bool("secret") || appstate.LooksSecret(name)
					fromFlags := cmd.String("from-env") != "" || cmd.Bool("stdin")
					var value string
					switch {
					case cmd.NArg() > 3:
						return exit(exitUsage, "usage: %s (quote a value with spaces)", usage)
					case cmd.NArg() == 3 && secret:
						return exit(exitUsage, "%s is a secret: pass it with --from-env VAR or --stdin, or type it at the prompt", name)
					case cmd.NArg() == 3 && fromFlags:
						return exit(exitUsage, "give the value as an argument or with --from-env / --stdin, not both")
					case cmd.NArg() == 3:
						value = cmd.Args().Get(2)
					default:
						v, ok, err := readSecret(cmd, name)
						if err != nil {
							return err
						}
						if !ok {
							return exit(exitUsage, "pass %s's value with --from-env VAR or --stdin (there's no terminal to prompt on)", name)
						}
						value = v
					}
					return withState(cmd, func(db *appstate.DB) error {
						if err := db.SetVariable(env, appstate.Variable{Name: name, Value: value, Secret: secret}); err != nil {
							return err
						}
						shown := value
						if secret {
							shown = "(secret)"
						}
						fmt.Fprintf(out(cmd), "%s: %s = %s\n", env, name, shown)
						return nil
					})
				},
			},
			{
				Name:      "unset",
				Usage:     "Remove a variable from an environment (and its stored secret)",
				ArgsUsage: "<environment> <NAME>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					env, err := envArg(cmd, "sqlgarden env unset <environment> <NAME>")
					if err != nil {
						return err
					}
					if cmd.NArg() != 2 {
						return exit(exitUsage, "usage: sqlgarden env unset <environment> <NAME>")
					}
					name := cmd.Args().Get(1)
					return withState(cmd, func(db *appstate.DB) error {
						if err := db.UnsetVariable(env, name); err != nil {
							return notFound(err)
						}
						fmt.Fprintf(out(cmd), "%s: removed %s\n", env, name)
						return nil
					})
				},
			},
			{
				Name:      "rm",
				Aliases:   []string{"remove"},
				Usage:     "Remove an environment, its variables and their stored secrets",
				ArgsUsage: "<environment>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 {
						return exit(exitUsage, "usage: sqlgarden env rm <environment>")
					}
					name, err := envArg(cmd, "sqlgarden env rm <environment>")
					if err != nil {
						return err
					}
					return withState(cmd, func(db *appstate.DB) error {
						if err := db.DeleteEnvironment(name); err != nil {
							return notFound(err)
						}
						fmt.Fprintf(out(cmd), "removed %s\n", name)
						return nil
					})
				},
			},
		},
	}
}
