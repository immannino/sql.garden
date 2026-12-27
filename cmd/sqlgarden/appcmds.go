package main

// connection and config: the desktop app's own saved connections and
// settings (state.db, with secrets in the OS credential store), for scripting
// from a terminal. A running app picks changes up within a second.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

var appDirFlag = &cli.StringFlag{
	Name:    "app-dir",
	Usage:   "the app's data `folder` (default: sql.garden's folder in your user config directory)",
	Sources: cli.EnvVars("SQLGARDEN_APP_DIR"),
}

// openState opens the app's state.db. Tests replace it to use an in-memory
// credential store.
var openState = func(dir string) (*appstate.DB, error) {
	if dir == "" {
		return appstate.OpenDefault()
	}
	return appstate.Open(dir, appstate.NewOSKeyring())
}

func withState(cmd *cli.Command, f func(*appstate.DB) error) error {
	db, err := openState(cmd.String("app-dir"))
	if err != nil {
		return exit(exitBroken, "opening sql.garden's settings: %v", err)
	}
	defer db.Close()
	err = f(db)
	// A command reports its own exit status. Anything else is the database
	// failing, which mustn't read as a mistake in the command line.
	var coded cli.ExitCoder
	if err != nil && !errors.As(err, &coded) {
		return exit(exitFailed, "%v", err)
	}
	return err
}

// ── secrets from the terminal ────────────────────────────────────────────────

// stdin and isTerminal are replaced in tests.
var (
	stdin      io.Reader = os.Stdin
	isTerminal           = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	readHidden           = func() (string, error) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		return string(b), err
	}
)

// secretFlags are the ways to pass a secret. A secret is never a plain
// argument, so it stays out of shell history and the process list.
func secretFlags(what string) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "from-env", Usage: "read the " + what + " from this environment `variable`"},
		&cli.BoolFlag{Name: "stdin", Usage: "read the " + what + " from standard input"},
	}
}

// readSecret gets a secret from --from-env, --stdin, or a hidden prompt.
// ok is false when none of them applies (no flag and not a terminal).
func readSecret(cmd *cli.Command, prompt string) (string, bool, error) {
	if name := cmd.String("from-env"); name != "" {
		v, set := os.LookupEnv(name)
		if !set {
			return "", false, exit(exitUsage, "$%s isn't set", name)
		}
		return v, true, nil
	}
	if cmd.Bool("stdin") {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", false, exit(exitFailed, "reading standard input: %v", err)
		}
		return strings.TrimRight(string(b), "\r\n"), true, nil
	}
	if !isTerminal() {
		return "", false, nil
	}
	fmt.Fprint(os.Stderr, prompt+": ")
	v, err := readHidden()
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", false, exit(exitFailed, "reading %s: %v", strings.ToLower(prompt), err)
	}
	return v, true, nil
}

// ── connection ───────────────────────────────────────────────────────────────

var connectionTypes = []string{"postgres", "mysql", "sqlite", "duckdb", "s3"}

// fileTypes take a file path, which isn't secret.
func fileType(t string) bool { return t == "sqlite" || t == "duckdb" }

func connectionCommand() *cli.Command {
	s3Flags := []cli.Flag{
		&cli.StringFlag{Name: "bucket", Usage: "S3 bucket"},
		&cli.StringFlag{Name: "prefix", Usage: "S3 key prefix"},
		&cli.StringFlag{Name: "region", Usage: "S3 region (default us-east-1)"},
		&cli.StringFlag{Name: "endpoint", Usage: "S3-compatible endpoint (blank for AWS)"},
		&cli.StringFlag{Name: "key-id-env", Usage: "S3 access key id from this environment `variable` (default: the AWS credential chain)"},
		&cli.StringFlag{Name: "secret-env", Usage: "S3 secret access key from this environment `variable`"},
	}
	dsnFlags := append([]cli.Flag{
		&cli.StringFlag{Name: "path", Usage: "the database `file` (sqlite and duckdb)"},
	}, secretFlags("connection string")...)

	return &cli.Command{
		Name:    "connection",
		Aliases: []string{"connections", "conn"},
		Usage:   "List, add, change or remove the desktop app's saved connections",
		Description: "Connection strings go to the OS credential store, as when you add them in the app.\n" +
			"Pass one with --from-env VAR or --stdin, or type it at the prompt; never as an argument.\n" +
			"A running app picks changes up within a second.",
		Flags: []cli.Flag{appDirFlag},
		Commands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "List saved connections (connection strings shown without passwords)",
				Flags:   []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print as JSON"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					return withState(cmd, func(db *appstate.DB) error {
						conns, err := db.ListConnections()
						if err != nil {
							return exit(exitBroken, "%v", err)
						}
						type row struct {
							ID       string `json:"id"`
							Name     string `json:"name"`
							Alias    string `json:"alias"`
							Type     string `json:"type"`
							ReadOnly bool   `json:"readOnly"`
							Target   string `json:"target"`
							SSHHost  string `json:"sshHost,omitempty"`
						}
						rows := []row{}
						for _, c := range conns {
							rows = append(rows, row{c.ID, c.Name, workspace.Alias(c.Name), c.Type, c.ReadOnly, redact(c), c.SSHHost})
						}
						if cmd.Bool("json") {
							return printJSON(cmd, rows)
						}
						if len(rows) == 0 {
							fmt.Fprintln(out(cmd), "no saved connections; add one with sqlgarden connection add")
							return nil
						}
						tw := tabwriter.NewWriter(out(cmd), 0, 0, 2, ' ', 0)
						fmt.Fprintln(tw, "NAME\tALIAS\tTYPE\tACCESS\tTARGET")
						for _, r := range rows {
							access := "read-write"
							if r.ReadOnly {
								access = "read-only"
							}
							target := r.Target
							if r.SSHHost != "" {
								target += " (via " + r.SSHHost + ")"
							}
							fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.Name, r.Alias, r.Type, access, target)
						}
						return tw.Flush()
					})
				},
			},
			{
				Name:      "add",
				Usage:     "Save a connection",
				ArgsUsage: "<name>",
				Flags: append(append([]cli.Flag{
					&cli.StringFlag{Name: "type", Aliases: []string{"t"}, Usage: strings.Join(connectionTypes, ", "), Required: true},
					&cli.BoolFlag{Name: "read-write", Usage: "allow writes (connections are read-only by default)"},
					&cli.StringFlag{Name: "ssh-host", Usage: "reach a Postgres server through this SSH `host` (from ~/.ssh/config, or user@host)"},
				}, dsnFlags...), s3Flags...),
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() != 1 {
						return exit(exitUsage, "usage: sqlgarden connection add <name> --type <type>")
					}
					name := cmd.Args().First()
					typ := strings.ToLower(cmd.String("type"))
					if !slices.Contains(connectionTypes, typ) {
						return exit(exitUsage, "--type must be one of %s", strings.Join(connectionTypes, ", "))
					}
					return withState(cmd, func(db *appstate.DB) error {
						conns, err := db.ListConnections()
						if err != nil {
							return exit(exitBroken, "%v", err)
						}
						if err := checkNameFree(conns, name, ""); err != nil {
							return err
						}
						dsn, err := connectionTarget(cmd, typ, "")
						if err != nil {
							return err
						}
						c, err := db.SaveConnection(appstate.Connection{
							ID: workspace.NewID("conn"), Name: name, Type: typ, DSN: dsn, ReadOnly: !cmd.Bool("read-write"),
							SSHHost: cmd.String("ssh-host"),
						})
						if err != nil {
							return exit(exitFailed, "%v", err)
						}
						fmt.Fprintf(out(cmd), "saved %s (alias %s); query it as %s.<schema>.<table>\n", c.Name, workspace.Alias(c.Name), workspace.Alias(c.Name))
						return nil
					})
				},
			},
			{
				Name:      "set",
				Usage:     "Change a saved connection: rename it, change its access, or replace its connection string",
				ArgsUsage: "<name|alias|id>",
				Flags: append(append([]cli.Flag{
					&cli.StringFlag{Name: "rename", Usage: "new `name`"},
					&cli.BoolFlag{Name: "read-only", Usage: "make it read-only"},
					&cli.BoolFlag{Name: "read-write", Usage: "allow writes"},
					&cli.StringFlag{Name: "ssh-host", Usage: "reach a Postgres server through this SSH `host` (from ~/.ssh/config, or user@host); \"\" for none"},
					&cli.BoolFlag{Name: "dsn", Usage: "replace the connection string (prompted, or from --from-env / --stdin)"},
				}, dsnFlags...), s3Flags...),
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() != 1 {
						return exit(exitUsage, "usage: sqlgarden connection set <name> [options]")
					}
					if cmd.Bool("read-only") && cmd.Bool("read-write") {
						return exit(exitUsage, "pass --read-only or --read-write, not both")
					}
					return withState(cmd, func(db *appstate.DB) error {
						c, conns, err := findConnection(db, cmd.Args().First())
						if err != nil {
							return err
						}
						changed := false
						if n := cmd.String("rename"); n != "" {
							if err := checkNameFree(conns, n, c.ID); err != nil {
								return err
							}
							c.Name, changed = n, true
						}
						if cmd.Bool("read-only") || cmd.Bool("read-write") {
							c.ReadOnly, changed = cmd.Bool("read-only"), true
						}
						if cmd.IsSet("ssh-host") {
							c.SSHHost, changed = cmd.String("ssh-host"), true
						}
						if wantsNewTarget(cmd) {
							// New S3 flags are merged into the stored settings.
							if strings.EqualFold(c.Type, "s3") && db.DSNUnreadable(c.ID) {
								return exit(exitFailed, "couldn't read %s from the credential store, so it was left as it is", c.Name)
							}
							dsn, err := connectionTarget(cmd, strings.ToLower(c.Type), c.DSN)
							if err != nil {
								return err
							}
							c.DSN, changed = dsn, true
						}
						if !changed {
							return exit(exitUsage, "nothing to change; see sqlgarden connection set --help")
						}
						if _, err := db.SaveConnection(c); err != nil {
							return exit(exitFailed, "%v", err)
						}
						fmt.Fprintf(out(cmd), "updated %s\n", c.Name)
						return nil
					})
				},
			},
			{
				Name:      "rm",
				Aliases:   []string{"remove"},
				Usage:     "Remove a saved connection and its stored connection string",
				ArgsUsage: "<name|alias|id>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() != 1 {
						return exit(exitUsage, "usage: sqlgarden connection rm <name>")
					}
					return withState(cmd, func(db *appstate.DB) error {
						c, _, err := findConnection(db, cmd.Args().First())
						if err != nil {
							return err
						}
						if err := db.DeleteConnection(c.ID); err != nil {
							return exit(exitFailed, "%v", err)
						}
						fmt.Fprintf(out(cmd), "removed %s\n", c.Name)
						return nil
					})
				},
			},
		},
	}
}

func wantsNewTarget(cmd *cli.Command) bool {
	for _, f := range []string{"dsn", "path", "from-env", "stdin", "bucket", "prefix", "region", "endpoint", "key-id-env", "secret-env"} {
		if cmd.IsSet(f) {
			return true
		}
	}
	return false
}

// connectionTarget builds the stored connection string from the flags. prev
// is the current one (for set), so S3 settings not mentioned are kept.
func connectionTarget(cmd *cli.Command, typ, prev string) (string, error) {
	switch {
	case typ == "s3":
		cfg := map[string]string{}
		if prev != "" {
			_ = json.Unmarshal([]byte(prev), &cfg)
		}
		for _, f := range []string{"bucket", "prefix", "region", "endpoint"} {
			if cmd.IsSet(f) {
				cfg[f] = cmd.String(f)
			}
		}
		for flag, field := range map[string]string{"key-id-env": "key", "secret-env": "secret"} {
			if name := cmd.String(flag); name != "" {
				v, set := os.LookupEnv(name)
				if !set {
					return "", exit(exitUsage, "$%s isn't set", name)
				}
				cfg[field] = v
			}
		}
		if cfg["bucket"] == "" {
			return "", exit(exitUsage, "an S3 connection needs --bucket")
		}
		if (cfg["key"] == "") != (cfg["secret"] == "") {
			return "", exit(exitUsage, "pass both --key-id-env and --secret-env, or neither (to use the AWS credential chain)")
		}
		b, _ := json.Marshal(cfg)
		return string(b), nil

	case fileType(typ):
		if p := cmd.String("path"); p != "" {
			return p, nil
		}
		return "", exit(exitUsage, "a %s connection needs --path <file>", typ)

	default:
		if cmd.IsSet("path") {
			return "", exit(exitUsage, "--path is for sqlite and duckdb; pass a %s connection string with --from-env, --stdin or at the prompt", typ)
		}
		v, ok, err := readSecret(cmd, "Connection string")
		if err != nil {
			return "", err
		}
		if !ok {
			return "", exit(exitUsage, "pass the connection string with --from-env VAR or --stdin (there's no terminal to prompt on)")
		}
		if v == "" {
			return "", exit(exitUsage, "the connection string is empty")
		}
		return v, nil
	}
}

// findConnection finds a connection by id, name or alias (ignoring case).
func findConnection(db *appstate.DB, ref string) (appstate.Connection, []appstate.Connection, error) {
	conns, err := db.ListConnections()
	if err != nil {
		return appstate.Connection{}, nil, exit(exitBroken, "%v", err)
	}
	for _, c := range conns {
		if c.ID == ref {
			return c, conns, nil
		}
	}
	var hits []appstate.Connection
	for _, c := range conns {
		if strings.EqualFold(c.Name, ref) || workspace.Alias(c.Name) == strings.ToLower(ref) {
			hits = append(hits, c)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], conns, nil
	case 0:
		return appstate.Connection{}, nil, exit(exitUsage, "no saved connection %q (see sqlgarden connection list)", ref)
	}
	return appstate.Connection{}, nil, exit(exitUsage, "%d connections match %q; use its id (sqlgarden connection list --json)", len(hits), ref)
}

// checkNameFree refuses a name whose alias another connection already has:
// queries refer to connections by alias.
func checkNameFree(conns []appstate.Connection, name, self string) error {
	if strings.TrimSpace(name) == "" {
		return exit(exitUsage, "a connection needs a name")
	}
	alias := workspace.Alias(name)
	for _, c := range conns {
		if c.ID != self && workspace.Alias(c.Name) == alias {
			return exit(exitUsage, "%q would have the alias %s, which %q already uses", name, alias, c.Name)
		}
	}
	return nil
}

// redact describes where a connection points without its secrets.
func redact(c appstate.Connection) string {
	switch t := strings.ToLower(c.Type); {
	case c.DSN == "":
		return "(not readable)"
	case t == "s3":
		var cfg map[string]string
		_ = json.Unmarshal([]byte(c.DSN), &cfg)
		s := "s3://" + cfg["bucket"] + "/" + cfg["prefix"]
		if cfg["endpoint"] != "" {
			s += " at " + cfg["endpoint"]
		}
		return s
	case fileType(t):
		return c.DSN
	}
	if u, err := url.Parse(c.DSN); err == nil && u.Scheme != "" && u.Host != "" {
		if u.User != nil {
			u.User = url.User(u.User.Username())
		}
		u.RawQuery = ""
		return u.String()
	}
	// key=value form (host=… password=…): keep only the harmless keys.
	var keep []string
	for _, kv := range strings.Fields(c.DSN) {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToLower(k) {
		case "host", "port", "dbname", "database", "user", "db":
			keep = append(keep, kv)
		}
	}
	if len(keep) == 0 {
		return "(hidden)"
	}
	return strings.Join(keep, " ")
}

// ── config ───────────────────────────────────────────────────────────────────

type configKey struct {
	setting, field string
	kind           string // string | bool | secret
	choices        []string
	usage          string
}

var configKeys = map[string]configKey{
	"theme":       {appstate.AppSettingsKey, "theme", "string", []string{"system", "light", "dark"}, "the app's colour theme"},
	"ai.enabled":  {appstate.AISettingsKey, "enabled", "bool", nil, "turn the assistant on or off"},
	"ai.provider": {appstate.AISettingsKey, "provider", "string", []string{"anthropic", "openai"}, "the assistant's model provider"},
	"ai.model":    {appstate.AISettingsKey, "model", "string", nil, "the assistant's model"},
	"ai.api_key":  {appstate.AISettingsKey, "apiKey", "secret", nil, "the provider's API key"},
	"ai.prompt":   {appstate.AISettingsKey, "userPrompt", "string", nil, "extra instructions for the assistant"},
	"s3.key_id":   {appstate.S3CredentialsKey, "key", "secret", nil, "default S3 access key id"},
	"s3.secret":   {appstate.S3CredentialsKey, "secret", "secret", nil, "default S3 secret access key"},
	"s3.region":   {appstate.S3CredentialsKey, "region", "string", nil, "default S3 region"},
	"s3.endpoint": {appstate.S3CredentialsKey, "endpoint", "string", nil, "default S3-compatible endpoint"},
}

// defaults for settings never saved, as the app shows them.
var configDefaults = map[string]map[string]any{
	appstate.AppSettingsKey:   {"theme": "system"},
	appstate.AISettingsKey:    {"enabled": false, "provider": "anthropic", "apiKey": "", "model": "claude-sonnet-4-6", "userPrompt": ""},
	appstate.S3CredentialsKey: {"key": "", "secret": "", "region": "", "endpoint": ""},
}

func configKeyNames() []string {
	names := make([]string, 0, len(configKeys))
	for k := range configKeys {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

func lookupKey(name string) (configKey, error) {
	k, ok := configKeys[name]
	if !ok {
		return k, exit(exitUsage, "unknown setting %q; settings: %s", name, strings.Join(configKeyNames(), ", "))
	}
	return k, nil
}

func loadSetting(db *appstate.DB, key string) (map[string]any, error) {
	m := map[string]any{}
	for k, v := range configDefaults[key] {
		m[k] = v
	}
	raw, err := db.SecretSetting(key)
	if err != nil {
		return nil, exit(exitBroken, "%v", err)
	}
	if raw != "" {
		var saved map[string]any
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			return nil, exit(exitBroken, "setting %s isn't valid JSON: %v", key, err)
		}
		for k, v := range saved {
			m[k] = v
		}
	}
	return m, nil
}

func saveSettingMap(db *appstate.DB, key string, m map[string]any) error {
	b, _ := json.Marshal(m)
	if err := db.SetSecretSetting(key, string(b)); err != nil {
		return exit(exitFailed, "%v", err)
	}
	return nil
}

// shown is how get and list print a value; secrets are never printed.
func shown(k configKey, v any) string {
	if k.kind == "secret" {
		if s, _ := v.(string); s != "" {
			return "(set)"
		}
		return "(not set)"
	}
	switch x := v.(type) {
	case bool:
		return strconv.FormatBool(x)
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func configCommand() *cli.Command {
	keyHelp := &strings.Builder{}
	for _, n := range configKeyNames() {
		k := configKeys[n]
		extra := ""
		if len(k.choices) > 0 {
			extra = " (" + strings.Join(k.choices, ", ") + ")"
		}
		if k.kind == "secret" {
			extra = " (secret: prompted, or --from-env / --stdin)"
		}
		fmt.Fprintf(keyHelp, "  %-12s %s%s\n", n, k.usage, extra)
	}
	keyArg := func(cmd *cli.Command, usage string) (configKey, string, error) {
		if cmd.NArg() < 1 {
			return configKey{}, "", exit(exitUsage, "usage: %s", usage)
		}
		k, err := lookupKey(cmd.Args().First())
		return k, cmd.Args().First(), err
	}
	return &cli.Command{
		Name:        "config",
		Usage:       "Read and change the desktop app's settings",
		Description: "Settings:\n" + keyHelp.String() + "\nSecrets go to the OS credential store and are never printed. A running app picks changes up within a second.",
		Flags:       []cli.Flag{appDirFlag},
		Commands: []*cli.Command{
			{
				Name:  "list",
				Usage: "Show every setting",
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "print as JSON"}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					return withState(cmd, func(db *appstate.DB) error {
						vals := map[string]string{}
						cache := map[string]map[string]any{}
						for _, n := range configKeyNames() {
							k := configKeys[n]
							if cache[k.setting] == nil {
								m, err := loadSetting(db, k.setting)
								if err != nil {
									return err
								}
								cache[k.setting] = m
							}
							vals[n] = shown(k, cache[k.setting][k.field])
						}
						if cmd.Bool("json") {
							return printJSON(cmd, vals)
						}
						tw := tabwriter.NewWriter(out(cmd), 0, 0, 2, ' ', 0)
						for _, n := range configKeyNames() {
							fmt.Fprintf(tw, "%s\t%s\n", n, vals[n])
						}
						return tw.Flush()
					})
				},
			},
			{
				Name:      "get",
				Usage:     "Print one setting (secrets print as (set) or (not set))",
				ArgsUsage: "<setting>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 {
						return exit(exitUsage, "usage: sqlgarden config get <setting>")
					}
					k, _, err := keyArg(cmd, "sqlgarden config get <setting>")
					if err != nil {
						return err
					}
					return withState(cmd, func(db *appstate.DB) error {
						m, err := loadSetting(db, k.setting)
						if err != nil {
							return err
						}
						fmt.Fprintln(out(cmd), shown(k, m[k.field]))
						return nil
					})
				},
			},
			{
				Name:      "set",
				Usage:     "Change a setting",
				ArgsUsage: "<setting> [value]",
				Flags:     secretFlags("value"),
				Action: func(_ context.Context, cmd *cli.Command) error {
					k, name, err := keyArg(cmd, "sqlgarden config set <setting> <value>")
					if err != nil {
						return err
					}
					var val any
					if k.kind == "secret" {
						if cmd.NArg() > 1 {
							return exit(exitUsage, "%s is a secret: pass it with --from-env VAR or --stdin, or type it at the prompt", name)
						}
						v, ok, err := readSecret(cmd, name)
						if err != nil {
							return err
						}
						if !ok {
							return exit(exitUsage, "pass %s with --from-env VAR or --stdin (there's no terminal to prompt on)", name)
						}
						val = v
					} else {
						fromFlags := cmd.String("from-env") != "" || cmd.Bool("stdin")
						var s string
						switch {
						case cmd.NArg() == 2 && fromFlags:
							return exit(exitUsage, "give the value as an argument or with --from-env / --stdin, not both")
						case cmd.NArg() == 1 && fromFlags:
							v, ok, err := readSecret(cmd, name)
							if err != nil {
								return err
							}
							if !ok {
								return exit(exitUsage, "usage: sqlgarden config set %s <value>", name)
							}
							s = v
						case cmd.NArg() == 2:
							s = cmd.Args().Get(1)
						default:
							return exit(exitUsage, "usage: sqlgarden config set %s <value>", name)
						}
						switch {
						case k.kind == "bool":
							b, err := strconv.ParseBool(s)
							if err != nil {
								return exit(exitUsage, "%s is true or false", name)
							}
							val = b
						case len(k.choices) > 0 && !slices.Contains(k.choices, s):
							return exit(exitUsage, "%s must be one of %s", name, strings.Join(k.choices, ", "))
						default:
							val = s
						}
					}
					return withState(cmd, func(db *appstate.DB) error {
						m, err := loadSetting(db, k.setting)
						if err != nil {
							return err
						}
						m[k.field] = val
						if err := saveSettingMap(db, k.setting, m); err != nil {
							return err
						}
						fmt.Fprintf(out(cmd), "%s = %s\n", name, shown(k, val))
						return nil
					})
				},
			},
			{
				Name:      "unset",
				Usage:     "Put a setting back to its default (removes a stored secret)",
				ArgsUsage: "<setting>",
				Action: func(_ context.Context, cmd *cli.Command) error {
					if cmd.NArg() > 1 {
						return exit(exitUsage, "usage: sqlgarden config unset <setting>")
					}
					k, name, err := keyArg(cmd, "sqlgarden config unset <setting>")
					if err != nil {
						return err
					}
					return withState(cmd, func(db *appstate.DB) error {
						if db.SettingUnreadable(k.setting, k.field) {
							return exit(exitFailed, "couldn't reach the credential store, so %s wasn't removed", name)
						}
						m, err := loadSetting(db, k.setting)
						if err != nil {
							return err
						}
						m[k.field] = configDefaults[k.setting][k.field]
						if err := saveSettingMap(db, k.setting, m); err != nil {
							return err
						}
						fmt.Fprintf(out(cmd), "%s = %s\n", name, shown(k, m[k.field]))
						return nil
					})
				},
			},
		},
	}
}

func printJSON(cmd *cli.Command, v any) error {
	enc := json.NewEncoder(out(cmd))
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
