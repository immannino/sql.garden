# sqlgarden CLI

`sqlgarden` is sql.garden's command-line tool. It works with [workspace folders](/guide/workspaces): it creates them, adds queries and tests, runs queries, checks folders for errors and secrets, and runs their tests in CI. It also opens workspaces in the desktop app and manages the app's saved connections and settings, so you can set up a machine from a script.

```sh
sqlgarden init shop --template sample --open   # create a workspace and open it in the app
cd shop
sqlgarden run "Revenue by region"              # print a query's result
sqlgarden test                                 # run its tests; exit 1 if any fail
```

New to it? Start with [Common tasks](/cli/recipes).

## Commands

| Command | What it does |
|---|---|
| **Workspaces** | |
| [`init`](/cli/init) | Create a workspace in a folder, empty or from a template |
| [`open`](/cli/open) | Open a workspace in the desktop app |
| [`new`](/cli/new) | Add a query, note, test, chart or canvas |
| [`run`](/cli/run) | Run a query and print its result as a table, CSV or JSON |
| [`info`](/cli/info) | Summarize a workspace's canvases, tables and connections |
| [`import`](/cli/import) | Copy the desktop app's saved canvases into a workspace |
| **Checks** | |
| [`test`](/cli/test) | Run a workspace's test nodes |
| [`lint`](/cli/lint) | Check a workspace's files for errors |
| [`audit`](/cli/audit) | Look for secrets, unset variables and data problems |
| [`template`](/cli/template) | Validate a template folder's format, files, SQL and tests |
| **The desktop app** | |
| [`connection`](/cli/connection) | List, add, change or remove saved connections |
| [`config`](/cli/config) | Read and change settings |
| [`env`](/cli/env) | Manage environments: named sets of variables for workspace connections |
| **The CLI itself** | |
| [`upgrade`](/cli/upgrade) | Update to the latest release |
| [`version`](/cli/version) | Print the version |
| `completion` | Print a shell completion script (see [below](#shell-completion)) |

Run `sqlgarden` on its own for this list, or `sqlgarden <command> --help` for one command's options.

## Install

### On a Mac with the app

The sql.garden app comes with `sqlgarden`. Choose **sql.garden → Install Command Line Tool…** and it links the CLI into `/usr/local/bin`, asking for your administrator password if that folder needs it. Open a new terminal window and run `sqlgarden`.

The CLI updates whenever you update the app. If sql.garden is still in your Downloads folder or on a disk image, move it to Applications first.

### Homebrew

On macOS or Linux:

```sh
brew install immannino/tap/sqlgarden
```

It updates with `brew upgrade`.

### Download

Each [release](https://github.com/immannino/sql.garden/releases/latest) includes the CLI for three platforms, along with a checksums file:

| Platform | File | Notes |
|---|---|---|
| macOS (Apple Silicon and Intel) | `sqlgarden-macos-universal.zip` | Signed and notarized |
| Windows (64-bit) | `sqlgarden-windows-amd64.zip` | |
| Linux (x86-64) | `sqlgarden-linux-amd64.tar.gz` | Needs glibc 2.36 or later (Debian 12, Ubuntu 24.04) |

These are for Windows, Linux, CI and Macs without the app. Unpack it and put `sqlgarden` somewhere on your `PATH`:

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
# zsh: add to ~/.zshrc
source <(sqlgarden completion zsh)
# bash: add to ~/.bashrc
source <(sqlgarden completion bash)
# fish
sqlgarden completion fish | source
```

### From source

From a checkout of the repository (DuckDB needs cgo):

```sh
go build -tags no_duckdb_arrow -o sqlgarden ./cmd/sqlgarden
```

## Which workspace

Commands that work on a workspace find it the way `git` finds a repository: they look in the current folder, then in each folder above it, for a `garden.yml`. To choose one, pass the folder as an argument (where the command takes one) or use `-w`.

```sh
cd ~/sql.garden/ops/canvases/main
sqlgarden test                        # tests ~/sql.garden/ops
sqlgarden test -w ~/sql.garden/sales  # tests another workspace
```

## Global options

| Option | Description |
|---|---|
| `-w`, `--workspace <folder>` | The workspace to work on (default: the one containing the current folder) |
| `-h`, `--help` | Show help for a command |
| `-v`, `--version` | Print the version |

## Environment variables

| Variable | Used by | Meaning |
|---|---|---|
| `SQLGARDEN_APP` | [`open`](/cli/open), [`init --open`](/cli/init) | The sql.garden app to open workspaces with |
| `SQLGARDEN_APP_DIR` | [`connection`](/cli/connection), [`config`](/cli/config), [`env`](/cli/env) | The app's data folder (default: sql.garden's folder in your user config directory) |

## Exit codes

| Code | Meaning |
|---|---|
| `0` | OK |
| `1` | Lint or audit errors, a test failed, a query failed, or (with `upgrade --check`) a newer version exists |
| `2` | Wrong usage: an unknown command or setting, a missing argument, or not inside a workspace |
| `3` | The workspace couldn't be read (no `garden.yml`, or a newer format) |
