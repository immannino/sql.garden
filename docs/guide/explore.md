# Explore tab

The Explore tab lets you work with queries, tables, and charts in tiled panes alongside your canvas tabs. It's on by default in both the desktop app and the web sandbox; turn it off in **Settings → Appearance → Explore**.

## Adding cards from a canvas

Right-click a card (anything but a section) and choose **Add to Explore tab** to show it in the tab you last used. With several selected, **New Explore tab with … cards** lays them out in a tab of their own. A [template](/guide/templates) can also come with Explore tabs, and an agent can make one over [MCP](/mcp/tools#add-explore-tab) or from the assistant. Tabs are saved with your canvases. In a [workspace folder](/guide/workspaces) each is a file in `explore/`, so committing the folder shares them; `garden.yml` keeps their order, and which tab you're looking at stays on your computer. That includes the SQL typed into query panes. Typed filter values are never written. SQL that arrives in a tab file is shown for [review](/guide/workspaces) before it can run, like a card's. A tab you haven't touched isn't saved.

## Panes

Pick a pane type from its header menu:

- **Query:** A SQL editor and results table. Press **⌘↵** (**Ctrl+Enter** on Windows and Linux) to run. Like a [query node](/guide/nodes#results-table), the results table supports clicking headers to sort (ascending, descending, off — numbers and dates by value, `NULL` last), per-column text filters, a **Pivot** view with **Copy DuckDB PIVOT SQL**, clicking a cell to copy its value, and an eye menu to show or hide columns. Sorting, filtering, and pivoting run on the loaded rows without changing your SQL (noting when results are truncated), and view state is kept per pane without being saved to the workspace. Click **Add to log** to append the query at the end of the active canvas in [Document view](/guide/document-view), or **Add to canvas** to place it on the 2D canvas.
- **Chart:** A query pane's result as any [chart type](/guide/nodes#chart-node) the canvas has. **Settings** opens the same properties panel as a chart card, and **Add to canvas** takes those settings with it. The chart draws the rows the query pane last returned and never runs anything itself; clicking a bar, slice, cell, or dot lets you inspect matching source rows or filter the tab (see [Chart drill-down](#chart-drill-down)).
- **Schema:** Lists your tables and columns. Double-click a column of a table inside sql.garden to rename it. Click **Query** on a table to insert a `SELECT` into a query pane. Its **⋯** button, or a right-click, also offers a row count, copying the table or column names and, for a table with a card on the current canvas, **Edit table** (name, columns and types). Nothing runs until you press **Run**.
- **Canvas card:** Displays an existing card from the active canvas: a query or chart, a note, a table's rows, a test, an [exercise](/guide/educational), or what an import does. Edits stay in sync in both places, and a query's results have the same [results table](/guide/nodes#results-table) as on the canvas. A [query file](/guide/queries)'s card waits until you run it, here as on the canvas.
- **Query files** (desktop): Lists the workspace folder's [query files](/guide/queries). See [Query files](#query-files).

## Chart drill-down

In an Explore **Chart** pane (or a **Canvas card** pane showing a chart), click any bar, slice, cell, or dot on a **Bar** (`barY`), **Bar (horizontal)** (`barX`), **Pie**, **Donut**, **Cell**, or **Scatter** (`dot`) chart to open a small popover for that value. Marks are also keyboard reachable: focus a mark, move between marks with the arrow keys, and press **Enter** or **Space** to open the popover (**Escape** closes it).

Choose **Show rows** to open a sortable, filterable results table below the chart with the source query's rows matching the clicked value. Nothing runs until you choose an action. sql.garden wraps the chart's source query in a read-only `SELECT` with quoted literals (using the same rules as [query variables](/guide/variables)) and, for connected Postgres servers, uses the existing read-only server query path. Drill-down is available for single read-only source queries, in both Explore and Dashboard mode, on desktop and in the web sandbox.

When a named [query variable](/guide/variables) used on the tab has the same name as a clicked column—and the clicked value is not `NULL` and matches the variable's type—the popover also offers **Filter tab** beside **Show rows**. Clicking **Filter tab** puts the clicked value into that input in the [Filters](#filters) bar and applies it through the same path as typing it and clicking **Apply** (validating all filter inputs and re-running only affected read-only panes, while skipping write statements and unrun query files).

## Query files

Click a file in a **Query files** pane to open it in a query pane. Nothing runs until you press **Run**. A `postgres` file is set to run on its first listed connection, and you can pick another.

Press **Save**, or **Cmd+S** (**Ctrl+S** on Windows and Linux), to write your edits back. The header lines are kept, and a card for the same file updates too. If the file changed elsewhere since you opened it, the pane says so and offers to reload instead of overwriting it.

A pane with unsaved text is never replaced: opening another file then adds a pane.

To keep a query you've written, press **Save as file…** (or **Cmd+S** / **Ctrl+S**) with a workspace folder open, and name it. `db/slow queries` becomes `queries/db/slow-queries.sql`. A pane set to run on a Postgres server saves a `postgres` file for that connection. An existing file is never overwritten.

## Tabs

You can open multiple Explore tabs, each with its own pane layout and Explore/Dashboard mode. Click **+** next to an open Explore tab to add another, and double-click a tab to rename it. Closing one takes two steps (**×**, then **Close** or **Enter**), and **⌘Z** brings it back.

Right-click a tab to **Rename**, **Duplicate**, export or close it. **Export** saves the tab's layout and SQL, with the cards its panes show, as a `.sql.garden.json` file. Import it like any other (**File → Import nodes from .sql.garden.json…**): you review the SQL first, then the cards are added to the current canvas and the tab opens beside the others. Auto-refresh timers run only on the currently visible tab.

## Dashboard mode

Switch to **Dashboard** at the bottom of the tab to hide SQL editors and pane menus and lock the layout against splits, resizes, or accidental closes. Tab filters, refreshing, re-run timers, query cancellation, and pane zoom remain available. After a restart, click **Run all** to execute query panes; linked canvas nodes load automatically.

Dashboard mode only locks the UI layout. It doesn't block write statements if a query or node executes one.

## Filters

When any query pane or canvas card on an Explore tab uses named [query variables](/guide/variables) (`@name`, `$name`, `sqlc.arg()` or `sqlc.narg()`), a **Filters** bar appears at the top of the tab in both Explore and Dashboard mode:

- **One input per variable name:** Panes that share a variable name share a single filter input. Positional variables (`$1`, `$2`) stay per pane.
- **Types and validation:** Filters use the variable's declared type (`text`, `int`, `number`, or `bool`). Invalid values are shown on the bar and stop **Apply** before anything runs.
- **Apply:** Nothing runs on open, tab switch, or typing. Click **Apply** (or press **Enter**) to bind the filter values and re-run only the affected read-only panes. Write statements and query files that haven't been run yet are skipped.
- **Reset:** Clears the tab's filters so panes fall back to their own values and SQL defaults, and restores filtered panes.
- **Canvas cards stay separate:** While a tab filter overrides a variable on a **Canvas card** pane, its filtered results stay scoped to that pane and don't overwrite the card's results on the canvas tab.

Filter values are never written to workspace folders and last until you close the workspace. Filters work in both the desktop app and the web sandbox.

## Querying a connection

In the desktop app, each query pane has a **Run against** menu defaulting to **Canvas** (local DuckDB tables). Choose a connected database and schema to query its tables without a prefix:

```sql
SELECT * FROM orders;          -- instead of shop.public.orders
```

Local tables remain accessible by name; if both have a table with the same name, the connection's table takes precedence. Queries still run as DuckDB SQL, and an unqualified `CREATE TABLE` creates the table in the selected connection. Clicking **Add to canvas** promotes a query or chart into a node on the canvas and preserves its target connection (canvas nodes [share the same menu](/guide/connections#choosing-where-a-card-runs)).

For Postgres, pick the connection itself (such as **prod (Postgres)**) to [run native Postgres SQL on the server](/guide/connections#on-the-postgres-server) for better performance on large tables.

## Running queries

- **Run selection:** Highlight part of a query to switch **Run** to **Run selection**. The canvas Query panel supports this too.
- **Cancel:** On desktop, **Run** becomes **Cancel** while a query is executing.
- **Auto-refresh:** Set a timer on an individual query pane, or use **Re-run all** at the bottom for panes without their own interval. Timers rerun the last executed query (not unsaved edits) and only run read-only queries. They pause when you switch away from the tab and reset on restart.

## Keyboard shortcuts

Panes take the same keys as [Rex](https://www.superlogical.com/rex)'s defaults. Use **Cmd** on macOS and **Ctrl** elsewhere:

| Key | Action |
|---|---|
| **Cmd+D** | Split right |
| **Cmd+Shift+D** | Split down |
| **Cmd+Option+arrows** | Focus the pane in that direction |
| **Cmd+]** / **Cmd+[** | Focus the next or previous pane |
| **Cmd+Option+Shift+arrows** | Move the pane in that direction |
| **Cmd+Shift+Enter** | Toggle pane zoom |
| **Cmd+W** | Close the pane (the last one stays) |
| **Cmd+Shift+T** | Reopen the last closed pane, with what it held |
| **Cmd+T** | New Explore tab |
| **Cmd+Shift+]** / **Cmd+Shift+[** | Next or previous Explore tab |

A web browser keeps **Cmd+W**, **Cmd+T** and **Cmd+Shift+T** for itself, so in the web sandbox use the keys below.

You can also press **Ctrl+B** (including on macOS), followed by:

| Key | Action |
|---|---|
| **←** **↑** **↓** **→** | Focus the pane in that direction |
| **\\** | Split right |
| **-** | Split down |
| **x** | Close the active pane |
| **u** | Reopen the last closed pane |
| **z** | Toggle pane zoom |
| **1** **2** **3** **4** **5** | Switch pane to Query, Chart, Schema, Canvas card, or Query files (desktop) |
| **d** | Toggle between Explore and Dashboard mode |
| **c** | New Explore tab |
| **n** / **p** | Next or previous Explore tab |

You can also use the header buttons on each pane and drag pane borders to resize.

Pane layouts, tab filter values, and unsaved SQL are stored locally per workspace. They aren't written to workspace folders, and nothing runs automatically on launch.
