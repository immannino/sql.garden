# sqlgarden init

Initialize a new workspace folder.

## Usage

```
sqlgarden init [options] [folder]
```

## Description

Creates a [workspace](/guide/workspaces) with a default `Main` canvas and standard files (`garden.yml`, `AGENTS.md`, and `.gitignore`). Defaults to the current directory and creates the folder if it doesn't exist. Existing files are left untouched, and `init` refuses to overwrite a folder that's already a workspace.

Pass `--template` to scaffold starting content:

| Template | Contents |
|---|---|
| `blank` | Empty canvas (default) |
| `sample` | `orders` table in `data/`, plus a note, query, chart, and passing test |
| `ci` | GitHub Actions workflow (`.github/workflows/sqlgarden.yml`) running `lint` and `test` on push, with `data/` tracked in git |
| `f1` | F1 2023 Season: drivers, teams, races, and results across all 22 rounds |
| `markets` | Stock Markets: daily OHLCV prices for 10 tickers (2020–2024) |
| `economy` | Macroeconomics: monthly US economic indicators (2014–2024) |
| `ecommerce` | E-commerce: users, products, orders, and line items across 12 months |
| `weather` | Global Weather: daily temperature, precipitation, and conditions for five cities (2021–2023) |
| `finance` | Personal Finance: a year of transactions, categorization rules, and a test flagging unmatched rows |

The six dataset templates (`f1`, `markets`, `economy`, `ecommerce`, `weather`, and `finance`) write their tables as Parquet files in `data/` and generate the same notes, queries, charts, tests, and sections as **File → Open Sample…** in the app.

## Options

| Option | Description | Default |
|---|---|---|
| `--name <name>` | Workspace name displayed in the app | Folder name |
| `-t`, `--template <name>` | `blank`, `sample`, `ci`, `f1`, `markets`, `economy`, `ecommerce`, `weather`, or `finance` | `blank` |
| `--open` | Open the new workspace in the desktop app (equivalent to running [`open`](/cli/open)) | |
| `--app <path>` | Desktop app to launch with `--open`: the `.app` on macOS, the program elsewhere (or set `SQLGARDEN_APP`) | |

## Examples

Initialize the current directory:

```sh
mkdir recon && cd recon
sqlgarden init
```

Create a sample workspace and open it in the app:

```sh
sqlgarden init ~/sql.garden/shop --template sample --open
```

Create a workspace from a built-in dataset and run its tests:

```sh
sqlgarden init ~/sql.garden/finance --template finance
sqlgarden test ~/sql.garden/finance
```

Initialize a workspace with GitHub Actions CI:

```sh
sqlgarden init analytics --name "Analytics" --template ci
cd analytics && git init && git add . && git commit -m "Initialize analytics workspace"
```

## Exit status

`0` on success; `2` if the folder is already a workspace or the template name is unknown.

## See also

[`open`](/cli/open) · [`new`](/cli/new) · [Workspace folders](/guide/workspaces) · [Run tests in CI](/cli/recipes#run-tests-in-ci)
