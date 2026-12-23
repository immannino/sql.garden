# sqlgarden run

Run a query and print its result.

A query card set to run against a connection is refused: `sqlgarden` doesn't connect to databases.

## Usage

```
sqlgarden run [options] <query name or id>
sqlgarden run [options] -e <sql>
```

## Description

Runs a query node, found by name (ignoring case) or id, and prints the result. With `-e` it runs SQL you give it instead.

Queries see the workspace's own tables (`data/*.parquet`) and its queries marked as views, just as tests do. Queries against database connections run in the app, not here.

## Options

| Option | Description | Default |
|---|---|---|
| `-e`, `--execute <sql>` | Run this SQL instead of a query node | |
| `-f`, `--format <format>` | `table`, `csv` or `json` | `table` |
| `--limit <n>` | Print at most n rows; `0` prints all | 100 for `table`, all for `csv` and `json` |

When `table` output is cut off, `run` says how many rows there were, on standard error.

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

Save a result as CSV:

```sh
sqlgarden run "Revenue by region" -f csv > revenue.csv
```

Ask a quick question, and pipe JSON to another tool:

```sh
sqlgarden run -e "SELECT count(*) AS orders FROM orders"
sqlgarden run -e "SELECT * FROM orders WHERE amount > 400" -f json | jq length
```

Every row, not just the first 100:

```sh
sqlgarden run "Big orders" --limit 0
```

## Exit status

`0` on success; `1` if the query fails; `2` if no query matches the name (or more than one does; use its id).

## See also

[`new`](/cli/new) · [`test`](/cli/test) · [Export a query's results](/cli/recipes#export-a-query-s-results)
