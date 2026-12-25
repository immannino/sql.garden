# sqlgarden test

Run a workspace's test nodes.

Tests set to run on a Postgres server need [`--on`](#testing-a-postgres-server). Tests that read another database through DuckDB report an error.

## Usage

```
sqlgarden test [options] [folder]
```

## Description

Executes every test node against the workspace's saved tables (`data/*.parquet`) and query nodes marked as views, printing one status line per test. Exits with `1` if any test fails or errors, or if a workspace file can't be loaded (a test could be missing from the run), making it ready for CI and cron jobs.

### How a test passes

Assertions match the desktop app:

| `assert` | Passes when |
|---|---|
| `no_rows` | The query returns zero rows |
| `row_count` | The returned row count satisfies `operator` and `expected` |
| `scalar_equals` | The first cell of the first row satisfies `operator` and `expected` |

[Query variables](/guide/variables) take their defaults, so give each one in a test a `-- param:` default.

Any `schedule:` field on a test node is ignored; scheduling is handled by CI or cron.

## Options

| Option | Description |
|---|---|
| `--canvas <folder>` | Only run tests on the specified canvas |
| `--json` | Output results as JSON; files that didn't load are listed under `errors` |
| `--on <connection>` | Run server tests on this [saved Postgres connection](/cli/connection), read-only |
| `--app-dir <path>` | The app data folder holding saved connections |

## Examples

```
$ sqlgarden test
PASS  main / Every order has items
FAIL  main / At least a million customers  (first cell 100, expected >= 1000000)
2 test(s): 1 passed, 1 failed
```

Run tests on a single canvas with JSON output:

```sh
sqlgarden test --canvas recon --json
```

Example test file under `canvases/<canvas>/nodes/`:

```yaml
# every-trade-has-a-fill.test.yml
id: t_recon_1
name: Every trade has a fill
sql: |
  SELECT t.* FROM trades t
  LEFT JOIN fills f USING (trade_id)
  WHERE f.trade_id IS NULL
assert: no_rows
```

## Testing a Postgres server

A test set to run on a Postgres server in the app has a connection with no schema:

```yaml
id: t_stuck_jobs
name: No stuck jobs
connection: {catalog: prod, schema: ""}
sql: |
  SELECT id FROM jobs WHERE state = 'running' AND started_at < now() - interval '1 hour'
assert: no_rows
```

`--on` chooses which of your saved connections runs these tests, so the same folder can check staging or production. Tests on local tables still run locally.

```sh
sqlgarden test --on staging
```

Each test is one statement in a read-only transaction. The workspace's files never choose the database, but `--on` sends it the SQL of every server test, so read a folder that isn't yours first. If the tests name more than one connection, run them a canvas at a time with `--canvas`.

## Exit status

`0` if all tests pass; `1` if any test fails or errors, or the server can't be reached, or a workspace file has an error (with `--canvas`, errors in other canvases don't count); `2` if `--canvas` or `--on` doesn't match, or the server tests name several connections; `3` if the workspace can't be read.

## See also

[`new test`](/cli/new#test) · [`lint`](/cli/lint) · [Run tests in CI](/cli/recipes#run-tests-in-ci) · [Run checks on a schedule](/cli/recipes#run-checks-on-a-schedule)
