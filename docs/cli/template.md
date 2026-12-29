# sqlgarden template

Validate a template folder's metadata, layout, canvas nodes, SQL, and tests.

## Usage

```
sqlgarden template check [options] <folder>
```

## Description

`sqlgarden template check` validates a template folder and reports every issue it finds rather than stopping at the first error:

1. Parses `template.json` and `canvas.json` strictly so unknown fields and typos fail validation.
2. Verifies folder layout: only `template.json`, `canvas.json`, an optional `README.md`, and CSV files referenced by `canvas.json` `tables` or `template.json` `webData` `sample` entries are allowed. Subdirectories, symlinks, `..` path segments, and absolute paths are rejected. Total folder size cannot exceed 5 MB.
3. Validates node types and references. Allowed node types are `query`, `chart`, `markdown`, `section`, `test`, `exercise`, and `data`; `ingest` and unknown types are rejected.
4. Loads all local and `webData` sample CSVs into a fresh in-memory DuckDB instance with external access and extension installing and loading disabled and configuration locked (`SET lock_configuration=true`), then runs every query, inline chart SQL, exercise `referenceSql`, and test node. [Query variables](/guide/variables) take their defaults, so each needs one. No network requests are made.

To open a template folder in the desktop app, see [Templates](/guide/templates).

## Template format

A template folder contains:

| File | Required | Purpose |
|---|---|---|
| `template.json` | yes | Template metadata and optional remote dataset declarations |
| `canvas.json` | yes | Local CSV table declarations and canvas nodes |
| `README.md` | no | Optional documentation for the template |
| `*.csv` | as referenced | Local table CSVs and small sample CSVs for `webData` tables |

All files must sit at the top level of the folder (no subdirectories or symlinks), with a combined size of at most 5 MB.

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
| `title` | yes | Non-empty string, up to 80 characters |
| `description` | yes | Non-empty string, up to 300 characters |
| `author` | yes | Non-empty string |
| `license` | yes | Non-empty string |
| `tags` | no | 0–8 non-empty lowercase strings |
| `webData` | no | Array of remote table entries (`table`, `url`, `format`, `sample`) |

Unknown fields in `template.json` or any `webData` entry fail validation.

Each `webData` entry specifies:

- `table`: Unique table name (cannot duplicate a table in `canvas.json` `tables`).
- `url`: An `https` URL with a DNS hostname (no IP addresses, `localhost`, embedded credentials, or explicit port).
- `format`: `csv`, `json`, or `parquet`.
- `sample`: Local `.csv` filename in the template folder. `template check` loads this sample instead of fetching `url`.

### `canvas.json`

`canvas.json` matches the built-in sample canvas schema:

- `tables`: Array of `{ file, name, nodeId, x, y }` entries, where each `file` is a `.csv` in the folder and each `name` is a unique DuckDB table name.
- `nodes`: Array of node definitions. Allowed `type` values are `query`, `chart`, `markdown`, `section`, `test`, `exercise`, and `data`. `ingest` and unknown fields are rejected.

- `views`: Optional named [documents and dashboards](/guide/document-view#named-views), up to 20. Each has a unique `id`, a `name` and `cards`: the `nodeId`s it shows, in order. `kind: "dashboard"` makes a dashboard; `show` (`"result"` or `"sql"` by card), `beside` (cards sharing a row with the one before), `widths` (3 to 12 columns of 12 by card) and `every` (30, 60 or 300 seconds) are optional.

```json
"views": [
  { "id": "summary", "name": "Summary", "kind": "dashboard",
    "cards": ["net_worth_chart", "net_chart"], "beside": ["net_chart"] }
]
```

Templates with `views` need the release of sql.garden after 0.13.0.

- `explore`: Optional Explore tabs the template opens with, up to 8. Each has a `name`, an optional `dashboard` (`true` opens it view-only) and `rows`: lists of `nodeId`s of `query` or `chart` nodes, up to 24 in a tab, shown side by side in each row.

```json
"explore": [
  { "name": "Dashboard", "dashboard": true,
    "rows": [["balance_sheet", "net_worth_chart"], ["income_statement", "net_chart"]] }
]
```

Templates with `explore` need sql.garden 0.10.0 or later.

During validation, every `query` node's `sql`, every inline `chart` node's `sql`, and every `exercise` check's `referenceSql` must execute cleanly, and every `test` node must pass (`no_rows`, `row_count`, or `scalar_equals`).

## Options

| Option | Description |
|---|---|
| `--json` | Output results as JSON |

## Examples

```
$ sqlgarden template check ./personal-finance
./personal-finance: valid (2 table(s), 12 node(s), 1 test(s))
```

When issues are found, all of them are reported at once:

```
$ sqlgarden template check ./broken-template
ERROR   template.json: unknown field "titel"
ERROR   template.json: webData[0].url: must use https (got "http")
ERROR   canvas.json: query "Monthly Cash Flow" (q_cf): Catalog Error: Table with name missing_tbl does not exist!
./broken-template: 3 problem(s)
```

JSON output for CI:

```sh
sqlgarden template check --json ./personal-finance
```

## Exit status

| Code | Meaning |
|---|---|
| `0` | Template is valid |
| `1` | One or more validation, SQL, or test errors were found |
| `2` | Usage error (missing or extra arguments, unknown flag, or `<folder>` is missing / not a directory) |

## See also

[`lint`](/cli/lint) · [`test`](/cli/test) · [`audit`](/cli/audit)
