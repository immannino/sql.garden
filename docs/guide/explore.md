# Explore tab (beta)

A second way to work with your data: queries, tables and charts in tiled panes, next to your canvas tabs. Turn it on in **Settings → Beta → Explore tab**. It's in the desktop app and the web sandbox, and it may change.

## Panes

Each pane shows one of four things, chosen from the menu in its header:

- **Query:** a SQL editor and its results. **⌘↵** (**Ctrl+Enter** on Windows and Linux) runs it.
- **Chart:** a bar, line, scatter or area chart of a query pane's results.
- **Schema:** your tables and their columns. **Query** writes a `SELECT` for a table into a query pane.
- **Canvas card:** a query or chart card from the current canvas. It's the same card, so what you change here changes there.

## Tabs

Explore can have several tabs, each with its own panes and its own Explore or Dashboard mode. While one is open, **+** beside it adds another; double-click a tab to rename it. Timed re-runs happen in the tab on screen.

## Dashboard

Switch to **Dashboard** at the bottom to show the panes as a finished view: no editors or pane menus, and nothing can be split, closed or resized. Refreshing, re-run timers, cancelling and zoom still work. After a restart, **Run all** loads the query panes; canvas cards load by themselves.

It protects the layout from slips. It isn't a safety lock: a query or card that writes still writes when it's run.

## Querying a connection

In the desktop app, each query pane has a **Run against** menu. **Canvas**, the tables on your canvas, is the default. Choose a connected database and schema, and its tables need no prefix:

```sql
SELECT * FROM orders;          -- instead of shop.public.orders
```

Your local tables still work by name; where both have a table of that name, the connection's wins. The query is still DuckDB SQL, and `CREATE TABLE` without a prefix creates the table in the connection. **Add to canvas** keeps the choice, and canvas cards [have the same menu](/guide/connections#choosing-where-a-card-runs).

**Add to canvas** turns a query or chart into a card on the canvas.

For Postgres, choose the connection itself, such as **prod (Postgres)**, to [run Postgres SQL on the server](/guide/connections#on-the-postgres-server). It's much faster on large tables.

## Running queries

- **Part of a query:** highlight some text and **Run** becomes **Run selection**. The query panel on the canvas does the same.
- **Cancel:** in the desktop app, **Run** becomes **Cancel** while a query runs.
- **Re-run on a timer:** choose an interval on a query pane, or **Re-run all** at the bottom for every pane without its own. A timer repeats the query you last ran, not what you've typed since, and only if it reads. It pauses while the Explore tab is out of sight and is off again after a restart.

## Keys

Press **Ctrl+B** (on macOS too), then:

| Key | Does |
|---|---|
| **←** **↑** **↓** **→** | Move to the pane in that direction |
| **\\** | Split right |
| **-** | Split down |
| **x** | Close the pane |
| **z** | Zoom the pane, or zoom back out |
| **1** **2** **3** **4** | Show a query, a chart, the schema or a canvas card |
| **d** | Switch between Explore and Dashboard |
| **c** | New Explore tab |
| **n** / **p** | Next or previous Explore tab |

You can also use the buttons in each pane's header, and drag the lines between panes to resize them.

The layout and the SQL you typed are saved on this computer for each workspace. They aren't part of the workspace folder, and nothing runs until you run it.
