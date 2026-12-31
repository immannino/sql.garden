# Nodes

Everything on the canvas is a node. You can move, resize, color, and connect nodes freely.

## Query node

A query node pairs a SQL editor with an inline results table.

- **Run:** Press `⌘ Enter` (macOS) or `Ctrl Enter` (Windows/Linux).
- **View:** Click **View** in the node's footer to expose the query as a DuckDB view named after the node, so downstream queries can select from it (`SELECT * FROM "my_node_name"`).
- **Variables:** `@name` or `$1` in the SQL adds a box for its value. See [Query variables](/guide/variables).
- **Run on open:** Queries that only read execute automatically when you open a canvas, so results stay up to date. A query that writes (`INSERT`, `UPDATE`, `DELETE`, `CREATE` and the like), and a chart of it, waits until you press **Run** or **Run All**.
- **Auto-refresh:** Pick an interval (5 s to 30 min) in the node's footer to rerun the query on a timer. Timers keep running even when the node is scrolled off-screen.

### Results table

Both the inline **Results** tab and the full-screen view share the same interactive results table:

- **Sort:** Click a column header to cycle ascending, descending, and off. Numbers and dates sort by value, with `NULL` values last.
- **Filter:** Click the filter icon in the results bar to open per-column text filters.
- **Pivot:** Click **Pivot** in the results bar to reshape loaded rows by row fields, an optional column field (capped at 50 distinct values, with any remaining values grouped into **Other**), a value field, and an aggregate (`count`, `sum`, `avg`, `min`, `max`), with optional row and column totals. Click **Copy DuckDB PIVOT SQL** to copy a DuckDB `PIVOT` query for the full dataset.
- **Copy cell:** Click any cell (or move focus with the arrow keys and press `Enter` or `Space`) to copy its text value.
- **Show or hide columns:** Click the eye button to toggle column visibility with checkboxes. Exports (CSV, TSV, JSON, Markdown) always include all columns.

Sort order, column filters, hidden columns, and pivot settings apply to the rows already loaded without rewriting your SQL — when a query's results are truncated, the table notes that it is sorting, filtering, or pivoting the first N rows. They are kept as temporary view state per card (shared between the card and its full-screen view) and are not saved in the workspace.

### Run All

Click **Run All** in the toolbar (`⇧⌘R`, also in the View menu and canvas context menu) to rerun every query, chart, and test node on the active canvas. This is useful after importing new data. Ingest nodes are skipped since they write data.

Switching [environments](/guide/connections#environments) triggers **Run All** automatically after reconnecting, leaving out queries that write.

## Table node

Created when you import a file, URL, S3 object, or pasted data. Displays the table's schema (column names and types) and row count, with a **Query** button to open a query against it. A column's **⋯** button (or a right-click) opens **Profile** (rows, nulls, distinct count, min/max, mean for numbers, top 10 values, and a histogram for numbers and dates), changes its type, or deletes it, and **Edit** in the header (or **Edit Table…** on a right-click) opens the table's name, columns and types in one panel. A new type applies as is; open **Transform with SQL** when values need cleaning first. Right-click also has **Query First 100 Rows**. Double-click a column's name to rename it; if cards' SQL uses the old name, they're listed before you confirm, and their SQL isn't changed. Tables opened from the **Connections** sidebar open as query nodes instead.

## Data node

Created when you materialize a query's results with **→ Data** in a query node's footer (or via the `materialize_query` MCP tool). It shows the materialized table's schema and row count, marks itself **stale** if the source query changes, and lets you refresh it in place.

Both imported and materialized tables are persisted with your canvas and reload automatically. SQL mutations (`INSERT`, `UPDATE`, `DELETE`, `ALTER TABLE`, etc.) from query nodes, ingest nodes, or MCP tools are saved as well. `DROP TABLE` deletes the saved copy too (in a workspace folder, the file under `data/`). Note that running `BEGIN`, `DROP TABLE`, and `COMMIT` as separate statements leaves the saved copy intact. The web sandbox keeps them in the browser; see [Browser sandbox](/guide/installation#browser-sandbox).

## Chart node

Visualizes results from a linked query node or inline SQL. Pick a chart type and map columns to axes.

### Editing a chart

Click the sliders icon in a chart's header (or right-click → **Edit Chart…**) to open its settings sidebar: chart type, data source, column mappings, and type-specific options. Changes apply live on the canvas, and **⌘Z** undoes the previous edit.

The chart header also includes **Refresh** (reruns the chart's inline SQL or linked query) and **Export** (saves the chart as PNG or SVG, or exports its data as CSV, TSV, JSON, or Markdown).

For more room, click **Preview** in the sidebar (or right-click → **Edit with Preview…**). This opens the same controls beside a large preview that can fill the window or match the node's actual canvas size. Nothing changes on the canvas until you click **Apply** (**⌘S**); **Cancel** (**Esc**) discards your edits. This is especially handy for tables, Status rules, Mermaid diagrams, and charts with inline SQL.

### Plot charts

| Type | Value | Best for |
|------|-------|----------|
| Bar Y | `barY` | Vertical bars comparing values across categories or time |
| Bar X | `barX` | Horizontal bars, suited for long category names |
| Line | `lineY` | Trends over a continuous X axis (time, index); add a Color column for multiple series |
| Area | `areaY` | Filled line chart for cumulative or volume data |
| Scatter | `dot` | Correlations between two numeric columns; Color groups points |
| Cell | `cell` | Color-encoded grid across two categorical axes (heatmap) |
| Pie | `pie` | Part-to-whole comparisons with a few categories (best under 8 slices) |
| Donut | `donut` | Pie chart with a center hole displaying the total |
| Histogram | `histogram` | Distribution of a single numeric column with automatic binning |
| Box Plot | `boxplot` | Median, IQR, and outliers across groups |
| Waterfall | `waterfall` | Running totals showing how a value builds up or breaks down |
| Heatmap | `heatmap` | 2D density across numeric X and Y bins |
| Matrix | `scatter-matrix` | Pairwise scatter plots across two or more numeric columns |

### Flow charts

| Type | Value | Best for |
|------|-------|----------|
| Sankey | `sankey` | Flow volume between two sets of categories (funnels, networks). Each row is one source → target link with its weight |

### Display / stat charts

| Type | Value | Best for |
|------|-------|----------|
| Number | `number` | Single key metric displayed as a large number (first row only). **Format** shows it as a number, currency or percent (a ratio: `0.42` is 42%), with a chosen symbol and decimals, or compact (`1.2M`) |
| Badge | `boolean` | Green/red status badge driven by a boolean or truthy value |
| Status | `conditional` | Color-coded badge driven by custom match rules evaluated top-to-bottom |

### Diagram

| Type | Value | Best for |
|------|-------|----------|
| Mermaid | `mermaid` | Flowcharts, sequence diagrams, and ER diagrams written in Mermaid.js syntax |
| Table | `table` | Formatted data grid with per-column renaming, formatting, and alignment |

## Markdown node

A Markdown note for documenting queries, findings, or canvas instructions. Supports standard Markdown including headings, lists, code blocks, and links.

## Section

A resizable container that sits behind nodes on the canvas to group related work visually.

A node belongs to the section containing its center point. When a node inside a section grows (from new query results, manual resizing, or **Fit to Content**), the section expands to keep it enclosed. Sections expand automatically and never shrink on their own. If an expanding section collides with another section, the neighboring section shifts out of the way along with its nodes. Undo reverts the entire layout change in one step.

The **Layers** list shows each section as a folder of what's inside it; dragging there sets the [document's order](/guide/document-view#card-order).

### Groups

A group is a section, and sections can sit inside other sections. Select cards in **Layers** (**⌘**+click adds one, **Shift**+click takes a range) or on the canvas, then press **⌘G** / **Ctrl+G** or right-click and choose **Group**. Cards stay where they are when a box can be drawn around them alone; otherwise they're gathered together inside the new section. Double-click the section's name to rename it. **⇧⌘G** / **Ctrl+Shift+G** removes a section and leaves its contents in place.

## Node actions

Right-click any node to open its context menu (available actions depend on the node type and selection):

- **Edit Chart…** / **Edit with Preview…:** Open a chart's settings sidebar or preview window (charts).
- **Fit to Contents** / **Mosaic Contents:** Resize or arrange nodes inside a section (sections).
- **Group** (**⌘G**) / **Ungroup** (**⇧⌘G**): Put the selection in a [section](#section), or remove the chosen sections and keep what they held.
- **Arrange as Mosaic:** Lay out multiple selected nodes.
- **Hide from Canvas** / **Show on Canvas:** Also the eye beside each row in Layers. See [showing and hiding](/guide/document-view#showing-and-hiding).
- **Fit to Content:** Resize an expanded node to match its content.
- **Duplicate** (`⌘D` / `Ctrl+D`): Copy the node in place.
- **Copy to "…":** Copy selected nodes to another canvas tab.
- **Bring to Front** / **Send to Back:** Change stacking order.
- **Export node…:** Save the selected node(s) as a `.sql.garden.json` bundle.
- **Delete** (`Backspace`): Remove what's selected. See [deleting and undo](#deleting-and-undo).

Double-click a node's title or its row in Layers to rename it (also **Rename** in the Layers menu), or click the header color swatch to set its accent color. To export data as CSV, TSV, JSON, or Markdown, use a query node's **Results** tab or a chart node's **Export** menu.

## Deleting and undo

Every delete takes two steps. A card's own button turns into **Delete?**; click it again or press **Enter**, or press **Escape** to keep the card. Deleting from the keyboard or a menu asks in a dialog, where **Enter** confirms. Deleting a table also drops its data; undo brings the data back while sql.garden is open, unless the table is over 100 MB. Removing a saved connection, or loading a sample over your canvases, asks too, and can't be undone.

**⌘Z** / **Ctrl+Z** undoes and **⇧⌘Z** / **Ctrl+Shift+Z** redoes, across the whole app: adding, deleting, moving, resizing, grouping, renaming, recolouring and collapsing cards, and adding, duplicating, renaming and closing canvas tabs, as well as closing Explore tabs and splitting or closing their panes. Renaming a table or view is undone in the database too. If the change was on another canvas, undo takes you there. While you're typing in an editor, undo applies to the text.

Undo doesn't bring back a deleted table's data, or rename a table, view or server table back. History starts fresh when you reopen the app or switch workspaces.

## Canvas tabs

Right-click a tab to **Rename**, **Duplicate**, export or close it. **Export tab as .sql.garden.json** saves its cards and its [documents and dashboards](/guide/document-view#named-views); importing the file adds both to the current tab. A duplicate has its own copy of every card, so you can rearrange it or write a different document without touching the original. Both copies read the same tables.

Closing a tab takes two steps: click **×**, then the red **Close** (or press **Enter**). **Escape** or clicking elsewhere keeps the tab.

## Export a report

Click **Export** in the toolbar to save the active canvas as a standalone HTML page containing your notes, query results, charts, and test results. Nodes are ordered in reading order (top to bottom, left to right), with each section rendered as a heading. Open the file in any browser and use **Print → Save as PDF** to create a PDF.

- Every node on the canvas is included, including nodes outside the current viewport. Queries that haven't run yet execute first.
- Result tables display the first 100 rows along with the total row count. Each query's SQL is tucked inside a collapsible **SQL** toggle.
- The HTML file is self-contained and includes no JavaScript, making it safe to share. External images referenced in Markdown notes still load from their original URLs.
- Exercise and ingest nodes are excluded.

Right-click the canvas for **Export Report…** or **Export as Markdown…**, which exports your notes and query SQL as a Markdown file.
