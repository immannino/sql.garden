# Explore tab (beta)

A second way to work with your data: queries, tables and charts in tiled panes, next to your canvas tabs. Turn it on in **Settings → Beta → Explore tab**. It's in the desktop app and the web sandbox, and it may change.

## Panes

Each pane shows one of three things, chosen from the menu in its header:

- **Query:** a SQL editor and its results. **⌘↵** (**Ctrl+Enter** on Windows and Linux) runs it.
- **Chart:** a bar, line, scatter or area chart of a query pane's results.
- **Schema:** your tables and their columns. **Query** writes a `SELECT` for a table into a query pane.

## Querying a connection

In the desktop app, each query pane has a **Run against** menu. **Local** is the default. Choose a connected database and schema, and its tables need no prefix:

```sql
SELECT * FROM orders;          -- instead of shop.public.orders
```

Your local tables still work by name; where both have a table of that name, the connection's wins. The query is still DuckDB SQL, and `CREATE TABLE` without a prefix creates the table in the connection. **Add to canvas** is off while a connection is chosen, since canvas cards need full names.

**Add to canvas** turns a query or chart into a card on the canvas.

## Keys

Press **Ctrl+B** (on macOS too), then:

| Key | Does |
|---|---|
| **←** **↑** **↓** **→** | Move to the pane in that direction |
| **\\** | Split right |
| **-** | Split down |
| **x** | Close the pane |
| **z** | Zoom the pane, or zoom back out |
| **1** **2** **3** | Show a query, a chart or the schema |

You can also use the buttons in each pane's header, and drag the lines between panes to resize them.

The layout and the SQL you typed are saved on this computer for each workspace. They aren't part of the workspace folder, and nothing runs until you run it.
