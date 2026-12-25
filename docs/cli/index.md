# sqlgarden CLI

`sqlgarden` is the command-line companion for sql.garden. Use it to initialize [workspace folders](/guide/workspaces), add nodes, run queries, lint and audit workspace files, run data tests in CI, and script desktop app connections or settings.

```sh
sqlgarden init shop --template sample --open   # create a workspace and open it in the app
cd shop
sqlgarden run "Revenue by region"              # print query results
sqlgarden test                                 # run tests; exit 1 on failure
```

Looking for examples? Start with [Common tasks](/cli/recipes).

## Commands

| Command | Description |
|---|---|
| **Workspaces** | |
| [`init`](/cli/init) | Create a workspace in a folder, empty or from a template |
| [`open`](/cli/open) | Open a workspace in the desktop app |
| [`new`](/cli/new) | Add a query, note, test, chart, or canvas |
| [`run`](/cli/run) | Execute a query and output results as a table, CSV, or JSON |
| [`info`](/cli/info) | Print a summary of canvases, tables, and connections |
| [`ls`](/cli/ls) | List a workspace's cards, with their ids and variables |
| [`import`](/cli/import) | Export the desktop app's local canvases into a workspace folder |
| **Checks** | |
| [`test`](/cli/test) | Run a workspace's test nodes |
| [`lint`](/cli/lint) | Validate workspace file structure and references |
| [`audit`](/cli/audit) | Scan for hardcoded secrets, unset variables, and missing data |
| [`template`](/cli/template) | Validate a template folder's schema, files, SQL, and tests |
| **Desktop app** | |
| [`connection`](/cli/connection) | List, add, update, or remove saved connections |
| [`config`](/cli/config) | Read and update desktop app settings |
| [`env`](/cli/env) | Manage named variable environments for workspace connections |
| **CLI** | |
| [`upgrade`](/cli/upgrade) | Update to the latest release |
| [`version`](/cli/version) | Print the CLI and workspace format version |
| `completion` | Generate shell completion scripts (see [below](#shell-completion)) |

Run `sqlgarden` with no arguments for this summary, or `sqlgarden <command> --help` for command-specific flags.

## Install

### Bundled with the macOS app

The macOS desktop app includes `sqlgarden`. Choose **sql.garden → Install Command Line Tool…** to symlink it into `/usr/local/bin` (you may be prompted for your administrator password). Open a new terminal and run `sqlgarden`.

The bundled CLI updates automatically alongside the app. Move `sql.garden.app` to Applications before installing if it's still in Downloads or a disk image.

### Homebrew

On macOS or Linux:

```sh
brew install immannino/tap/sqlgarden
```

Update with `brew upgrade`.

### Direct download

Each [release](https://github.com/immannino/sql.garden/releases/latest) publishes prebuilt binaries and a checksums file:

| Platform | Archive | Notes |
|---|---|---|
| macOS (Apple Silicon and Intel) | `sqlgarden-macos-universal.zip` | Signed and notarized |
| Windows (64-bit) | `sqlgarden-windows-amd64.zip` | |
| Linux (x86-64) | `sqlgarden-linux-amd64.tar.gz` | Requires glibc 2.34+ (Ubuntu 22.04, Debian 12) |

Extract the binary and place it on your `PATH`:

```sh
# macOS
unzip sqlgarden-macos-universal.zip && sudo mv sqlgarden /usr/local/bin/
# Linux
tar -xzf sqlgarden-linux-amd64.tar.gz && sudo mv sqlgarden /usr/local/bin/

sqlgarden version
```

### Updating

```sh
sqlgarden upgrade
```

See [`upgrade`](/cli/upgrade).

### Shell completion

```sh
# zsh (add to ~/.zshrc)
source <(sqlgarden completion zsh)
# bash (add to ~/.bashrc)
source <(sqlgarden completion bash)
# fish
sqlgarden completion fish | source
```

### From source

From a checkout of the repository (requires cgo for DuckDB):

```sh
go build -tags no_duckdb_arrow -o sqlgarden ./cmd/sqlgarden
```

## Workspace discovery

Workspace commands resolve the active workspace the same way `git` finds a repository: they search the current directory and parent directories for `garden.yml`. You can also pass a folder path explicitly or use `-w`:

```sh
cd ~/sql.garden/ops/canvases/main
sqlgarden test                        # targets ~/sql.garden/ops
sqlgarden test -w ~/sql.garden/sales  # targets another workspace
```

## Global options

| Option | Description |
|---|---|
| `-w`, `--workspace <folder>` | Workspace directory (default: nearest parent containing `garden.yml`) |
| `-h`, `--help` | Show help for a command |
| `-v`, `--version` | Print the version |

## Environment variables

| Variable | Used by | Description |
|---|---|---|
| `SQLGARDEN_APP` | [`open`](/cli/open), [`init --open`](/cli/init) | Path to the sql.garden desktop app |
| `SQLGARDEN_APP_DIR` | [`connection`](/cli/connection), [`config`](/cli/config), [`env`](/cli/env) | Override the app's data directory (default: user config directory) |

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | Lint or audit errors, failed test or query, a file `test` can't load, a setting that couldn't be read or saved, or (with `upgrade --check`) a newer release is available |
| `2` | Usage error (unknown command or flag, missing argument, or not inside a workspace) |
| `3` | Workspace unreadable (missing `garden.yml` or unsupported format version), or the app's settings can't be opened |
