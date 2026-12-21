# sqlgarden init

Create a workspace in a folder.

## Usage

```
sqlgarden init [options] [folder]
```

## Description

Makes the folder a [workspace](/guide/workspaces) with one canvas, Main, and the files every workspace has: `garden.yml`, `AGENTS.md` and `.gitignore`. The folder defaults to the current one and is created if needed. Files already in it are left alone. It refuses a folder that's already a workspace.

A template adds a starting point:

| Template | What you get |
|---|---|
| `blank` | An empty canvas (the default) |
| `sample` | An `orders` table in `data/`, with a note, a query, a chart of the query and a test that passes |
| `ci` | A GitHub Actions workflow (`.github/workflows/sqlgarden.yml`) that runs `lint` and `test` on every push, with `data/` kept in git so the tests have their tables |
| `f1` | F1 2023 Season: drivers, teams, races and results across all 22 rounds |
| `markets` | Stock Markets: daily OHLCV prices for 10 tickers (2020–2024) |
| `economy` | Macroeconomics: monthly US economic indicators (2014–2024) |
| `ecommerce` | E-commerce: users, products, orders and line items across 12 months |
| `weather` | Global Weather: daily temperature, precipitation and conditions for five cities (2021–2023) |
| `finance` | Personal Finance: a year of transactions, categorization rules and a test that catches unmatched transactions |

The six dataset templates (`f1`, `markets`, `economy`, `ecommerce`, `weather` and `finance`) write their tables as Parquet files in `data/` and a canvas with the same notes, queries, charts, tests and sections as **File → Open Sample…** in the app.

## Options

| Option | Description | Default |
|---|---|---|
| `--name <name>` | Workspace name, shown in the app | the folder name |
| `-t`, `--template <name>` | `blank`, `sample`, `ci`, `f1`, `markets`, `economy`, `ecommerce`, `weather` or `finance` | `blank` |
| `--open` | Open it in the desktop app afterwards, as [`open`](/cli/open) does | |
| `--app <path>` | The app to open it with (with `--open`); also `SQLGARDEN_APP` | |

## Examples

Make the current folder a workspace:

```sh
mkdir recon && cd recon
sqlgarden init
```

Create a workspace to try things out, and open it:

```sh
sqlgarden init ~/sql.garden/shop --template sample --open
```

Create a workspace from a built-in sample dataset and run its tests:

```sh
sqlgarden init ~/sql.garden/finance --template finance
sqlgarden test ~/sql.garden/finance
```

Start a workspace whose tests run in GitHub Actions:

```sh
sqlgarden init analytics --name "Analytics" --template ci
cd analytics && git init && git add . && git commit -m "Start the analytics workspace"
```

## Exit status

`0` on success; `2` if the folder is already a workspace or the template is unknown.

## See also

[`open`](/cli/open) · [`new`](/cli/new) · [Workspace folders](/guide/workspaces) · [Run tests in CI](/cli/recipes#run-tests-in-ci)
