# sqlgarden new

Add a query, note, test, chart, or canvas to a workspace.

## Usage

```
sqlgarden new query  [options] <name>
sqlgarden new note   [options] <name>
sqlgarden new test   [options] <name>
sqlgarden new chart  [options] <name>
sqlgarden new canvas <name>
```

## Description

Writes a new node file with a generated ID under the target canvas's `nodes/` directory, prints its path, and appends it to the canvas's `order` list so sequentially added nodes stack cleanly. If the workspace is open in the desktop app, the new node appears below existing nodes within a second; otherwise it's laid out on next open.

Target canvas resolution: `--canvas` if passed, otherwise the canvas directory you're currently in, or the workspace's active canvas. `new canvas` appends a new canvas tab to the workspace.

## Options

Shared across all node subcommands:

| Option | Description |
|---|---|
| `--canvas <folder>` | Target canvas folder (for example, `main`) |

### query

| Option | Description | Default |
|---|---|---|
| `--sql <sql>` | SQL query body | `SELECT 1` |
| `--view` | Register the query as a DuckDB view for downstream queries | |

### note

| Option | Description | Default |
|---|---|---|
| `--text <markdown>` | Markdown body | Heading with the node name |

### test

| Option | Description | Default |
|---|---|---|
| `--sql <sql>` | SQL query to validate (required) | |
| `--assert <mode>` | `no_rows`, `row_count`, or `scalar_equals` (see [`test`](/cli/test#how-a-test-passes)) | `no_rows` |
| `--operator <op>` | `==`, `>=`, `<=`, `>`, or `<` (for `row_count` and `scalar_equals`) | `==` |
| `--expected <number>` | Expected value (for `row_count` and `scalar_equals`) | `0` |

### chart

| Option | Description | Default |
|---|---|---|
| `--source <query>` | Source query node name or ID, on the same canvas as the chart (required, except for `mermaid`) | |
| `--type <type>` | Chart type (`barY`, `barX`, `lineY`, `areaY`, `dot`, `pie`, `table`, etc.) | `barY` |
| `-x <column>` | X-axis column | |
| `-y <column>` | Y-axis column | |
| `--color-column <column>` | Column to color by | |
| `--label-column <column>` | Column to label points with | |
| `--matrix <column>` | A column of a `scatter-matrix`; repeat for two or more | |
| `--mermaid <source>` | Mermaid diagram for `--type mermaid` | |
| `--settings <json>` | Other display settings, with the names [`add_chart_node`](/mcp/tools#add-chart-node) uses: `chart_label`, `true_text`, `false_text`, `true_color`, `false_color`, `conditions`, `table_columns` | |

## Examples

```sh
sqlgarden new query "Big orders" --sql "SELECT * FROM orders WHERE amount > 400"
sqlgarden new query "Clean orders" --view --sql "SELECT * FROM orders WHERE amount IS NOT NULL"
sqlgarden new note "Read me" --text "# Orders"
sqlgarden new chart "Revenue" --source "Revenue by region" --type barY -x region -y revenue
sqlgarden new chart "Health" --source "Error rate" --type conditional -y rate \
  --settings '{"conditions":[{"match":"< 1","label":"OK","color":"#10b981"},{"match":"*","label":"Check"}]}'
sqlgarden new canvas "Recon"
```

One test of each assertion mode:

```sh
sqlgarden new test "No negative amounts" --sql "SELECT * FROM orders WHERE amount < 0"
sqlgarden new test "Exactly four regions" --sql "SELECT DISTINCT region FROM orders" \
  --assert row_count --expected 4
sqlgarden new test "At least 1,000 orders" --sql "SELECT count(*) FROM orders" \
  --assert scalar_equals --operator ">=" --expected 1000
```

Add a test to a specific canvas:

```sh
sqlgarden new test "Every trade has a fill" --canvas recon --sql "
  SELECT t.* FROM trades t LEFT JOIN fills f USING (trade_id) WHERE f.trade_id IS NULL"
```

## Exit status

`0` on success; `2` for a missing name or option, unknown canvas, chart type or setting, or a chart `--source` that doesn't match exactly one query on its canvas.

## See also

[`run`](/cli/run) · [`test`](/cli/test) · [Nodes](/guide/nodes) · [Add queries and tests from a script](/cli/recipes#add-queries-and-tests-from-a-script)
