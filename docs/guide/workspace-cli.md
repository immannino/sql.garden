# The `sqlgarden` CLI

`sqlgarden` works with [workspace folders](/guide/workspaces) from the command line. Use it to create a workspace and open it in the app, add queries and tests, run queries, check the folder for errors and secrets, run its tests (for example in CI), and copy the desktop app's saved canvases into a folder. It also manages the desktop app's [saved connections](#sqlgarden-connection) and [settings](#sqlgarden-config), so you can set up a machine from a script.

Run `sqlgarden` on its own to see every command, or `sqlgarden <command> --help` for one command's options.

## Install

Each [release](https://github.com/immannino/sql.garden/releases/latest) includes the CLI for three platforms, along with a checksums file:

| Platform | File | Notes |
|---|---|---|
| macOS (Apple Silicon and Intel) | `sqlgarden-macos-universal.zip` | Signed and notarized |
| Windows (64-bit) | `sqlgarden-windows-amd64.zip` | |
| Linux (x86-64) | `sqlgarden-linux-amd64.tar.gz` | Needs glibc |

Unpack it and put `sqlgarden` somewhere on your `PATH`:

```sh
# macOS
unzip sqlgarden-macos-universal.zip && sudo mv sqlgarden /usr/local/bin/
# Linux
tar -xzf sqlgarden-linux-amd64.tar.gz && sudo mv sqlgarden /usr/local/bin/

sqlgarden version
```

### Updating

`sqlgarden upgrade` replaces the CLI with the latest release. It downloads the file for your platform, checks it against the release's checksums file, and puts it in place of the old one. `sqlgarden upgrade --check` only says whether a newer version exists, and exits `1` if one does. `--version <tag>` installs a particular release.

If `sqlgarden` is in a folder only an administrator can write to, such as `/usr/local/bin`, run `sudo sqlgarden upgrade`.

### Shell completion

```sh
# zsh: add to ~/.zshrc
source <(sqlgarden completion zsh)
# bash: add to ~/.bashrc
source <(sqlgarden completion bash)
# fish
sqlgarden completion fish | source
```

### In CI

Run a workspace's tests on every push. For example, in GitHub Actions:

```yaml
- name: Test the workspace
  run: |
    curl -sSL https://github.com/immannino/sql.garden/releases/latest/download/sqlgarden-linux-amd64.tar.gz | tar -xz
    ./sqlgarden lint -w my-workspace
    ./sqlgarden test -w my-workspace
```

`test` exits with 1 when a test fails, which fails the job. `sqlgarden init --template ci` writes a workflow like this for you.

::: warning Tables in CI
`test` runs against the tables in `data/`, and a new workspace's `.gitignore` leaves `data/` out of git. To run tests in CI, commit the Parquet files they need (remove `data/` from `.gitignore`), or create them in an earlier step. `lint` needs no data.
:::

### From source

From a checkout of the repository (DuckDB needs cgo):

```sh
go build -tags no_duckdb_arrow -o sqlgarden ./cmd/sqlgarden
```

## Which workspace

Commands that work on a workspace find it the way `git` finds a repository: they look in the current folder, then in each folder above it, for a `garden.yml`. To choose one explicitly, pass the folder as an argument or use `-w <folder>` (`--workspace`), which works with every command.

```sh
cd ~/sql.garden/ops/canvases/main
sqlgarden test                        # tests ~/sql.garden/ops
sqlgarden test -w ~/sql.garden/sales  # tests another workspace
```

## Commands

### `sqlgarden init [folder]`

Makes the folder a workspace with one canvas, Main. The folder defaults to the current one and is created if needed. Files already in it are left alone.

| Flag | Meaning |
|---|---|
| `--name <name>` | Workspace name (default: the folder name) |
| `-t`, `--template <name>` | What to start with (below; default `blank`) |
| `--open` | Open it in sql.garden afterwards, as `sqlgarden open` does |

| Template | What you get |
|---|---|
| `blank` | An empty canvas |
| `sample` | An `orders` table in `data/`, with a note, a query, a chart of it and a test that passes |
| `ci` | A GitHub Actions workflow (`.github/workflows/sqlgarden.yml`) that runs `lint` and `test` on every push, with `data/` kept in git so the tests have their tables |

### `sqlgarden open [folder]`

Opens the workspace in the sql.garden desktop app, starting the app if it isn't running. If a window already shows the workspace, that window comes to the front.

```sh
cd ~/sql.garden/ops
sqlgarden open
```

The CLI finds the app the way your system opens it: on macOS, wherever sql.garden is installed; on Windows, `sql.garden.exe` next to `sqlgarden.exe` or on your `PATH`. To use a particular copy, pass `--app <path>` or set `SQLGARDEN_APP`. The desktop app runs on macOS and Windows.

### `sqlgarden new <kind> <name>`

Adds a node file to a canvas's `nodes/` folder, with a new id. The app places the node below the others the next time it reads the folder, within a second or so if the workspace is open.

```sh
sqlgarden new query "Big orders" --sql "SELECT * FROM orders WHERE amount > 400"
sqlgarden new test "No negative amounts" --sql "SELECT * FROM orders WHERE amount < 0"
sqlgarden new chart "Revenue" --source "Revenue by region" --type barY --x region --y revenue
sqlgarden new note "Read me" --text "# Notes"
sqlgarden new canvas "Recon"
```

| Kind | Options |
|---|---|
| `query` | `--sql` (default `SELECT 1`), `--view` to make it a view other queries can select from |
| `note` | `--text`: the Markdown (default: a heading with the name) |
| `test` | `--sql` (required), `--assert` (`no_rows`, `row_count` or `scalar_equals`; default `no_rows`), `--operator`, `--expected`; see [`test`](#sqlgarden-test-folder) |
| `chart` | `--source`: the query's name or id (required), `--type` (default `barY`), `--x`, `--y` |
| `canvas` | none; adds a canvas (a tab in the app) |

A node goes on the canvas whose folder you're in, then the one `--canvas <folder>` names, then the workspace's active canvas.

### `sqlgarden run <query>`

Runs a query node, found by name or id, against the workspace's saved tables and its views, and prints the result. `-e` runs SQL you give it instead:

```
$ sqlgarden run "Revenue by region"
region  orders  revenue
------  ------  --------
West    250     65037
East    250     64907.5
…

$ sqlgarden run -e "SELECT count(*) FROM orders" -f json
```

| Flag | Meaning |
|---|---|
| `-e`, `--execute <SQL>` | Run this SQL instead of a query node |
| `-f`, `--format <format>` | `table` (default), `csv` or `json` |
| `--limit <n>` | Print at most n rows. The table format prints 100 unless you say otherwise; `--limit 0` prints all |

`run` reads only the workspace's own tables. Queries against database connections run in the app.

### `sqlgarden info [folder]`

Summarizes the workspace: its canvases and what's on them, its tables with their sizes, and the connections in `connections.yml`. `--json` prints the same as JSON.

### `sqlgarden audit [folder]`

Everything `lint` checks, plus:
- text that looks like a secret in any shared file: access keys, private keys, API tokens, and URLs with a password in them;
- environment variables `connections.yml` refers to that aren't set where you run it;
- table nodes whose `data/` file is missing;
- `data/` files over 50 MB that would be committed to git;
- a `.gitignore` that doesn't leave out `.garden/`.

Possible secrets are errors; the rest are warnings. It exits `1` when there are errors. `--json` prints the findings as JSON.

### `sqlgarden lint [folder]`

Checks the workspace for errors:
- the file format;
- references between nodes (a chart's `source`);
- test settings;
- secrets written into `connections.yml` (only references are allowed).

It exits `0` when there are no errors and `1` when there are.

### `sqlgarden test [folder]`

Runs every **test node** against the workspace's saved tables (`data/*.parquet`) and its queries marked as views. A test passes or fails just as it does in the app:

| `assert` | Passes when |
|---|---|
| `no_rows` | the query returns no rows |
| `row_count` | the number of rows satisfies `operator` and `expected` |
| `scalar_equals` | the first cell satisfies `operator` and `expected` |

```
$ sqlgarden test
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

### `sqlgarden import <state.db> [folder]`

Copies the desktop app's saved canvases and table data into a workspace folder (default: the current folder). It also lists the saved connections the queries use in [`connections.yml`](/guide/workspaces#connections-yml), without secrets. A connection string kept in the credential store isn't read; its entry says `dsn: { keychain: sql.garden/connection:<id> }`. The database is only read.

In the app, **File → Save as Workspace Folder** does the same for the canvases you have open.

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
```

| Flag | Meaning |
|---|---|
| `--name <name>` | Workspace name in `garden.yml` (default: the folder name) |
| `--force` | Write into a folder that's already a workspace |

### `sqlgarden connection`

Lists, adds, changes and removes the desktop app's saved connections: the same ones as in the app's Connections panel. An open app picks the change up within a second. It connects new connections, reconnects changed ones and disconnects removed ones.

```sh
sqlgarden connection list
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
sqlgarden connection add Local --type duckdb --path ~/data/local.duckdb --read-write
sqlgarden connection add Lake --type s3 --bucket my-lake --prefix raw/ --region eu-west-1
sqlgarden connection set warehouse --rename "Warehouse (prod)"
sqlgarden connection set warehouse --dsn            # asks for the new connection string
sqlgarden connection rm warehouse
```

Connection strings go to your [credential store](/guide/connections#where-secrets-are-stored), as when you add them in the app. They're never given as an argument, where they'd end up in shell history. Give one with:
- `--from-env VAR`, from an environment variable;
- `--stdin`, from standard input (`op read … | sqlgarden connection add …`);
- or type it at the prompt, which doesn't echo.

`list` shows where each connection points with passwords removed, and `list --json` prints the same as JSON. `set` and `rm` take a connection's name, alias or id.

| Subcommand | Options |
|---|---|
| `add <name>` | `--type` (`postgres`, `mysql`, `sqlite`, `duckdb` or `s3`; required), `--read-write` (connections are read-only by default), `--path <file>` for `sqlite` and `duckdb` |
| `set <name>` | `--rename <name>`, `--read-only` or `--read-write`, `--dsn` to replace the connection string, `--path` |
| S3 (`add`, `set`) | `--bucket`, `--prefix`, `--region`, `--endpoint`, and `--key-id-env VAR` with `--secret-env VAR` (leave both out to use the AWS credential chain) |

### `sqlgarden config`

Reads and changes the desktop app's settings. An open app applies changes within a second.

```sh
sqlgarden config list
sqlgarden config set theme dark
sqlgarden config set ai.enabled true
sqlgarden config set ai.api_key --from-env ANTHROPIC_API_KEY
sqlgarden config get ai.api_key     # (set)
sqlgarden config unset ai.api_key
```

| Setting | Value |
|---|---|
| `theme` | `system`, `light` or `dark` |
| `ai.enabled` | `true` or `false` |
| `ai.provider` | `anthropic` or `openai` |
| `ai.model` | the model name |
| `ai.api_key` | secret |
| `ai.prompt` | extra instructions for the assistant |
| `s3.key_id`, `s3.secret` | secrets: the default S3 credentials |
| `s3.region`, `s3.endpoint` | default S3 region and endpoint |

Secrets go to the credential store. You give them as `connection` takes connection strings (`--from-env`, `--stdin` or the prompt), and they're never printed: `get` and `list` show `(set)` or `(not set)`.

Both commands work on the app's data folder for your user. `--app-dir <folder>` or `SQLGARDEN_APP_DIR` points them at another one.

### `sqlgarden version`

Prints the CLI's version and the workspace format it reads and writes.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | lint or audit errors, tests failed, or a query failed |
| 2 | wrong usage (an unknown command, or not inside a workspace) |
| 3 | the workspace couldn't be read (no `garden.yml`, or a newer format) |
