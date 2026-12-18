# The `sqlgarden` CLI

`sqlgarden` works with [workspace folders](/guide/workspaces) from the command line: import the app's saved state into a folder, validate a folder, and run its tests (for example in CI). The format is specified in [RFC 0001](https://github.com/immannino/sql.garden/blob/main/rfcs/0001-workspace-format.md).

## Install

Each [release](https://github.com/immannino/sql.garden/releases/latest) has the CLI for three platforms. `SHA256SUMS` lists the checksums.

| Platform | File | Notes |
|---|---|---|
| macOS (Apple Silicon and Intel) | `sqlgarden-macos-universal.zip` | Signed and notarized |
| Windows (64-bit) | `sqlgarden-windows-amd64.zip` | |
| Linux (x86-64) | `sqlgarden-linux-amd64.tar.gz` | Built on Ubuntu; needs glibc |

Unpack it and put `sqlgarden` somewhere on your `PATH`:

```sh
# macOS
unzip sqlgarden-macos-universal.zip && sudo mv sqlgarden /usr/local/bin/
# Linux
tar -xzf sqlgarden-linux-amd64.tar.gz && sudo mv sqlgarden /usr/local/bin/

sqlgarden version
```

### In CI

Run a workspace's tests on every push. For example, in GitHub Actions:

```yaml
- name: Check the workspace
  run: |
    curl -sSL https://github.com/immannino/sql.garden/releases/latest/download/sqlgarden-linux-amd64.tar.gz | tar -xz
    ./sqlgarden validate my-workspace
    ./sqlgarden check my-workspace
```

`check` exits with 1 when a test fails, which fails the job.

::: warning Tables in CI
`check` runs tests against the tables in `data/`, and a new workspace's `.gitignore` leaves `data/` out of git. To run `check` in CI, commit the Parquet files the tests need: remove `data/` from `.gitignore`. Alternatively, create those files in an earlier CI step. `validate` needs no data.
:::

### From source

From a checkout of the repository (DuckDB needs cgo):

```sh
go build -tags no_duckdb_arrow -o sqlgarden ./cmd/sqlgarden
```

## Commands

### `sqlgarden init [<folder>]`

Makes the folder an empty workspace with one canvas, Main. The folder defaults to the current one and is created if needed; files already in it are left alone. `--name <name>` sets the workspace name (default: the folder name). Open it in the app with **File → Open Workspace Folder**.

### `sqlgarden version`

Prints the CLI's version and the workspace format it reads and writes.

### `sqlgarden import <state.db> <workspace>`

Writes the desktop app's saved canvases and table data into a workspace folder, and lists the saved connections its queries use in [`connections.yml`](/guide/workspaces#connections-yml), without secrets. The database is only read. A connection string kept in the credential store isn't read: its entry says `dsn: { keychain: sql.garden/connection:<id> }`. In the app, **File → Save as Workspace Folder** does the same for the canvases you have open.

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
