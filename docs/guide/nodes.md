# Nodes

Everything on the canvas is a node. Nodes can be moved, resized, colored, and connected.

## Query node

The core building block. Contains a SQL editor and displays results in a table below the query.

- **Run:** `⌘ Enter` / `Ctrl Enter`
- **View:** click **View** in the node's footer to publish the query as a DuckDB view named after the node, so other query nodes can reference it (`SELECT * FROM "my_node_name"`)
- Queries run when the canvas opens, so a canvas shows current results without clicking each one.
- **Auto-refresh:** pick an interval (5 s to 30 min) in the node's footer to rerun it on a timer, for a canvas you keep open as a dashboard. It keeps running while the node is scrolled out of view.

### Run All

**Run All** in the toolbar (`⇧⌘R`, also in the View menu and the canvas's right-click menu) reruns every query, chart and test on the canvas. Use it after the data changed underneath, such as after an import. Ingest nodes aren't run, since they write data.

Switching [environments](/guide/connections#environments) does this for you when it reconnects a connection.

## Table node

Created when you import a file, URL, S3 object, or pasted data. Shows the table's schema (column names and types) and row count, with a **Query** button to open a query against it. Connected database tables from the Connections sidebar open as **Query** nodes instead.

## Data node

Created when you materialize a query's results with **→ Data** in a query node's footer (or the MCP tool `materialize_query`). Shows the materialized table's schema and row count, marks the card **stale** if its source query changes, and lets you refresh it from that query.

Both imported and materialized tables are saved with your canvas and reload when you open it. Changes you make to them with SQL (`INSERT`, `UPDATE`, `DELETE`, `ALTER TABLE` and so on, from a query node, an ingest node or an AI agent) are saved too. `DROP TABLE` deletes the saved copy as well (in a workspace folder, the table's file in `data/`), so the table is gone the next time you open the canvas. If you run `BEGIN`, `DROP TABLE` and `COMMIT` one at a time, the saved copy stays. In the browser sandbox, tables last only until you close the tab.

## Chart node

Visualizes query results. Pick a chart type, then map your columns to the available axes.

### Editing a chart

The sliders button in a chart's header (or right-click → **Edit Chart…**) opens its settings in a sidebar: chart type, data source and columns, plus options for the chosen type. Changes show on the canvas as you make them, and **⌘Z** takes back one round of edits.

The chart's header also has **Refresh**, which reruns the chart's own SQL or the query it's linked to, and **Export**, which saves the chart as a PNG or SVG image or its data as CSV, TSV, JSON or Markdown.

For a closer look, click **Preview** in the sidebar (or right-click → **Edit with Preview…**). The same settings open in a larger window, next to a preview of the chart that can fill the window or show the chart at its size on the canvas. Nothing changes on the canvas until you click **Apply** (**⌘S**). **Cancel** (**Esc**) throws your changes away. This works well for charts with many settings, such as tables, Status rules, Mermaid diagrams and charts with their own SQL.

### Plot charts

| Type | Value | Best for |
|------|-------|----------|
| Bar Y | `barY` | Compare values across categories or time — vertical bars |
| Bar X | `barX` | Horizontal bars, great for long category names |
| Line | `lineY` | Trends over continuous X (time, index); add a Color column for multiple series |
| Area | `areaY` | Like Line but filled — good for cumulative or volume data |
| Scatter | `dot` | Correlations between two numeric columns; Color groups points |
| Cell | `cell` | Color-encoded grid across two categorical axes (heatmap) |
| Pie | `pie` | Part-to-whole for a small number of categories (best under 8 slices) |
| Donut | `donut` | Like Pie with a center hole showing the total |
| Histogram | `histogram` | Distribution of a single numeric column — bins are automatic |
| Box Plot | `boxplot` | Median, IQR, and outliers; compare distributions across groups |
| Waterfall | `waterfall` | Running totals — show how a value builds up or breaks down |
| Heatmap | `heatmap` | 2D density across numeric X and Y bins |
| Matrix | `scatter-matrix` | Pairwise scatter plots across two or more numeric columns |

### Flow charts

| Type | Value | Best for |
|------|-------|----------|
| Sankey | `sankey` | Flow volume between two sets of categories — funnels, networks. Each row is one source → target link with its weight |

### Display / stat charts

| Type | Value | Best for |
|------|-------|----------|
| Number | `number` | Display a single key metric as a large number (first row only) |
| Badge | `boolean` | Green/red status badge driven by a boolean or truthy value |
| Status | `conditional` | Color-coded badge driven by custom match rules evaluated top-to-bottom |

### Diagram

| Type | Value | Best for |
|------|-------|----------|
| Mermaid | `mermaid` | Flowcharts, sequence diagrams, ER diagrams — write Mermaid.js code directly |
| Table | `table` | Formatted data grid with per-column rename, formatting, and alignment |

## Markdown node

A freeform text/notes node. Supports standard Markdown including headings, lists, code blocks, and links. Useful for annotating your canvas or documenting findings.

## Section

A resizable container that groups related nodes together. Sections sit behind nodes on the canvas — drag nodes into a section to associate them visually.

A node belongs to the section its centre sits in. When a node in a section gets bigger (a query's results come in, you resize it, or you use **Fit to Content**), the section grows to keep it inside. Sections only grow, never shrink. If a growing section would run into another section, that section moves out of the way along with its nodes. Undo reverts the whole change in one step.

## Node actions

Right-click any node for context menu options (depending on the node type and selection):

- **Edit Chart…** / **Edit with Preview…** — open a chart's settings sidebar or preview window (charts)
- **Fit to Contents** / **Mosaic Contents** — resize or arrange nodes inside a section (sections)
- **Wrap in Section** / **Arrange as Mosaic** — group or lay out multiple selected nodes
- **Fit to Content** — resize an expanded node to fit its content
- **Duplicate** (`⌘D` / `Ctrl+D`) — copy the node in place
- **Copy to "…"** — copy selected nodes to another canvas tab
- **Bring to Front** / **Send to Back** — change stacking order
- **Export node…** — save the node (or selected nodes) as a `.sql.garden.json` bundle
- **Delete** (`Backspace`) — remove the node (does not drop the underlying DuckDB table)

Double-click a node's title in its header to rename it, or use the header color swatch to set its accent color. To export query or chart data as CSV, TSV, JSON, or Markdown, use a query node's **Results** tab or a chart node's **Export** menu.

## Export a report

**Export** in the toolbar saves the active canvas as one HTML page you can send to anyone: notes, query results, charts and test results, in reading order (top to bottom, left to right), with each section as a heading. Open it in a browser and **Print → Save as PDF** for a PDF.

- Everything on the canvas is included, even nodes scrolled out of view. Queries that haven't run yet run first.
- Result tables show the first 100 rows and say how many there are. Each query's SQL sits under a collapsed **SQL** line.
- The page is self-contained and runs no scripts, so it opens anywhere and is safe to share. Images in your notes still load from their own addresses.
- Exercise and ingest nodes are left out.

Right-click the canvas for **Export Report…** or **Export as Markdown…**, which saves your notes and query SQL as a Markdown file.
