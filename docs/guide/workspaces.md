# Workspace folders

A **workspace folder** stores your canvases as plain files: SQL, Markdown, YAML and Parquet. People, git and AI agents can read and edit them. By default, sql.garden keeps canvases in its own database; folders are opt-in.

## Open, save and close

All of these are in the **File** menu:

| Command | What it does |
|---|---|
| **Open Workspace Folder…** (⌘O) | Opens a workspace folder. Choose an empty folder to start a new workspace there. If you choose a folder with other files in it, sql.garden asks before adding its files; it never changes the files already there. |
| **Open Recent** | The last few workspace folders you opened. |
| **Save as Workspace Folder…** (⇧⌘S) | Copies your current canvases and saved tables into a new folder and switches to it. Your canvases in the app's database are left as they were. |
| **Close Workspace Folder** | Switches back to the canvases in the app's database. The folder isn't changed. |

When a folder is open, its name shows in the toolbar. sql.garden reopens it the next time you start the app. If the folder has been moved or deleted, sql.garden opens its own database instead.

Switching workspace saves the current canvas first, then reloads the window. Each workspace has its own tables: the tables of the workspace you leave are closed, and the new workspace's `data/` folder is loaded.

### What stays in the app

Some things belong to you, not to a workspace, so they stay in the app wherever your canvases are stored:
- saved connections, with their passwords in the OS credential store ([details](/guide/connections#where-secrets-are-stored));
- settings, including S3 credentials and AI keys;
- the list of recent workspaces.

## Editing outside the app

You can edit a workspace's files while it's open in sql.garden, in an editor, with git, or through an AI agent. sql.garden never overwrites those edits. If the files change, sql.garden stops saving and shows a banner. Click **Reload from folder** to load the edited files; the folder's version wins.

The canvas as sql.garden had it is kept in `.garden/unsaved-canvas.json`, so nothing you did in the app is lost.

sql.garden doesn't watch the folder yet: it notices edits the next time it saves, after you change something in the app. To see an outside edit straight away, close and reopen the folder.

::: tip
Tables are files in `data/`. Drop a Parquet file there and it's loaded as a table the next time the workspace opens; the table is named after the file.
:::

## Layout

```
my-workspace/
├── garden.yml                       format version, name, canvases in tab order
├── AGENTS.md                        a short guide to this format for AI agents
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
- To add a node, drop a new file into `nodes/` with a new unique `id`. Without a layout line, it's placed below the other nodes.
- No secrets ever go in the folder. In `connections.yml`, secret fields take a reference: `{ keychain: ... }` or `{ env: ... }`.

## Limits

- One workspace at a time. Opening a folder in a new window is coming.
- The [browser sandbox](/guide/installation#browser-sandbox) can't open folders; it stores canvases in the browser.

## See also

- [The `sqlgarden` CLI](/guide/workspace-cli): import, validate and check workspaces from the command line.
- [`get_workspace`](/mcp/tools#get-workspace): lets AI agents see whether the canvases are in a folder.
