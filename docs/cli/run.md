# sqlgarden run

Execute a query and print its results.

Query nodes configured to run against an external database connection are rejected because `sqlgarden` doesn't open database connections.

## Usage

```
sqlgarden run [options] <query name or id>
sqlgarden run [options] -e <sql>
```

## Description

Looks up a query node by name (case-insensitive) or ID, executes it, and prints the results. Pass `-e` to execute inline SQL instead.

Queries have access to the workspace's saved tables (`data/*.parquet`) and query nodes marked as views, matching [`sqlgarden test`](/cli/test). Queries that target database connections must be run inside the desktop app.

## Options

| Option | Description | Default |
|---|---|---|
| `-e`, `--execute <sql>` | Execute inline SQL instead of a saved query node | |
| `-f`, `--format <format>` | Output format: `table`, `csv`, or `json` | `table` |
| `-p`, `--param <name=value>` | Set a [query variable](/guide/variables); repeat for more. Unset ones take their default | |
| `--limit <n>` | Maximum rows to print (`0` for unlimited) | `100` for `table`, unlimited for `csv` and `json` |

When `table` output is truncated, `run` prints the total row count to `stderr`.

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

`0` on success; `1` if the query fails; `2` if no query matches the name or the name is ambiguous (pass the node ID instead).

## See also

[`new`](/cli/new) · [`test`](/cli/test) · [Export a query's results](/cli/recipes#export-a-query-s-results)
