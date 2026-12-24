# sqlgarden test

Run a workspace's test nodes.

Test nodes configured to run against an external database connection report an error because `sqlgarden` doesn't open database connections.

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

## Exit status

`0` if all tests pass; `1` if any test fails or errors, or a workspace file has an error (with `--canvas`, errors in other canvases don't count); `2` if `--canvas` doesn't match a canvas; `3` if the workspace can't be read.

## See also

[`new test`](/cli/new#test) · [`lint`](/cli/lint) · [Run tests in CI](/cli/recipes#run-tests-in-ci) · [Run checks on a schedule](/cli/recipes#run-checks-on-a-schedule)
