package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"sql.garden/internal/appstate"
	"sql.garden/internal/workspace"
)

// ── Environments ─────────────────────────────────────────────────────────────
//
// Named sets of variables (appstate), shared with sqlgarden env. The active
// one resolves the { env: NAME } references in a workspace's connections.yml.

// EnvironmentsInfo lists the environments and which one is active ("" for none).
type EnvironmentsInfo struct {
	Names  []string `json:"names"`
	Active string   `json:"active"`
}

func (a *App) ListEnvironments() (EnvironmentsInfo, error) {
	info := EnvironmentsInfo{Names: []string{}}
	if a.persist == nil {
		return info, nil
	}
	names, err := a.persist.Environments()
	if err != nil {
		return info, err
	}
	if names != nil {
		info.Names = names
	}
	info.Active, err = a.persist.ActiveEnvironment()
	return info, err
}

// SetActiveEnvironment makes an environment active ("" for none).
func (a *App) SetActiveEnvironment(name string) error {
	if a.persist == nil {
		return errors.New("settings aren't available")
	}
	return a.persist.SetActiveEnvironment(name)
}

func (a *App) CreateEnvironment(name string) error {
	if a.persist == nil {
		return errors.New("settings aren't available")
	}
	if ok, err := a.persist.HasEnvironment(name); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("%s already exists", name)
	}
	return a.persist.CreateEnvironment(name)
}

func (a *App) DeleteEnvironment(name string) error {
	if a.persist == nil {
		return errors.New("settings aren't available")
	}
	return a.persist.DeleteEnvironment(name)
}

// EnvironmentVariables lists an environment's variables. Secret values are
// never sent to the window: they come back empty.
func (a *App) EnvironmentVariables(name string) ([]appstate.Variable, error) {
	if a.persist == nil {
		return []appstate.Variable{}, nil
	}
	vars, err := a.persist.Variables(name, false)
	if vars == nil {
		vars = []appstate.Variable{}
	}
	return vars, err
}

// SetEnvironmentVariable sets one variable. The window never sees secret
// values, so saving a secret with an empty value keeps the stored one, and a
// secret can only be made plain by typing its value again.
func (a *App) SetEnvironmentVariable(env string, v appstate.Variable) error {
	if a.persist == nil {
		return errors.New("settings aren't available")
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Value == "" {
		if old, err := a.persist.Variable(env, v.Name); err == nil && old.Secret {
			if v.Secret {
				return nil
			}
			return fmt.Errorf("type the value of %s again to stop keeping it secret", v.Name)
		}
	}
	return a.persist.SetVariable(env, v)
}

func (a *App) UnsetEnvironmentVariable(env, name string) error {
	if a.persist == nil {
		return errors.New("settings aren't available")
	}
	return a.persist.UnsetVariable(env, name)
}

// ── Workspace connections (connections.yml) ──────────────────────────────────

// WorkspaceConnection is a connections.yml entry as the Connections panel
// shows it, before connecting: where it points and what it needs.
type WorkspaceConnection struct {
	Alias    string `json:"alias"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	ReadOnly bool   `json:"readOnly"`
	// Saved is true when one of the app's saved connections has this alias;
	// the panel lists it there instead.
	Saved     bool     `json:"saved"`
	Target    string   `json:"target"`
	Variables []string `json:"variables"`
	Missing   []string `json:"missing"`
	Error     string   `json:"error,omitempty"`
	// Fingerprint changes when the resolved connection string does (a new
	// environment, a changed password), so the window knows to reconnect.
	Fingerprint string `json:"fingerprint"`
}

// resolver resolves connections.yml references: the active environment,
// then the app's own process environment; keychain references only to the
// user's own saved connections.
func (a *App) resolver() workspace.Resolver {
	active := ""
	if a.persist != nil {
		active, _ = a.persist.ActiveEnvironment()
	}
	return workspace.Resolver{
		Env: func(name string) (string, bool) {
			if a.persist == nil {
				return "", false
			}
			return a.persist.Lookup(active, name)
		},
		Keychain: func(account string) (string, error) {
			id, ok := strings.CutPrefix(account, "connection:")
			if !ok || a.persist == nil {
				return "", errors.New("not a connection entry")
			}
			c, err := a.persist.GetConnection(id)
			return c.DSN, err
		},
	}
}

// resolveEntry resolves a connections.yml entry. A workspace can't name an SSH
// host; one referring to a saved connection goes the way that connection does.
func (a *App) resolveEntry(e workspace.ConnectionEntry) (workspace.Resolved, string, error) {
	r := a.resolver()
	var sshHost string
	lookup := r.Keychain
	r.Keychain = func(account string) (string, error) {
		dsn, err := lookup(account)
		if id, ok := strings.CutPrefix(account, "connection:"); ok && err == nil {
			c, err := a.persist.GetConnection(id)
			if err != nil {
				return "", err
			}
			sshHost = c.SSHHost
		}
		return dsn, err
	}
	res, err := e.Resolve(r)
	return res, sshHost, err
}

// workspaceEntries reads the connections.yml of the window's workspace.
func (a *App) workspaceEntries(ctx context.Context) ([]workspace.ConnectionEntry, error) {
	fs, ok := a.sess(ctx).store.(*folderStore)
	if !ok {
		return nil, nil
	}
	return workspace.ReadConnections(fs.dir)
}

// WorkspaceConnections lists the connections in the window's workspace
// folder (none for app storage), resolved against the active environment.
func (a *App) WorkspaceConnections(ctx context.Context) ([]WorkspaceConnection, error) {
	out := []WorkspaceConnection{}
	entries, err := a.workspaceEntries(ctx)
	if err != nil || len(entries) == 0 {
		return out, err
	}
	saved := map[string]bool{}
	if a.persist != nil {
		if conns, err := a.persist.ListConnections(); err == nil {
			for _, c := range conns {
				saved[workspace.Alias(c.Name)] = true
			}
		}
	}
	for _, e := range entries {
		wc := WorkspaceConnection{Alias: e.Alias, Name: e.Name, Type: e.Type, ReadOnly: e.ReadOnly, Saved: saved[workspace.Alias(e.Alias)],
			Variables: []string{}, Missing: []string{}}
		res, sshHost, err := a.resolveEntry(e)
		if err != nil {
			wc.Error = err.Error()
		} else {
			wc.Target = res.Target
			if res.DSN != "" {
				sum := sha256.Sum256([]byte(e.Type + "\x00" + strconv.FormatBool(e.ReadOnly) + "\x00" + sshHost + "\x00" + res.DSN))
				wc.Fingerprint = hex.EncodeToString(sum[:6])
			}
			if res.Variables != nil {
				wc.Variables = res.Variables
			}
			if res.Missing != nil {
				wc.Missing = res.Missing
			}
		}
		out = append(out, wc)
	}
	return out, nil
}

// ConnectWorkspaceConnection connects a connections.yml entry by alias,
// resolving its references now. Only the window calls this, when the user
// clicks Connect: a workspace can come from anyone, so it never connects on
// its own, and agents can't connect it over MCP.
func (a *App) ConnectWorkspaceConnection(ctx context.Context, alias string) (string, error) {
	entries, err := a.workspaceEntries(ctx)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.Alias != alias {
			continue
		}
		res, sshHost, err := a.resolveEntry(e)
		if err != nil {
			return "", err
		}
		if len(res.Missing) > 0 {
			return "", fmt.Errorf("set %s in the active environment first", strings.Join(res.Missing, ", "))
		}
		return a.connect(ctx, appstate.Connection{Name: e.Alias, Type: e.Type, DSN: res.DSN, ReadOnly: e.ReadOnly, SSHHost: sshHost})
	}
	return "", fmt.Errorf("%s isn't in this workspace's %s", alias, workspace.ConnectionsFile)
}

// DisconnectWorkspaceConnection detaches a connected connections.yml entry.
func (a *App) DisconnectWorkspaceConnection(ctx context.Context, alias, typ string) error {
	return a.DisconnectNamed(ctx, alias, typ)
}

// toolListWorkspaceConnections answers list_workspace_connections. Secrets
// never appear: targets have no passwords, and variables are named, not shown.
func (a *App) toolListWorkspaceConnections(ctx context.Context) string {
	if _, ok := a.sess(ctx).store.(*folderStore); !ok {
		return "This workspace is the app's own storage, not a folder, so it has no connections.yml. The app's saved connections are attached under their aliases; list_tables shows them."
	}
	conns, err := a.WorkspaceConnections(ctx)
	if err != nil {
		return "Error: " + err.Error()
	}
	active := "none"
	if a.persist != nil {
		if n, _ := a.persist.ActiveEnvironment(); n != "" {
			active = n
		}
	}
	if len(conns) == 0 {
		return "Environment: " + active + "\nThis workspace's " + workspace.ConnectionsFile + " lists no connections."
	}
	attached := map[string]bool{}
	if rows, err := a.sess(ctx).duck.QueryContext(a.ctx, `SELECT database_name FROM duckdb_databases()`); err == nil {
		for rows.Next() {
			var n string
			if rows.Scan(&n) == nil {
				attached[n] = true
			}
		}
		rows.Close()
	}
	s3Secrets := map[string]bool{}
	if rows, err := a.sess(ctx).duck.QueryContext(a.ctx, `SELECT name FROM duckdb_secrets()`); err == nil {
		for rows.Next() {
			var n string
			if rows.Scan(&n) == nil {
				s3Secrets[n] = true
			}
		}
		rows.Close()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Environment: %s\n", active)
	for _, c := range conns {
		fmt.Fprintf(&b, "- %s (%s", c.Alias, c.Type)
		if c.ReadOnly {
			b.WriteString(", read-only")
		}
		b.WriteString(")")
		if c.Target != "" {
			fmt.Fprintf(&b, " → %s", c.Target)
		}
		switch {
		case c.Error != "":
			fmt.Fprintf(&b, " — error: %s", c.Error)
		case len(c.Missing) > 0:
			fmt.Fprintf(&b, " — needs %s", strings.Join(c.Missing, ", "))
		case c.Saved:
			b.WriteString(" — also a saved connection")
		default:
			b.WriteString(" — ready")
		}
		if len(c.Variables) > 0 {
			fmt.Fprintf(&b, "; uses %s", strings.Join(c.Variables, ", "))
		}
		alias := workspace.Alias(c.Alias)
		isAttached := attached[alias]
		if strings.EqualFold(c.Type, "s3") {
			isAttached = s3Secrets["sqg_s3_"+alias]
		}
		if isAttached {
			b.WriteString(" [attached]")
		}
		b.WriteString("\n")
	}
	b.WriteString("The user connects these from the Connections panel (Connect), after which queries can use alias.schema.table. Missing variables are set in Settings → Environments or with sqlgarden env set.")
	return b.String()
}
