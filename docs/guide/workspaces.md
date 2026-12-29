# Workspace folders

A **workspace folder** stores your canvases as plain files (SQL, Markdown, YAML, and Parquet) so you can version them in git and edit them with any editor or AI agent. By default, sql.garden stores canvases in its own local database; workspace folders are opt-in.

## Open, save, and close

All workspace commands live in the **File** menu:

| Command | What it does |
|---|---|
| **New Window** (⇧⌘N) | Opens a new window with the app's local canvases. If another window already has them open, sql.garden prompts you to pick a workspace folder instead. |
| **Open Workspace Folder…** (⌘O) | Opens a workspace folder in the current window. Pick an empty folder to initialize a new workspace. If the folder already contains other files, sql.garden asks before adding workspace files and leaves existing files untouched. |
| **Open Recent** | Lists recently opened workspace folders. |
| **Save as Workspace Folder…** (⇧⌘S) | Copies your current canvases and saved tables into a new folder and switches to it. Your canvases in the app's database remain unchanged. |
| **Open Workspace Folder in New Window…** (⌥⌘O) | Opens a workspace folder in a new window. |
| **Open from Git URL…** | Clones a [shared workspace](#shared-workspaces) and opens it, or [opens a template](/guide/templates#open-from-a-link). |
| **Sync Shared Workspace…** | Updates a cloned workspace from its repository, [keeping your edits](#syncing). |
| **Close Workspace Folder** | Switches the window back to the app's local database without modifying the folder. If another window already shows the app's canvases, this window closes and brings that one to the front. |

From the terminal, [`sqlgarden open`](/cli/open) opens an existing workspace in the app, and `sqlgarden init --open` creates and opens a new one.

When a workspace folder is open, its name appears in the toolbar and window title. On restart, sql.garden reopens your previous windows in their saved positions and sizes (including maximized state), focusing the last active window. If a saved position is off-screen (for example, after unplugging a monitor), the window opens centered at its saved size. Missing or deleted folders are skipped; if none remain, sql.garden falls back to its local database.

Switching workspaces saves the current canvas first, closes its DuckDB tables, and loads the new workspace's `data/` directory.

### Opening a folder for the first time

A workspace's queries and charts run automatically on open, with access to your filesystem and network. Because of this, the first time you open an unrecognized folder that contains nodes, sql.garden displays its SQL and waits for you to click **Trust and Open** before loading anything. This applies to folders opened via [`sqlgarden open`](/cli/open), initialized with [`sqlgarden init`](/cli/init), or created by another tool.

### SQL that changes later

When files in a trusted folder change outside sql.garden (a `git pull`, your editor, an agent) and bring SQL you haven't seen, the new and changed cards are shown before any of them run. The same applies if a card is pointed at another connection or put on a timer. Choose **Run** to accept them, or **Close Folder** to leave them unrun.

SQL you write in the app never prompts, and neither do moving or renaming cards. If you don't want to review a folder's changes, for example one you edit in your own editor, choose **Always Trust This Folder**.

### Multiple windows

Each window hosts one workspace with its own isolated tables, and a workspace can only be open in one window at a time. Opening a workspace that's already open brings its window to the front.

Quitting the app preserves open windows for the next launch, while closing an individual window removes it. Closing the final window quits the app and restores that window next time.

AI agents connected over [MCP](/mcp/overview) target the last active window by default. They can inspect all open windows with [`list_workspaces`](/mcp/tools#list-workspaces), and every tool accepts an optional `workspace` argument to target a specific one.

### What stays in the app

User-level configuration stays in the app rather than inside a workspace folder:
- Saved connections, with credentials in the OS credential store ([details](/guide/connections#where-secrets-are-stored)). The folder records only the non-secret connection metadata its queries reference; see [`connections.yml`](#connections-yml).
- App settings, including S3 credentials and AI API keys.
- Recent workspaces list.

## Shared workspaces

A team can keep a workspace folder in a git repository. **File → Open from Git URL…** takes the repository's https or SSH address, asks where to put it, clones it into a new folder there and opens it. You see its SQL before anything runs.

sql.garden runs your own `git`, so your SSH keys and credential helpers apply, and it stores no tokens. Keep tokens and passwords out of the address. `garden.yml` must be at the root of the repository. Symlinks arrive as plain files, and submodules aren't fetched.

### Syncing

**File → Sync Shared Workspace…** fetches the repository and lists what would change before changing anything:

- Files only the repository changed are updated.
- For a file changed both there and here, you choose **Keep mine** or **Use theirs**. Files aren't merged line by line.
- Your other edits and new files stay as they are.

SQL that arrives is shown to you before its cards are restored.

Syncing works on folders opened with **Open from Git URL**. It never commits or pushes: to share your changes, commit and push with git. The clone is an ordinary git repository, and open windows [pick up changes](#editing-outside-the-app) you make with it. If you've made commits the repository doesn't have, sync asks you to use git instead.

`data/` is left out of the repository by default, so shared queries work best against [connections](/guide/connections#workspace-connections) or files loaded from a URL.

## Editing outside the app

You can edit workspace files while the folder is open in sql.garden (in an editor, via git, or with an AI agent). sql.garden watches the directory and reloads within a second of any change. **Files on disk always win**, and sql.garden never overwrites external edits.

When a reload happens, a notification summarizes what changed without losing your in-app state:
- Press **⌘Z** on the active tab to undo back to the pre-reload canvas state.
- The full pre-reload state across all tabs is backed up in `.garden/unsaved-canvas.json`.

Your active tab and viewport position stay put, and queries rerun against the updated canvas. If the change brings [SQL you haven't seen](#sql-that-changes-later), you're shown it first.

Tables live as files in `data/`:
- Drop a Parquet file into `data/` to load it as a table named after the file.
- Replace a file to reload the table.
- Delete a file to drop the table.

Files written by sql.garden itself (such as imported tables) don't trigger a reload.

::: details If an app save collides with an external edit
If you edit a canvas in the app at the exact moment a file changes on disk, sql.garden pauses auto-saving instead of overwriting your files and displays a banner. Click **Reload from folder** to accept the version on disk; your in-app state is preserved in `.garden/unsaved-canvas.json`.
:::

## Finding the folder

The workspace's name sits beside **DuckDB ready** in the toolbar; hover it for the path. On desktop, right-click it and choose **Reveal in Finder** (**Show in Explorer** on Windows) to open the folder. A template's window works the same way.

## Layout

```
my-workspace/
├── garden.yml                       format version, name, canvases in tab order
├── AGENTS.md                        short format guide for AI agents
├── connections.yml                  connections referenced by queries (no secrets)
├── queries/                         plain .sql files (optional; see Query files)
├── canvases/main/canvas.yml         node order and one layout line per node
├── explore/sales.yml                one saved Explore tab each
├── canvases/main/nodes/
│   ├── daily-temperature.query.sql  SQL with -- id: / -- name: header comments
│   ├── intro.note.md                Markdown with id/name front matter
│   ├── high-temp-by-city.chart.yml
│   ├── no-unmatched-trades.test.yml
│   └── wx_daily.table.yml
├── data/wx_daily.parquet            saved table data (gitignored by default)
└── .garden/                         local cache (row counts, run state; never committed)
```

- Moving a node modifies a single line in `canvas.yml`. Editing a query modifies only that node's file.
- Every node file has a stable `id` used by references (such as a chart's `source:`). Renaming a node renames its file, not its `id`.
- To add a node manually, drop a file with a unique `id` into `nodes/`. Nodes without a layout entry are placed below existing ones in filename order. [`sqlgarden new`](/cli/new) appends the node to `order` in `canvas.yml` automatically.
- No secrets are written to the folder. Secret fields in `connections.yml` use references: `{ keychain: ... }` or `{ env: ... }`.

### `connections.yml`

Whenever a query in the folder uses a saved connection (via `alias.schema.table`, `s3://bucket/...`, or by [targeting the connection directly](/guide/connections#choosing-where-a-card-runs)), sql.garden adds an entry to `connections.yml` so teammates and agents can see what the workspace depends on.

```yaml
connections:
  - id: conn_1765900000
    name: Prod replica
    alias: prod_replica            # alias referenced in SQL
    type: postgres
    host: db.internal
    port: 5432
    database: trading
    user: readonly
    options: {sslmode: require}
    password: {env: PROD_REPLICA_PASSWORD}
    read_only: true
```

- **No secrets on disk:** Passwords, S3 keys, and tokens are written as `{ env: ... }` references derived from the alias. If sql.garden can't parse a connection string into parts, it writes `dsn: { env: ALIAS_DSN }` instead of copying the raw string.
- **Append-only:** sql.garden never modifies or deletes existing entries, so hand-edits are preserved. Unused connections aren't written.
- **Direct connect:** The **Connections** panel lists entries from `connections.yml` under **This workspace**, resolved against the active [environment](/guide/connections#environments), so teammates can connect without configuring them manually. See [Workspace connections](/guide/connections#workspace-connections).
- **Flexible references:** Any field can use a reference, not just secrets. For example, `host: { env: WAREHOUSE_HOST }` lets one workspace switch between dev and prod.
- **CLI parity:** [`sqlgarden import`](/cli/import) writes the same format. Connection strings stored in the OS credential store become `dsn: { keychain: ... }` references pointing to the app's entry.

## Query files

SQL can also live as plain files under `queries/`, each optionally shown as a card. See [Query files](/guide/queries).

## Limits

- The [browser sandbox](/guide/installation#browser-sandbox) can't open workspace folders; it stores canvases in browser storage.

## See also

- [The `sqlgarden` CLI](/cli/): Import, validate, and test workspaces from the command line.
- [`get_workspace`](/mcp/tools#get-workspace) and [`list_workspaces`](/mcp/tools#list-workspaces): Let AI agents inspect open workspaces and file paths.
