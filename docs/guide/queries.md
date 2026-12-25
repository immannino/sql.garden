# Query files

Keep queries as plain `.sql` files in a [workspace folder](/guide/workspaces)'s `queries/` directory. Paste a query into a file and it works; comment lines at the top add details.

```sql
-- name: Slow queries
-- description: Longest-running statements right now
-- dialect: postgres
-- connections: prod, staging
-- canvas: main
-- param: min_seconds int = 5
SELECT pid, now() - query_start AS runtime, query
FROM pg_stat_activity
WHERE state = 'active' AND now() - query_start > make_interval(secs => @min_seconds);
```

## Header lines

All are optional.

| Line | Meaning | Default |
|---|---|---|
| `name` | What the card and lists call it | the file name |
| `description` | A note about the query | |
| `dialect` | `duckdb` runs on the workspace's tables; `postgres` is sent to a server as written | `duckdb` |
| `connections` | The [saved connections](/guide/connections) it's meant for, comma-separated | |
| `canvas` | Also show it as a card on this canvas, by name or folder | no card |
| `card` | `false` keeps it off the canvas even with a `canvas` line | `true` |
| `tags` | Comma-separated labels | |
| `param` | A [query variable](/guide/variables)'s type and default | |

Other comments stay part of the query. A `-- name: GetUser :one` line written for sqlc is read as the name `GetUser`.

## On the canvas

A file with a `canvas` line appears as a query card, showing its path. The file holds the query: editing the card's SQL or name writes to the file, and editing the file updates the card. Position, size and card settings are kept with the canvas.

- **The card waits for you to press Run.** It doesn't run when the folder opens, when a chart reads it, or when a [canvas card pane](/guide/explore) shows it.
- **Connections are suggestions.** The card starts on the first one, and you can pick another without changing the file.
- **Deleting the card keeps the file.** It adds `-- card: false`; remove that line to bring the card back.
- Duplicating the card makes an ordinary card with a copy of the SQL.

New and changed SQL in these files is [shown for review](/guide/workspaces#sql-that-changes-later) like any other card's.

## In Explore

The [Explore tab](/guide/explore#query-files) lists every file, with or without a card, and saves your edits back to it.

## From the terminal

[`sqlgarden ls`](/cli/ls) lists query files, with or without a card, and [`sqlgarden run`](/cli/run) runs one by name or path:

```sh
sqlgarden run db/slow --on prod
```

A `postgres` file needs `--on`. `connections` never chooses for you.
