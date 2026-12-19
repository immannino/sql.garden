# sqlgarden env

Manage environments: named sets of variables, such as `dev` and `prod`, that workspace connections use.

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

`environment` and `environments` work too.

## Description

A workspace's [`connections.yml`](/guide/workspaces#connections-yml) refers to passwords, and to anything else that differs between machines or setups, as `{ env: NAME }`. When you connect one of its connections in the app, the **active environment** fills those in, and anything it doesn't set comes from the process environment. So the same workspace connects to dev or to prod depending on which environment is active. See [Environments](/guide/connections#environments).

These are the same environments as in the app's **Settings → Environments**. If the app is open, it picks up a change within a second.

### Secrets

A variable is stored as a secret if you pass `--secret`, or if its name looks like one: it contains `PASS`, `PWD`, `SECRET`, `TOKEN`, `KEY`, `CREDENTIAL`, `DSN` or `PRIVATE`. Secret values go to your [credential store](/guide/connections#where-secrets-are-stored) and are never printed. They're never given as an argument, where they'd end up in shell history; give one with:

| How | Example |
|---|---|
| From an environment variable | `--from-env PGPASSWORD` |
| From standard input | `op read "op://Data/Warehouse/password" \| sqlgarden env set prod WAREHOUSE_PASSWORD --stdin` |
| At the prompt, which doesn't echo | leave both out in a terminal |

## Subcommands

| Subcommand | Description |
|---|---|
| `list` | List environments, with the active one marked `*` and how many variables each has |
| `show [environment]` | List an environment's variables (default: the active one). Secrets show as `(secret)` |
| `use <environment>` | Make an environment active. `--none` makes none active |
| `set <environment> <NAME> [value]` | Set a variable, creating the environment if needed |
| `unset <environment> <NAME>` | Remove a variable and its stored secret |
| `create <environment>` | Add an empty environment |
| `rm <environment>` | Remove an environment, its variables and their stored secrets. `remove` works too |

Environment names use letters, digits, `.`, `_` and `-`. Variable names follow shell rules: letters, digits and `_`, not starting with a digit.

## Options

| Option | Description |
|---|---|
| `--secret` | With `set`: store the value as a secret, whatever its name |
| `--from-env <variable>` | With `set`: read the value from this environment variable |
| `--stdin` | With `set`: read the value from standard input |
| `--json` | With `list` and `show`: print as JSON |
| `--app-dir <folder>` | The app's data folder. Also `SQLGARDEN_APP_DIR` |

## Examples

Set up dev and prod for a workspace whose `connections.yml` uses `WAREHOUSE_HOST` and `WAREHOUSE_PASSWORD`:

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

Switch to prod; an open app reconnects connected workspace connections with prod's values:

```sh
sqlgarden env use prod
```

## Exit status

`0` on success. `2` for an unknown environment or variable, an invalid name, or a secret given as an argument.

## See also

[`connection`](/cli/connection) · [`config`](/cli/config) · [Environments](/guide/connections#environments) · [Use one workspace with dev and prod](/cli/recipes#use-one-workspace-with-dev-and-prod)
