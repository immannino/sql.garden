# sqlgarden test

Run a workspace's test nodes.

A test card set to run against a connection is reported as an error: `sqlgarden` doesn't connect to databases.

## Usage

```
sqlgarden test [options] [folder]
```

## Description

Runs every **test node** against the workspace's saved tables (`data/*.parquet`) and its queries marked as views, and prints one line per test. It exits with `1` if any test fails or errors, so it fits CI and cron.

### How a test passes

A test passes or fails just as it does in the app:

| `assert` | Passes when |
|---|---|
| `no_rows` | the query returns no rows |
| `row_count` | the number of rows satisfies `operator` and `expected` |
| `scalar_equals` | the first cell of the first row satisfies `operator` and `expected` |

A test's `schedule:` is ignored here: cron or CI decides when `test` runs.

## Options

| Option | Description |
|---|---|
| `--canvas <folder>` | Only run the tests on this canvas |
| `--json` | Print results as JSON |

## Examples

```
$ sqlgarden test
PASS  main / Every order has items
FAIL  main / At least a million customers  (first cell 100, expected >= 1000000)
2 test(s): 1 passed, 1 failed
```

Only one canvas, as JSON:

```sh
sqlgarden test --canvas recon --json
```

A test file, as you or an agent might write it in `canvases/<canvas>/nodes/`:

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

## Exit status

`0` if every test passes; `1` if any fails or errors; `2` if `--canvas` names no canvas; `3` if the workspace can't be read.

## See also

[`new test`](/cli/new#test) · [`lint`](/cli/lint) · [Run tests in CI](/cli/recipes#run-tests-in-ci) · [Run checks on a schedule](/cli/recipes#run-checks-on-a-schedule)
