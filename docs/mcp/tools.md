# MCP Tool Reference

All tools are served over MCP at `http://127.0.0.1:37421/mcp`.

::: tip Canvas IDs
Most node-creation and import tools accept an optional `canvas_id` parameter. Omit it to target the active canvas, or pass an ID from `list_canvases` to write to a specific tab.
:::

::: tip Workspaces
Every tool except `list_workspaces` accepts an optional `workspace` parameter: the name of an open workspace, its folder path, or `app` for the app's local canvases. Omit it to target the last active window. Passing an unknown workspace returns an error without making changes. See [`list_workspaces`](#list-workspaces).
:::

---

## Data tools

### `list_tables`
List all tables and views currently loaded in DuckDB.

_No parameters._

---

### `run_query`
Execute a SQL query and return the results.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `sql` | string | ✓ | SQL to execute |

`NaN` and infinite numbers are returned as the text `NaN`, `+Inf` and `-Inf`.

Mutations on saved tables (`INSERT`, `UPDATE`, `DELETE`, `ALTER TABLE`, etc.) are persisted. `DROP TABLE` also removes the table's saved data file.

---

### `materialize_query`
Run a SQL query, persist its results as a DuckDB table, and add a corresponding data node to the canvas.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `sql` | string | ✓ | SQL to execute |
| `table_name` | string | ✓ | Name for the materialized table |
| `source_id` | string | | Query node ID to link for staleness tracking |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

## Canvas inspection

### `list_workspaces`
List all open workspaces (one per window), including name and folder path (or `app` for local storage, or a template title). The active workspace appears first and is marked `[active]`.

```
- Sales (folder: /Users/me/Sales) [active]
- app (sql.garden's own canvases)
Pass a workspace's name, path or "app" as workspace to target it.
```

_No parameters._

---

### `get_workspace`
Return storage details for the active workspace (or the specified `workspace`): `Storage: app` (local database), `Storage: folder` ([workspace folder](/guide/workspaces)), or `Storage: template` ([sandboxed template](/guide/templates)), followed by `Name:` and absolute `Path:`. For folder workspaces, agents can also read and edit files directly using the folder's `AGENTS.md` guide, and inspect non-secret connection metadata in [`connections.yml`](/guide/workspaces#connections-yml).

_No parameters._

---

### `list_workspace_connections`
List connections declared in the workspace's [`connections.yml`](/guide/workspaces#connections-yml), resolved against the active [environment](/guide/connections#environments). Output starts with `Environment: <name>` (or `none`), followed by one line per connection: alias (`alias.schema.table`), type, target (without passwords), status (`ready`, `needs` missing variables, or error), referenced variables, and `[attached]` if connected. Returns a notice when the workspace uses app-local storage.

Read-only. Connections must be attached manually by the user in the **Connections** panel.

_No parameters._

---

### `list_canvases`
Return all canvas tabs with their IDs and names. The active tab is marked `[active]`.

_No parameters._

---

### `list_canvas_nodes`
Return the cards on the canvases with their kind, ID, name, canvas ID, and (when targeting a database connection) `connection` and `connection_schema`. On a canvas whose [order was arranged](/guide/document-view#card-order) in the sidebar, cards are listed in that order, and new ones go last.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | | Filter to a specific canvas tab; omit to list across all canvases |

---

## Explore

### `add_explore_tab`
Show cards together in an [Explore](/guide/explore) tab: queries, charts, notes, tables, tests, exercises and imports (not sections). Create the cards first, on one canvas. A tab with the same name that only shows cards is replaced; otherwise the new tab gets a number after its name. The tab is saved with the canvases: in a workspace folder, as a file in `explore/`.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Tab name |
| `rows` | string[][] | ✓ | Rows of card ids, top to bottom; cards in a row sit side by side. Up to 24 cards, each once |
| `dashboard` | boolean | | Open the tab view-only, as a dashboard |

---

## Views

[Named views](/guide/document-view#named-views) show a canvas's cards as a document or a dashboard.

### `list_views`
List the named views: each one's kind, name, canvas ID and rows of card IDs.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | | Only the views of this canvas |

### `add_view`
Make a view from cards. A view with the same name on the canvas is replaced, so call it again to change one.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | View name |
| `rows` | string[][] | | Rows of card IDs, top to bottom; up to 4 cards in a row sit side by side. Needed unless `follows_section` is given |
| `follows_section` | string | | A section's ID: the view shows what's in it, including cards added later |
| `kind` | string | | `document` (default) or `dashboard` |
| `canvas_id` | string | | Canvas the view belongs to (default: the one holding the cards) |

### `remove_view`
Delete a view. Its cards stay on the canvas.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | View name |
| `canvas_id` | string | | Canvas the view belongs to |

---

## Canvas tab management

### `create_canvas`
Create a new canvas tab and switch to it.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | | Display name for the new tab (default: `New Canvas`) |

Returns the new canvas ID in the response text for use in subsequent calls.

---

### `rename_canvas`
Rename an existing canvas tab.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | ✓ | ID from `list_canvases` |
| `name` | string | ✓ | New display name |

---

### `switch_canvas`
Switch the active canvas tab.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | ✓ | ID from `list_canvases` |

---

### `remove_canvas`
Delete a canvas tab and all of its nodes.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | ✓ | ID from `list_canvases` |

---

## Node creation

Node-creation tools return the new node's ID: `mcp_` followed by the lowercased name with non-alphanumeric characters replaced by `_` (for example, `Daily Temps` → `mcp_daily_temps`). Unnamed nodes receive a random ID such as `mcp_node_3f9a1c2e`.

### `add_query_node`
Add a SQL query node to the canvas. The SQL may use [query variables](/guide/variables); declare a default for each with a `-- param:` comment, since the user types other values in the app.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Display label for the node |
| `sql` | string | ✓ | SQL query body |
| `connection` | string | | Attached database alias to run against without table prefixes. Omit for local DuckDB tables (desktop only) |
| `connection_schema` | string | | Target schema (default: `main`; typically `public` for Postgres). Pass `""` to run natively on the Postgres server |
| `as_table` | boolean | | With a server query (`connection_schema: ""`), also load the full result into an in-memory DuckDB table named after the node |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

Returns a node ID that can be passed as `source_id` to `add_chart_node`.

---

### `add_chart_node`
Add a chart node visualizing query results or rendering a Mermaid diagram.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Display label |
| `chart_type` | string | ✓ | Chart type (see table below) |
| `x_column` | string | | X-axis column (or label column for `pie`/`donut`). The table below says which types need it |
| `y_column` | string | | Y-axis column (or value column for `pie`/`donut`). The table below says which types need it |
| `source_id` | string | | Source query or data node ID (omit for `mermaid`) |
| `sql` | string | | Inline SQL alternative to `source_id` (omit for `mermaid`) |
| `color_column` | string | | Column for color grouping (or flow weight for `sankey`) |
| `label_column` | string | | Column for point labels |
| `mermaid_code` | string | | Mermaid diagram syntax (required when `chart_type` is `mermaid`; omit `sql` and `source_id`) |
| `matrix_columns` | string[] | | Ordered list of 2+ numeric columns to plot pairwise (required when `chart_type` is `scatter-matrix`) |
| `chart_label` | string | | Caption under a `number` chart's value |
| `true_text`, `false_text` | string | | `boolean`: badge text (default `True` / `False`) |
| `true_color`, `false_color` | string | | `boolean`: badge colour as `#rrggbb` |
| `conditions` | object[] | | `conditional`: rules `{ match, label, color }`, checked top to bottom. `match` is a comparison (`>`, `>=`, `<`, `<=`, `!=`, `= N`), `contains X`, `starts X`, `ends X`, an exact value, or `*` |
| `table_columns` | object[] | | `table`: per column `{ column, label, hidden, format, decimals, currency_symbol, compact, date_pattern, align }`. A `number` chart is formatted by the entry for its value column (`y_column`). `compact` shortens large numbers and amounts (`1.2M`). `format` is `auto`, `number`, `currency`, `percent`, `date` or `text`; `date_pattern` is `date`, `datetime`, `iso`, `us`, `eu` or `relative`; `align` is `left`, `center` or `right` |
| `connection` | string | | Attached database alias for inline SQL. Omit for local tables (desktop only) |
| `connection_schema` | string | | Target schema (default: `main`; typically `public` for Postgres). Pass `""` to run natively on the Postgres server |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

**Chart types:**

| `chart_type` | Label | Columns needed |
|--------------|-------|----------------|
| `barY` | Bar (vertical) | X: category or time · Y: numeric |
| `barX` | Bar (horizontal) | X: numeric · Y: category |
| `lineY` | Line | X: time or sequential · Y: numeric |
| `areaY` | Area | X: time or sequential · Y: numeric |
| `dot` | Scatter | X: numeric · Y: numeric |
| `cell` | Cell grid | X: category · Y: category · Color: numeric |
| `pie` | Pie | X: label column · Y: value column |
| `donut` | Donut | X: label column · Y: value column |
| `histogram` | Histogram | X: numeric column to bin |
| `boxplot` | Box plot | Y: numeric · X: optional category (group) |
| `sankey` | Sankey | X: source column · Y: target column · Color: value column (optional) |
| `waterfall` | Waterfall | X: category · Y: numeric (positive = gain, negative = loss) |
| `heatmap` | Heatmap | X: numeric · Y: numeric (2D density) |
| `scatter-matrix` | Scatter matrix | `matrix_columns`: two or more numeric columns |
| `number` | Big number | Y: value column (first row) |
| `boolean` | Status badge | Y: value column (first row) |
| `conditional` | Conditional | Y: value column (first row) · rules evaluated top-to-bottom |
| `mermaid` | Mermaid diagram | None; pass syntax in `mermaid_code` |
| `table` | Table | None; renders all returned columns |

---

### `add_markdown_node`
Add a Markdown note node.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Title shown in the node header |
| `content` | string | ✓ | Markdown body |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

### `add_section`
Add a named section container behind other nodes for visual grouping.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Section label |
| `width` | number | | Width in canvas pixels (default: `400`) |
| `height` | number | | Height in canvas pixels (default: `300`) |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

### `add_ingest_node`
Add a Generator or Ingestion node that produces or fetches data on a schedule.

- **Generator mode** runs a DML SQL statement (`INSERT`, `UPDATE`, etc.) against DuckDB on a timer, useful for synthetic streams or simulations using functions like `now()`, `random()`, and `gen_random_uuid()`.
- **Ingestion mode** fetches a URL on a schedule and appends to or replaces a target table. Desktop only (fetches server-side in Go to avoid browser CORS limits).

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Display label |
| `mode` | string | | `generator` or `ingestion` (default: `generator`) |
| `sql` | string | | Generator mode: DML SQL executed on each tick |
| `url` | string | | Ingestion mode: URL to fetch (CSV, Parquet, or JSON) |
| `target_table` | string | | Ingestion mode: destination DuckDB table |
| `conflict_mode` | string | | `append` or `replace` (default: `append`) |
| `interval` | number | | Interval in seconds; fractional values supported (for example, `0.25` = 250 ms). `0` = manual only |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

### `add_exercise_node`
Add an interactive SQL exercise node with a prompt, starter SQL, and optional chain link (`next_id`). Validation checks (`set_match`, `row_count`, `non_empty`, `no_nulls`, `column_value`, `column_exists`, `sql_pattern`) are configured in the node's Edit mode after creation.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Node name (for example, `ex1_select_basics`), used to derive a stable ID |
| `sql` | string | | Starter SQL shown in the student's editor (for example, `SELECT ??? FROM products`) |
| `prompt` | string | | Markdown instructions for the exercise |
| `success_text` | string | | Markdown revealed when all checks pass |
| `next_id` | string | | Node ID of the next exercise; displays a **Next →** button on pass |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

**Example:**
```json
{
  "name": "ex1_select_all",
  "sql": "SELECT ??? FROM products",
  "prompt": "Write a SELECT query that returns **all rows** from the `products` table.",
  "success_text": "`SELECT *` returns every column. You can also list columns explicitly.",
  "next_id": "mcp_ex2_where_clause"
}
```

---

### `add_test_node`
Add a test node that validates a SQL query manually or on a timer (for data quality assertions, row count guards, or freshness checks).

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | ✓ | Display label |
| `sql` | string | | SQL returning rows that violate the rule. Passes when zero rows are returned; other assertion modes can be configured in the app |
| `interval` | number | | Auto-run interval in seconds (`0` = manual only, default) |
| `connection` | string | | Attached database alias to run against without table prefixes. Omit for local tables (desktop only) |
| `connection_schema` | string | | Target schema (default: `main`; typically `public` for Postgres). Pass `""` to run natively on the Postgres server |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

**Example:**
```json
{
  "name": "no_negative_amounts",
  "sql": "SELECT * FROM orders WHERE amount < 0",
  "interval": 60
}
```

---

## Node manipulation

### `update_query_node`
Replace an existing query node's SQL and optionally rename it in place.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| `sql` | string | ✓ | New SQL query |
| `name` | string | | New display name (omit to keep current) |

---

### `update_chart_node`
Change an existing chart. Only the parameters you give change.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| any of `add_chart_node`'s settings | | | `name`, `chart_type`, `sql` or `source_id`, the column parameters, `connection`, `connection_schema` and the display settings. Give at least one |

---

### `update_markdown_node`
Change a note's text or label.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| `content` | string | | New markdown, replacing the old |
| `name` | string | | New label. Give `content`, `name` or both |

---

### `remove_node`
Remove one card. Table and data cards hold data and can't be removed this way.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |

**⌘Z** brings the card back if it was on the canvas on screen. A card removed from another canvas can't be undone.

---

### `rename_column`
Rename a column of a table inside sql.garden. Tables in connected databases can't be changed. SQL in cards isn't rewritten.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `table` | string | ✓ | Table name, from `list_tables` |
| `column` | string | ✓ | The column's current name |
| `new_name` | string | ✓ | Its new name |

---

### `set_column_type`
Change the type of a column of a table inside sql.garden. Text read as a number loses currency signs, `%`, commas and spaces; anything else that isn't a number is an error.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `table` | string | ✓ | Table name, from `list_tables` |
| `column` | string | ✓ | Column name |
| `type` | string | ✓ | `VARCHAR`, `DOUBLE`, `DECIMAL(18,2)`, `BIGINT`, `DATE`, `TIMESTAMP` or `BOOLEAN` |

---

### `move_node`
Move a node to new canvas coordinates.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| `x` | number | ✓ | New X coordinate (canvas units) |
| `y` | number | ✓ | New Y coordinate (canvas units) |

---

### `resize_node`
Set explicit dimensions for a node. Nodes auto-size to fit their content until resized; calling `resize_node` locks the node to the given dimensions, matching a manual resize in the app.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| `width` | number | ✓ | New width in canvas pixels |
| `height` | number | ✓ | New height in canvas pixels |

---

### `set_node_color`
Set the accent color of a node's header.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |
| `color` | string | ✓ | Hex color (for example, `#18b569`) |

---

### `focus_node`
Pan and zoom the viewport to center on a node.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `node_id` | string | ✓ | ID from `list_canvas_nodes` |

---

## Import tools

A table that already has the name is replaced only once the new data has loaded, so a failed import leaves it as it was.

### `import_file`
Import a local file, or a folder of files, into DuckDB and add a table node to the canvas.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | Absolute path to a CSV, TSV, Parquet, JSON or JSONL file, or to a folder of them |
| `table_name` | string | ✓ | Target DuckDB table name |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |
| `in_place` | boolean | | For a folder: add a query card that is a view over its files, copying nothing (desktop) |

A folder becomes [one table](/guide/import#folders): its files must be of one type, columns are matched by name, and `key=value` subfolders become columns. To load them as separate tables, call `import_file` once per file.

---

### `import_url`
Fetch a remote data file from the Go backend (avoiding browser CORS limits) and load it into DuckDB.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `url` | string | ✓ | Public URL to a CSV, Parquet, or JSON file |
| `table_name` | string | ✓ | Target DuckDB table name |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

### `import_s3`
Load a file from S3, Cloudflare R2, or MinIO into DuckDB. Requires S3 credentials configured in **Settings → S3 Storage**.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `s3_url` | string | ✓ | `s3://bucket/path/to/file.parquet` |
| `table_name` | string | ✓ | Target DuckDB table name |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

### `import_csv_data`
Import raw CSV text directly as a DuckDB table without writing a file first.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `csv_text` | string | ✓ | Raw CSV content (header row required) |
| `table_name` | string | ✓ | Target DuckDB table name |
| `canvas_id` | string | | Target canvas tab (default: active canvas) |

---

## Canvas utilities

### `fit_view`
Adjust viewport zoom and pan.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `mode` | string | | `fit` = fit all nodes in view (default) · `reset` = reset zoom to 100% |

---

### `run_canvas`
Rerun every query, inline chart, and test node on a canvas (equivalent to **Run All** in the app). Useful after imports, materializations, or environment switches. Ingest nodes are skipped. Results render in the canvas nodes; call `run_query` to inspect data directly.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | | Target canvas tab (default: active canvas; switches to the tab if not active) |

---

### `clear_canvas`
Remove all nodes from a canvas without dropping DuckDB tables.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `canvas_id` | string | | Target canvas tab (default: active canvas) |
