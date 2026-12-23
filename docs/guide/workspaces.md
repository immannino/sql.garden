# Workspace folders

A **workspace folder** stores your canvases as plain files: SQL, Markdown, YAML and Parquet. People, git and AI agents can read and edit them. By default, sql.garden keeps canvases in its own database; folders are opt-in.

## Open, save and close

All of these are in the **File** menu:

| Command | What it does |
|---|---|
| **New Window** (⇧⌘N) | Opens a new window with the app's own canvases. If another window already shows them, sql.garden asks for a workspace folder instead. |
| **Open Workspace Folder…** (⌘O) | Opens a workspace folder in this window. Choose an empty folder to start a new workspace there. If you choose a folder with other files in it, sql.garden asks before adding its files; it never changes the files already there. |
| **Open Recent** | The last few workspace folders you opened. |
| **Save as Workspace Folder…** (⇧⌘S) | Copies your current canvases and saved tables into a new folder and switches to it. Your canvases in the app's database are left as they were. |
| **Open Workspace Folder in New Window…** (⌥⌘O) | Opens a workspace folder in a new window. |
| **Close Workspace Folder** | Switches this window back to the canvases in the app's database. The folder isn't changed. If another window already shows the app's canvases, this window closes and that one comes to the front. |

From a terminal, [`sqlgarden open`](/cli/open) opens a workspace in the app, and `sqlgarden init --open` creates one and opens it.

When a folder is open, its name shows in the toolbar and in the window title. The next time you start the app, sql.garden reopens every window you had open, each on its workspace, with the one you used last in front. Each workspace's window comes back at the size and position you left it, maximised if it was. If that spot is no longer on a screen, for example because a display was unplugged, the window opens centered at its saved size. A folder that has been moved or deleted is skipped. If nothing is left, sql.garden opens its own database.

Switching workspace saves the current canvas first, then reloads the window. Each workspace has its own tables: the tables of the workspace you leave are closed, and the new workspace's `data/` folder is loaded.

### Opening a folder for the first time

A workspace's queries and charts run when it opens, with access to your files and the network. So the first time you open a folder that has cards in it, and that you haven't opened or saved before, sql.garden shows its SQL. Nothing from the folder loads until you choose **Trust and Open**. This includes folders opened with [`sqlgarden open`](/cli/open), and ones made with [`sqlgarden init`](/cli/init) or by another program.

You're asked once per folder. Changes made to the files later, such as by `git pull`, don't ask again, so trust a folder only if you also trust where its updates come from.

### Several windows

Each window shows one workspace, with its own tables, and a workspace is open in only one window at a time. Opening a workspace that another window already shows brings that window to the front instead.

Quitting keeps your windows for the next launch, and a window you close stays closed. Closing the last window quits the app and keeps that window.

AI agents connected over [MCP](/mcp/overview) work in the window you used last. They can see every open workspace with [`list_workspaces`](/mcp/tools#list-workspaces), and every tool takes an optional `workspace` argument to work in another one.

### What stays in the app

Some things belong to you, not to a workspace, so they stay in the app wherever your canvases are stored:
- saved connections, with their passwords in the OS credential store ([details](/guide/connections#where-secrets-are-stored)). The folder lists the ones its queries use, without secrets: see [`connections.yml`](#connections-yml);
- settings, including S3 credentials and AI keys;
- the list of recent workspaces.

## Editing outside the app

You can edit a workspace's files while it's open in sql.garden, in an editor, with git, or through an AI agent. sql.garden watches the folder and reloads within a second or so of the files changing. **The folder's version wins**, and sql.garden never overwrites your edits.

When it reloads, a notice says what changed. Nothing you did in the app is lost:
- On the tab you're looking at, **⌘Z** brings back the canvas as sql.garden had it.
- The whole canvas as sql.garden had it, every tab, is kept in `.garden/unsaved-canvas.json`.

Your tab and view stay where they were. Queries run again on the reloaded canvas.

Tables are files in `data/`:
- Drop a Parquet file there and it's loaded as a table, named after the file.
- Replace a file and the table is reloaded.
- Delete a file and the table goes.

Files sql.garden writes itself, such as a table you import, don't trigger a reload.

::: details If saving and an outside edit collide
If you change something in the app at the very moment the files change, sql.garden doesn't overwrite the folder. It stops saving and shows a banner; click **Reload from folder** to load the folder's version. Your version is in `.garden/unsaved-canvas.json`.
:::

## Layout

```
my-workspace/
├── garden.yml                       format version, name, canvases in tab order
├── AGENTS.md                        a short guide to this format for AI agents
├── connections.yml                  connections the queries use, without secrets
├── canvases/main/canvas.yml         node order and one layout line per node
├── canvases/main/nodes/
│   ├── daily-temperature.query.sql  SQL with -- id: / -- name: header lines
│   ├── intro.note.md                Markdown with id/name front matter
│   ├── high-temp-by-city.chart.yml
│   ├── no-unmatched-trades.test.yml
│   └── wx_daily.table.yml
├── data/wx_daily.parquet            saved table data (not in git by default)
└── .garden/                         local cache: row counts and run state; never shared
```

- Moving a node changes **one line** in `canvas.yml`. Editing SQL changes only that node's file.
- Every node file has an `id` that never changes; other nodes refer to it (a chart's `source:`). Renaming a node renames its file, not its id.
- To add a node, drop a new file into `nodes/` with a new unique `id`. Without a layout line, it's placed below the other nodes; new files that aren't in `canvas.yml`'s `order` go in file-name order. `sqlgarden new` adds the node to `order` for you, so its nodes keep the order you add them in.
- No secrets ever go in the folder. In `connections.yml`, secret fields take a reference: `{ keychain: ... }` or `{ env: ... }`.

### `connections.yml`

When a query in the folder starts using a saved connection, sql.garden adds that connection to `connections.yml`. A query uses a connection when it refers to `alias.schema.table`, or for S3 to `s3://bucket/...`, or when its card is [set to run there](/guide/connections#choosing-where-a-card-runs). Teammates and agents reading the folder can then see what the queries depend on.

```yaml
connections:
  - id: conn_1765900000
    name: Prod replica
    alias: prod_replica            # the name queries use
    type: postgres
    host: db.internal
    port: 5432
    database: trading
    user: readonly
    options: {sslmode: require}
    password: {env: PROD_REPLICA_PASSWORD}
    read_only: true
```

- **Secrets are never written.** A password, an S3 key or a token becomes an `{ env: ... }` reference named after the alias. A connection string the app can't take apart is written as `dsn: { env: ALIAS_DSN }` instead of being copied.
- **The app only adds.** Entries already in the file are never changed or removed, so you can edit it by hand. Connections no query uses aren't listed.
- **You can connect from it.** The Connections panel lists the file's connections under **This workspace**, filled in from the active [environment](/guide/connections#environments), so a teammate who opens the folder can connect without adding the connections by hand. See [Workspace connections](/guide/connections#workspace-connections).
- **Any field can be a reference,** not only secrets: `host: { env: WAREHOUSE_HOST }` lets the same workspace point at dev or prod.
- [`sqlgarden import`](/cli/import) writes the same file. A connection string kept in the credential store becomes `dsn: { keychain: ... }`, pointing at the app's entry.

## Limits

- The [browser sandbox](/guide/installation#browser-sandbox) can't open folders; it stores canvases in the browser.

## See also

- [The `sqlgarden` CLI](/cli/): import, validate and check workspaces from the command line.
- [`get_workspace`](/mcp/tools#get-workspace) and [`list_workspaces`](/mcp/tools#list-workspaces): let AI agents see where the canvases are and which workspaces are open.
