# sqlgarden env

Manage named variable environments (such as `dev` and `prod`) used by workspace connections.

## Usage

```
sqlgarden env list [--json]
sqlgarden env show  [environment] [--json]
sqlgarden env use   <environment> | --none
sqlgarden env set   <environment> <NAME> <value>
sqlgarden env set   <environment> <NAME> [--secret] [--from-env <variable> | --stdin]
sqlgarden env unset <environment> <NAME>
sqlgarden env create <environment>
sqlgarden env rm    <environment>
```

Aliases: `environment`, `environments`.

## Description

A workspace's [`connections.yml`](/guide/workspaces#connections-yml) uses `{ env: NAME }` references for passwords and environment-specific values like hostnames. When you connect in the desktop app, the **active environment** resolves those variables, falling back to the app's process environment for anything unset. This lets one workspace switch cleanly between dev and prod. See [Environments](/guide/connections#environments).

These are the same environments shown in **Settings → Environments**. If the desktop app is open, changes take effect within a second.

### Secrets

A variable is treated as a secret when `--secret` is passed, or when its name contains `PASS`, `PWD`, `SECRET`, `TOKEN`, `KEY`, `CREDENTIAL`, `DSN`, or `PRIVATE`. Secret values are saved in your OS [credential store](/guide/connections#where-secrets-are-stored) and never printed. To keep them out of shell history, secrets can't be passed as positional arguments. Provide them via:

| Method | Example |
|---|---|
| Environment variable | `--from-env PGPASSWORD` |
| Standard input | `op read "op://Data/Warehouse/password" \| sqlgarden env set prod WAREHOUSE_PASSWORD --stdin` |
| Interactive prompt (hidden input) | Omit both flags in an interactive terminal |

## Subcommands

| Subcommand | Description |
|---|---|
| `list` | List environments, marking the active one with `*` and showing variable counts |
| `show [environment]` | Print variables for an environment (default: active). Secrets display as `(secret)` |
| `use <environment>` | Set the active environment, or pass `--none` to clear it |
| `set <environment> <NAME> [value]` | Set a variable, creating the environment if it doesn't exist |
| `unset <environment> <NAME>` | Remove a variable and delete any stored secret |
| `create <environment>` | Create an empty environment |
| `rm <environment>` | Delete an environment, its variables, and its stored secrets (alias: `remove`) |

Environment names may contain letters, digits, `.`, `_`, and `-`. Variable names follow standard shell identifier rules: letters, digits, and `_`, not starting with a digit.

## Options

| Option | Description |
|---|---|
| `--secret` | With `set`: store the value as a secret regardless of variable name |
| `--from-env <variable>` | With `set`: read the value from an environment variable |
| `--stdin` | With `set`: read the value from `stdin` |
| `--json` | With `list` and `show`: output as JSON |
| `--app-dir <folder>` | Override the app's data directory (also `SQLGARDEN_APP_DIR`) |

## Examples

Configure `dev` and `prod` for a workspace whose `connections.yml` references `WAREHOUSE_HOST` and `WAREHOUSE_PASSWORD`:

```sh
sqlgarden env set dev WAREHOUSE_HOST localhost
sqlgarden env set dev WAREHOUSE_PASSWORD --from-env DEV_PG_PASSWORD
sqlgarden env set prod WAREHOUSE_HOST db.prod.internal
op read "op://Data/Warehouse prod/password" | sqlgarden env set prod WAREHOUSE_PASSWORD --stdin
sqlgarden env use dev
```

```
$ sqlgarden env list
  NAME  VARIABLES
* dev   2
  prod  2

$ sqlgarden env show prod
WAREHOUSE_HOST      db.prod.internal
WAREHOUSE_PASSWORD  (secret)
```

Switch to `prod` (if the desktop app is open, connected workspace connections reconnect automatically):

```sh
sqlgarden env use prod
```

## Exit status

`0` on success; `1` if a change couldn't be saved or read back; `2` for an unknown environment or variable, invalid name, or a secret passed directly as an argument; `3` if the app's settings can't be opened.

## See also

[`connection`](/cli/connection) · [`config`](/cli/config) · [Environments](/guide/connections#environments) · [Use one workspace with dev and prod](/cli/recipes#use-one-workspace-with-dev-and-prod)
