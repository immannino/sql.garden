# sqlgarden run

Execute a query and print its results.

With `--on`, the SQL goes to a Postgres server instead. See [Run on a Postgres server](#run-on-a-postgres-server).

## Usage

```
sqlgarden run [options] <query name or id>
sqlgarden run [options] -e <sql>
```

## Description

Looks up a query node or [query file](/guide/queries) by name (case-insensitive) or ID, executes it, and prints the results. A file's ID is its path, such as `queries/db/slow.sql` or `db/slow`. Pass `-e` to execute inline SQL instead.

Without `--on`, queries have access to the workspace's saved tables (`data/*.parquet`) and query nodes marked as views, matching [`sqlgarden test`](/cli/test).

## Options

| Option | Description | Default |
|---|---|---|
| `-e`, `--execute <sql>` | Execute inline SQL instead of a saved query node | |
| `-f`, `--format <format>` | Output format: `table`, `csv`, or `json` | `table` |
| `-p`, `--param <name=value>` | Set a [query variable](/guide/variables); repeat for more. Unset ones take their default | |
| `--on <connection>` | Send the SQL to this [saved Postgres connection](/cli/connection), by name or alias | |
| `--app-dir <folder>` | Where the app keeps its data | the app's folder |
| `--limit <n>` | Maximum rows to print (`0` for unlimited) | `100` for `table`, unlimited for `csv` and `json` |

When `table` output is truncated, `run` prints a note to `stderr`.

## Run on a Postgres server

`--on` sends one statement, as written, to one of your [saved connections](/cli/connection):

```sh
sqlgarden run "Slow queries" --on prod
sqlgarden run -e "SELECT count(*) FROM pg_stat_activity" --on prod
```

- It runs **read-only**, even if the connection allows writes in the app.
- You always name the connection. A workspace's files can't choose which database receives their SQL.
- It works for queries that run on the server in the app. Queries on a connection's schema, which run through DuckDB, still need the app.
- [Query variables](/guide/variables) work with `--param`. With `-e`, no workspace is needed.
- Ctrl+C cancels the query on the server.

## Examples

```
$ sqlgarden run "Revenue by region"
region  orders  revenue
------  ------  --------
West    250     65037
East    250     64907.5
South   250     64778
North   250     64646.75
```

Export results as CSV:

```sh
sqlgarden run "Revenue by region" -f csv > revenue.csv
```

Run inline SQL or pipe JSON to `jq`:

```sh
sqlgarden run -e "SELECT count(*) AS orders FROM orders"
sqlgarden run -e "SELECT * FROM orders WHERE amount > 400" -f json | jq length
```

Print every row without truncation:

```sh
sqlgarden run "Big orders" --limit 0
```

## Exit status

`0` on success; `1` if the query or the connection fails; `2` for wrong usage, such as a name that matches no query or several (pass the node ID instead), or an unknown connection.

## See also

[`new`](/cli/new) · [`test`](/cli/test) · [Export a query's results](/cli/recipes#export-a-query-s-results)
