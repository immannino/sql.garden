# sqlgarden new

Add a query, note, test, chart or canvas to a workspace.

## Usage

```
sqlgarden new query  [options] <name>
sqlgarden new note   [options] <name>
sqlgarden new test   [options] <name>
sqlgarden new chart  [options] <name>
sqlgarden new canvas <name>
```

## Description

Each node is a file in a canvas's `nodes/` folder. `new` writes that file with a new id and prints its path. It also adds the node to the end of the canvas's order, so nodes you add one after another stack in that order. If the workspace is open, the app places the node below the others within a second; otherwise it does the next time it opens the workspace.

A node goes on the canvas whose folder you're in, or the one `--canvas` names; otherwise on the workspace's active canvas. `new canvas` adds a canvas (a tab in the app) after the others.

## Options

All node kinds take:

| Option | Description |
|---|---|
| `--canvas <folder>` | The canvas folder to add it to, such as `main` |

### query

| Option | Description | Default |
|---|---|---|
| `--sql <sql>` | The query | `SELECT 1` |
| `--view` | Make it a view other queries can select from | |

### note

| Option | Description | Default |
|---|---|---|
| `--text <markdown>` | The note's Markdown | a heading with the name |

### test

| Option | Description | Default |
|---|---|---|
| `--sql <sql>` | The query to check (required) | |
| `--assert <mode>` | `no_rows`, `row_count` or `scalar_equals` (see [`test`](/cli/test#how-a-test-passes)) | `no_rows` |
| `--operator <op>` | `==`, `>=`, `<=`, `>` or `<`, for `row_count` and `scalar_equals` | `==` |
| `--expected <number>` | The number to compare with, for `row_count` and `scalar_equals` | `0` |

### chart

| Option | Description | Default |
|---|---|---|
| `--source <query>` | The query to chart, by name or id (required) | |
| `--type <type>` | `barY`, `barX`, `lineY`, `areaY`, `dot`, `pie`, `table`, … | `barY` |
| `-x <column>` | The x column | |
| `-y <column>` | The y column | |

## Examples

```sh
sqlgarden new query "Big orders" --sql "SELECT * FROM orders WHERE amount > 400"
sqlgarden new query "Clean orders" --view --sql "SELECT * FROM orders WHERE amount IS NOT NULL"
sqlgarden new note "Read me" --text "# Orders"
sqlgarden new chart "Revenue" --source "Revenue by region" --type barY -x region -y revenue
sqlgarden new canvas "Recon"
```

Tests, one of each kind:

```sh
sqlgarden new test "No negative amounts" --sql "SELECT * FROM orders WHERE amount < 0"
sqlgarden new test "Exactly four regions" --sql "SELECT DISTINCT region FROM orders" \
  --assert row_count --expected 4
sqlgarden new test "At least 1,000 orders" --sql "SELECT count(*) FROM orders" \
  --assert scalar_equals --operator ">=" --expected 1000
```

Put a test on another canvas:

```sh
sqlgarden new test "Every trade has a fill" --canvas recon --sql "
  SELECT t.* FROM trades t LEFT JOIN fills f USING (trade_id) WHERE f.trade_id IS NULL"
```

## Exit status

`0` on success; `2` for a missing name or option, an unknown canvas, or a chart source that doesn't match exactly one query.

## See also

[`run`](/cli/run) · [`test`](/cli/test) · [Nodes](/guide/nodes) · [Add queries and tests from a script](/cli/recipes#add-queries-and-tests-from-a-script)
