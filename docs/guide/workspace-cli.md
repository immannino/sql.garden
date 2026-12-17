# Workspace folders and the CLI (preview)

A **workspace folder** stores canvases as plain files that people, git and agents can read and edit. The format is specified in [RFC 0001](https://github.com/immannino/sql.garden/blob/main/rfcs/0001-workspace-format.md).

::: warning Preview
The desktop app doesn't open workspace folders yet; it still saves to its own database. For now, the `sqlgarden` CLI can **import** the app's saved state into a folder, then **validate** the folder and **check** its tests. Opening folders in the app comes next.
:::

## Layout

```
my-workspace/
├── garden.yml                       format version, name, canvases in tab order
├── AGENTS.md                        a short guide to this format for AI agents
├── canvases/main/canvas.yml         node order and one layout line per node
├── canvases/main/nodes/
│   ├── daily-temperature.query.sql  SQL with -- id: / -- name: header lines
│   ├── intro.note.md                Markdown with id/name front matter
│   ├── high-temp-by-city.chart.yml
│   ├── no-unmatched-trades.test.yml
│   └── wx_daily.table.yml
├── data/wx_daily.parquet            saved table data (not in git by default)
└── .garden/                         local cache: row counts and run state; never shared
```

- Moving a node changes **one line** in `canvas.yml`. Editing SQL changes only that node's file.
- Every node file has an `id` that never changes; other nodes refer to it (a chart's `source:`). Renaming a node renames its file, not its id.
- To add a node, drop a new file into `nodes/` with a new unique `id`. Without a layout line, it's placed below the other nodes.
- No secrets ever go in the folder. In `connections.yml`, secret fields take a reference: `{ keychain: ... }` or `{ env: ... }`.

## Build the CLI

From a checkout of the repository (DuckDB needs cgo):

```sh
go build -tags no_duckdb_arrow -o sqlgarden ./cmd/sqlgarden
```

## Commands

### `sqlgarden import <state.db> <workspace>`

Writes the desktop app's saved canvases and table data into a workspace folder. The database is only read.

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
```

| Flag | Meaning |
|---|---|
| `--name <name>` | Workspace name in `garden.yml` (default: the folder name) |
| `--force` | Write into a folder that's already a workspace |

### `sqlgarden validate <workspace>`

Checks the folder:
- the file format;
- references between nodes (a chart's `source`);
- test settings;
- that `connections.yml` has no plain-text secrets.

It exits `0` when the folder is valid and `1` when there are errors.

### `sqlgarden check <workspace>`

Runs every **test node** against the workspace's saved tables (`data/*.parquet`) and its queries marked as views. It uses the same pass rules as the app:

| `assert` | Passes when |
|---|---|
| `no_rows` | the query returns no rows |
| `row_count` | the number of rows satisfies `operator` and `expected` |
| `scalar_equals` | the first cell satisfies `operator` and `expected` |

```
$ sqlgarden check ~/sql.garden/Default
PASS  main / Every order has items
FAIL  main / At least a million customers  (first cell 100, expected >= 1000000)
2 test(s): 1 passed, 1 failed
```

It exits `0` when every test passes and `1` when any fails or errors, so it can run in cron or CI. Options:
- `--json` prints machine-readable results.
- `--canvas <folder>` runs only one canvas.

A test file an agent might write:

```yaml
id: t_recon_1
name: Every trade has a fill
sql: |
  SELECT t.* FROM trades t
  LEFT JOIN fills f USING (trade_id)
  WHERE f.trade_id IS NULL
assert: no_rows
```

## Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | validation errors, or tests failed |
| 2 | wrong usage |
| 3 | the workspace couldn't be read (no `garden.yml`, or a newer format) |
