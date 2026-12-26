# sqlgarden connection

List, add, update, or remove the desktop app's saved connections.

## Usage

```
sqlgarden connection list [--json]
sqlgarden connection add  <name> --type <type> [options]
sqlgarden connection set  <name|alias|id> [options]
sqlgarden connection rm   <name|alias|id>
```

Aliases: `connections`, `conn`.

## Description

Manages the same saved connections shown in the desktop app's **Connections** panel. If the app is running, it applies changes within a second: connecting newly added connections, reconnecting modified ones, and disconnecting removed ones.

Queries reference a connection by its **alias**: the lowercased name with non-alphanumeric characters replaced by `_` (for example, `Prod DB` → `prod_db`). Aliases must be unique.

### Passing connection strings safely

Connection strings are saved in your OS [credential store](/guide/connections#where-secrets-are-stored). To keep secrets out of shell history and process listings, connection strings aren't accepted as positional arguments. Provide them via one of:

| Method | Example |
|---|---|
| Environment variable | `--from-env WAREHOUSE_URL` |
| Standard input | `op read "op://Data/Warehouse/url" \| sqlgarden connection add … --stdin` |
| Interactive prompt (hidden input) | Omit both flags in an interactive terminal |

SQLite and DuckDB connections take a non-secret file path (`--path`) instead. `list` displays targets with passwords stripped.

## Subcommands

### list

List saved connections with name, alias, type, access mode (`read-only` or `read-write`), and target.

| Option | Description |
|---|---|
| `--json` | Output as JSON |

### add

Add a new saved connection. Connections default to read-only unless `--read-write` is passed.

| Option | Description |
|---|---|
| `-t`, `--type <type>` | `postgres`, `mysql`, `sqlite`, `duckdb`, or `s3` (required) |
| `--read-write` | Allow write queries |
| `--ssh-host <host>` | Reach a Postgres server through an [SSH tunnel](/guide/connections#ssh-tunnels) |
| `--from-env <variable>` | Read the connection string from an environment variable |
| `--stdin` | Read the connection string from `stdin` |
| `--path <file>` | Database file path (`sqlite` and `duckdb`) |
| `--bucket`, `--prefix`, `--region`, `--endpoint` | S3 configuration (`--bucket` required; `--region` defaults to `us-east-1`; omit `--endpoint` for AWS S3) |
| `--key-id-env <variable>`, `--secret-env <variable>` | Read S3 access key and secret from environment variables. Pass both or neither (falls back to the AWS credential chain) |

### set

Update an existing connection. Omitted flags keep their current values.

| Option | Description |
|---|---|
| `--rename <name>` | New display name (also updates the alias) |
| `--read-only`, `--read-write` | Change access mode |
| `--ssh-host <host>` | Set the SSH host; `""` removes it |
| `--dsn` | Replace the connection string (via prompt, `--from-env`, or `--stdin`) |
| `--path <file>` | New database file path (`sqlite` and `duckdb`) |
| S3 options | Same flags as `add`; omitted fields stay unchanged |

### rm

Remove a saved connection and delete its stored credentials. Alias: `remove`.

## Options

| Option | Description |
|---|---|
| `--app-dir <folder>` | Override the app's data directory (also `SQLGARDEN_APP_DIR`) |

## Examples

```sh
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
sqlgarden connection add Local --type duckdb --path ~/data/local.duckdb --read-write
sqlgarden connection add Analytics --type postgres --ssh-host bastion --from-env ANALYTICS_URL
sqlgarden connection add Lake --type s3 --bucket my-lake --prefix raw/ --region eu-west-1
```

```
$ sqlgarden connection list
NAME       ALIAS      TYPE      ACCESS      TARGET
Warehouse  warehouse  postgres  read-only   postgres://analyst@db.internal:5432/warehouse
Local      local      duckdb    read-write  /Users/me/data/local.duckdb
Lake       lake       s3        read-only   s3://my-lake/raw/
```

Query a connected database using its alias: `SELECT * FROM warehouse.public.orders LIMIT 10`.

Update or remove connections later:

```sh
sqlgarden connection set warehouse --rename "Warehouse Prod"
sqlgarden connection set warehouse_prod --dsn     # prompts for the new connection string
sqlgarden connection rm lake
```

## Exit status

`0` on success; `1` if a change couldn't be saved or a stored secret can't be read; `3` if the app's settings can't be opened; `2` for a missing type, path, or connection string, a duplicate alias, or a target that matches zero or multiple connections (pass the ID from `list --json` to disambiguate).

## See also

[`config`](/cli/config) · [Connections](/guide/connections) · [Set up a new machine](/cli/recipes#set-up-a-new-machine)
