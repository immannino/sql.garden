# sqlgarden template

Validate a template folder: its metadata, files, canvas nodes, SQL and tests.

## Usage

```
sqlgarden template check [options] <folder>
```

## Description

`sqlgarden template check` validates a template folder and reports every problem it finds, rather than stopping at the first:

1. Parses `template.json` and `canvas.json` strictly — unknown fields are errors, so typos are caught.
2. Checks the folder layout: only `template.json`, `canvas.json`, an optional `README.md`, and the CSV files named by `canvas.json` `tables` or `template.json` `webData` `sample` entries are allowed. Subfolders, symlinks, `..` segments, and absolute paths are rejected. Total folder size must be at most 5 MB.
3. Checks canvas node kinds and references. Allowed kinds are `query`, `chart`, `markdown`, `section`, `test`, `exercise` and `data`; `ingest` and unknown kinds are errors.
4. Loads all table CSVs (both `canvas.json` `tables` and `webData` `sample` CSVs) into a fresh in-memory DuckDB instance, disables external access (`SET enable_external_access=false`) and locks configuration (`SET lock_configuration=true`), then runs every query, inline chart SQL and exercise `referenceSql`, and checks that every test node passes. Nothing uses the network.

The desktop app opens a template folder with [File → Open Template Folder…](/guide/templates).

## Template format

A template folder contains:

| File | Required | Purpose |
|---|---|---|
| `template.json` | yes | Template metadata and optional remote dataset declarations |
| `canvas.json` | yes | Local CSV tables and canvas nodes |
| `README.md` | no | Documentation for the template |
| `*.csv` | as referenced | Local table CSVs and small sample CSVs for `webData` tables |

All files must sit directly in the folder (no subfolders or symlinks), and the combined size of every file in the folder must not exceed 5 MB.

### `template.json`

```json
{
  "version": 1,
  "title": "Personal Finance",
  "description": "A year of transactions categorized with pattern rules.",
  "author": "Your Name",
  "license": "CC-BY-4.0",
  "tags": ["finance", "budgeting"],
  "webData": [
    {
      "table": "exchange_rates",
      "url": "https://data.example.org/rates.parquet",
      "format": "parquet",
      "sample": "exchange_rates_sample.csv"
    }
  ]
}
```

| Field | Required | Rules |
|---|---|---|
| `version` | yes | Must be `1` |
| `title` | yes | Non-empty string, at most 80 characters |
| `description` | yes | Non-empty string, at most 300 characters |
| `author` | yes | Non-empty string |
| `license` | yes | Non-empty string |
| `tags` | no | 0–8 non-empty lowercase strings |
| `webData` | no | Array of remote table entries (`table`, `url`, `format`, `sample`) |

Unknown fields in `template.json` or in any `webData` entry are errors.

Each `webData` entry specifies:

- `table`: unique table name. A table may appear in `webData` or in `canvas.json` `tables`, never both.
- `url`: an `https` URL with a DNS host name — no IP addresses, `localhost`, credentials, or explicit port.
- `format`: `csv`, `json` or `parquet`.
- `sample`: a `.csv` file name in the template folder. `template check` loads this local CSV into the table instead of fetching `url`.

### `canvas.json`

`canvas.json` has the same shape as the built-in sample canvases:

- `tables`: array of `{ file, name, nodeId, x, y }` entries, where each `file` is a `.csv` in the folder and each `name` is a unique DuckDB table name.
- `nodes`: array of node definitions. Allowed `type` values are `query`, `chart`, `markdown`, `section`, `test`, `exercise` and `data`. `ingest` is rejected. Unknown fields are errors.

During SQL checks, every `query` node's `sql`, every inline `chart` node's `sql`, and every `exercise` check's `referenceSql` must execute cleanly, and every `test` node must pass (`no_rows`, `row_count`, or `scalar_equals`).

## Options

| Option | Description |
|---|---|
| `--json` | Print results as JSON |

## Examples

```
$ sqlgarden template check ./personal-finance
./personal-finance: valid (2 table(s), 12 node(s), 1 test(s))
```

When problems are found, every problem is listed:

```
$ sqlgarden template check ./broken-template
ERROR   template.json: unknown field "titel"
ERROR   template.json: webData[0].url: must use https (got "http")
ERROR   canvas.json: query "Monthly Cash Flow" (q_cf): Catalog Error: Table with name missing_tbl does not exist!
./broken-template: 3 problem(s)
```

Machine-readable output for CI:

```sh
sqlgarden template check --json ./personal-finance
```

## Exit status

| Code | Meaning |
|---|---|
| `0` | The template is valid |
| `1` | One or more validation, SQL, or test problems were found |
| `2` | Wrong usage (missing or extra arguments, unknown option, or `<folder>` does not exist / is not a directory) |

## See also

[`lint`](/cli/lint) · [`test`](/cli/test) · [`audit`](/cli/audit)
