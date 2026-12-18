# sqlgarden connection

List, add, change or remove the desktop app's saved connections.

## Usage

```
sqlgarden connection list [--json]
sqlgarden connection add  <name> --type <type> [options]
sqlgarden connection set  <name|alias|id> [options]
sqlgarden connection rm   <name|alias|id>
```

`connections` and `conn` work too.

## Description

These are the same saved connections as in the app's Connections panel. If the app is open, it picks up a change within a second: it connects a new connection, reconnects a changed one and disconnects a removed one.

Queries refer to a connection by its **alias**: its name in lower case, with anything other than letters, digits and `_` turned into `_` (`Prod DB` → `prod_db`). Two connections can't share an alias.

### Connection strings are secrets

Connection strings go to your [credential store](/guide/connections#where-secrets-are-stored), as when you add them in the app. They're never given as an argument, where they'd end up in shell history and the process list. Give one in one of these ways:

| How | Example |
|---|---|
| From an environment variable | `--from-env WAREHOUSE_URL` |
| From standard input | `op read "op://Data/Warehouse/url" \| sqlgarden connection add … --stdin` |
| At the prompt, which doesn't echo | leave both out in a terminal |

SQLite and DuckDB connections take a file path instead (`--path`), which isn't secret. `list` shows where each connection points with passwords removed.

## Subcommands

### list

Lists saved connections: name, alias, type, access (read-only or read-write) and where it points.

| Option | Description |
|---|---|
| `--json` | Print as JSON |

### add

Saves a new connection. Connections are read-only unless you pass `--read-write`.

| Option | Description |
|---|---|
| `-t`, `--type <type>` | `postgres`, `mysql`, `sqlite`, `duckdb` or `s3` (required) |
| `--read-write` | Allow writes |
| `--from-env <variable>` | Read the connection string from this environment variable |
| `--stdin` | Read the connection string from standard input |
| `--path <file>` | The database file, for `sqlite` and `duckdb` |
| `--bucket`, `--prefix`, `--region`, `--endpoint` | S3 location; `--bucket` is required. `--region` defaults to `us-east-1`; leave `--endpoint` out for AWS |
| `--key-id-env <variable>`, `--secret-env <variable>` | S3 access key and secret from environment variables. Pass both or neither; with neither, the AWS credential chain is used |

### set

Changes a saved connection. Options that aren't given are left as they are.

| Option | Description |
|---|---|
| `--rename <name>` | New name (and so a new alias) |
| `--read-only`, `--read-write` | Change its access |
| `--dsn` | Replace the connection string: prompted, or with `--from-env` / `--stdin` |
| `--path <file>` | New database file, for `sqlite` and `duckdb` |
| S3 options | As for `add`; any you leave out keep their value |

### rm

Removes a saved connection and its stored connection string. `remove` works too.

## Options

| Option | Description |
|---|---|
| `--app-dir <folder>` | The app's data folder. Also `SQLGARDEN_APP_DIR` (default: sql.garden's folder in your user config directory) |

## Examples

```sh
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
sqlgarden connection add Local --type duckdb --path ~/data/local.duckdb --read-write
sqlgarden connection add Lake --type s3 --bucket my-lake --prefix raw/ --region eu-west-1
```

```
$ sqlgarden connection list
NAME       ALIAS      TYPE      ACCESS      TARGET
Warehouse  warehouse  postgres  read-only   postgres://analyst@db.internal:5432/warehouse
Local      local      duckdb    read-write  /Users/me/data/local.duckdb
Lake       lake       s3        read-only   s3://my-lake/raw/
```

Then, in a query: `SELECT * FROM warehouse.public.orders LIMIT 10`.

Change things later:

```sh
sqlgarden connection set warehouse --rename "Warehouse (prod)"
sqlgarden connection set warehouse_prod --dsn     # asks for the new connection string
sqlgarden connection rm lake
```

## Exit status

`0` on success. `2` for:
- a missing type, file or connection string;
- an alias that's already used;
- a name that matches no connection, or more than one (use its id from `list --json`).

## See also

[`config`](/cli/config) · [Connections](/guide/connections) · [Set up a new machine](/cli/recipes#set-up-a-new-machine)
