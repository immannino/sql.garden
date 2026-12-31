# RFC 0001: Workspace format

- **Status:** Accepted (2026-12-17). Open-question decisions are recorded below.
- **Implementation:** the `sqlgarden` CLI (import, validate, check); the desktop app opens and saves workspace folders (opt-in). It watches open folders (decision 6 below) by polling file sizes and times about twice a second: outside edits reload the canvas in place, the file wins, and the app's previous version is an undo step on the active tab and is kept in `.garden/unsaved-canvas.json`. The undo point covers the active tab only; other tabs' previous versions are in that file. `connections.yml` is written by the app and `sqlgarden import` (the saved connections a workspace's queries use) and read by the app, which lists its entries in the Connections panel and connects one when the user clicks Connect, resolving references against the active environment (see that section).
- **Created:** 2026-12-15
- **Scope decisions this follows:** positioning as an agent-native data workspace; an open plain-file format (a commitment); local-first sync that users solve with their own tools; secrets never in the workspace.

## Summary

A sql.garden workspace becomes a **folder of plain files**:
- canvases, nodes and connection settings that a person, git or an agent can read and edit;
- table data stored as parquet;
- a local cache folder that's never meant to be shared.

The desktop app, the MCP server and a new `sqlgarden` CLI all read and write this folder. SQLite stops being the source of truth and becomes a cache and index.

## Motivation

Today a workspace is one JSON string in the `canvas_state` table of `~/Library/Application Support/sql.garden/state.db`. Saved tables are parquet files listed in a side table, and connection strings, passwords included, are plain text in `saved_connections`. As a result:

- **Agents can only work through MCP.** An agent like Claude Code can't read or edit a canvas directly, so the 86 MCP tools are the only way in.
- **Nothing is diffable.** Moving a node rewrites a whole JSON blob, so git, code review and history are useless.
- **No sync.** The data is a single SQLite file holding a mix of state. You can't sync it with git, Litestream, rsync or a shared drive without risking corruption.
- **No headless runs.** Checks and reconciliations only run while the app window is open, because nothing outside the app understands the data.
- **Secrets are mixed in with content.** You can't share a canvas without also sharing credentials.

## Goals

1. **Readable and editable by hand and by agents.** Common edits (change SQL, add a note, move a node) touch one file, ideally one line.
2. **Diff-friendly.** Content, layout and runtime state live in separate files, so a diff shows only what you changed.
3. **Sync with your own tools.** The folder can be synced with git, Litestream, rsync or iCloud. No hosted service is required.
4. **No secrets in the folder, ever.**
5. **Headless.** The `sqlgarden` CLI can validate, run and check a workspace with no UI.
6. **Versioned and forward-safe.** The format has a version, and a reader rejects a version it doesn't understand instead of corrupting it.
7. **Lossless round-trip** with today's canvas state and `.sql.garden.json` bundles.

## Non-goals

- Real-time multiplayer or merging concurrent edits from several people (out of scope).
- A hosted sync service.
- Storing query *results* in the format. Results are always recomputed, except for tables saved on purpose.

## Layout

```
my-workspace/
├── garden.yml                  # manifest: format version, name, canvases, settings
├── AGENTS.md                   # generated: how to read and edit this folder (for LLMs)
├── connections.yml             # connection definitions, with no secrets
├── queries/                    # plain .sql files with optional comment metadata
├── canvases/
│   └── main/
│       ├── canvas.yml          # canvas name + layout of every node (one line per node)
│       └── nodes/
│           ├── daily-temperature.query.sql
│           ├── monthly-precipitation.chart.yml
│           ├── quickstart.note.md
│           ├── recon-breaks.test.yml
│           ├── wx_daily.table.yml
│           └── ...
├── data/
│   └── wx_daily.parquet        # saved tables (one parquet per table)
├── .garden/                    # local only (gitignored): cache, history, run logs
│   ├── index.db                # SQLite cache/index (rebuildable from files)
│   ├── runs/                   # check/run results, ingest timestamps
│   └── history/                # per-node SQL history
└── .gitignore                  # generated; ignores .garden/ and (by default) data/
```

### `garden.yml`

```yaml
format: 1                       # major format version; readers reject > supported
name: Ops triage
canvases: [main, recon]         # tab order; folder names under canvases/
active: main
settings:
  theme: dark
```

### `canvas.yml`: layout separate from content

```yaml
id: tab_1
name: Main
layout:
  q_7f3a: { x: 120, y: 80, w: 480, h: 320, color: "#6366f1" }
  c_19bd: { x: 640, y: 80, w: 520, h: 360, color: "#f59e0b", view: chart-only }
  s_0001: { x: 80, y: 40, w: 1200, h: 520, color: "#334155", section: Weather }
```

- One line per node, sorted by ID, so moving a node is a one-line diff.
- `order` lists node ids. `manual_order: true` means someone arranged that list, and it is the order of the document view and report; without it they order cards by position.
- `views` lists named views of the canvas. Each has an `id`, a `name`, the ids of the `cards` it shows, in order, and optionally `show`, which maps a query's id to `result` or `sql`. A view is a document unless it has `kind: dashboard`, which draws the cards as a grid and may set `every` (seconds between re-runs of its read-only queries: 30, 60 or 300). `beside` lists cards that share a row with the card before them (at most four to a row, never across sections), and `widths` maps a card's id to columns of twelve (3 to 12). `follows` names a section, and the view's `cards` are kept to that section and what's in it. The cards stay on the canvas: a view without `follows` doesn't pick up new ones by itself, ids that no longer exist are ignored, and `hide_in_document` doesn't apply to it. Which view is on screen is not stored in the folder.

  ```yaml
  views:
    - id: view_oncall
      name: On-call
      cards: [s_0001, q_7f3a, c_19bd]
      show: {q_7f3a: result}
  ```

- Sections are entries in the layout with a `section:` name. Membership stays geometric, as it is today.
- `hide_on_canvas: true` and `hide_in_document: true` on a layout line hide that card or section, and what a section holds, from that view. Hidden cards still run.
- `doc_view: result` or `doc_view: sql` on a query's layout line shows only that part of it in the document and report; without it both show.
- A layout entry without a node file is ignored with a warning. A node file without a layout entry is placed automatically, below the others, in `order` and then by file name. This makes it safe for an agent to just drop a new file in. `sqlgarden new` also adds the new id to the end of `order`, so nodes it adds stack in the order they were added.

### Explore tabs: `explore/<name>.yml`

One file per saved Explore tab. `garden.yml` lists them in tab order under `explore:`; unlisted files follow by name.

```yaml
id: tab-4k2f9a
name: Sales
dashboard: true
tree: { kind: split, id: split-1, dir: row, ratio: 0.5, a: { kind: pane, id: card-1, view: node }, b: { kind: pane, id: query-1, view: query } }
panes:
  card-1: { nodeId: c_19bd }
  query-1: { sql: SELECT 1 }
```

`tree` splits the space (`dir` is `row` or `column`) down to panes, whose `view` is `query`, `chart`, `schema`, `node` (a canvas card) or `files`. `panes` holds what each shows, by pane id; ids are unique across files. SQL in a tab is reviewed like a card's. A file that can't be loaded is reported and left alone.

### Query files

`queries/**/*.sql` are queries in their own right; the file is the source of truth. Optional leading comment lines (`name`, `description`, `dialect: duckdb|postgres`, `connections`, `canvas`, `card`, `tags`) are metadata; every other line, including `-- param:`, is the SQL.

A file with a `canvas:` line (and not `card: false`) is a query node on that canvas, with the file's path as its id and no file in `nodes/`. `canvas.yml` holds its layout, its own settings, and a connection picked in place of the suggested one. Writers edit the file only when the card's name or SQL changes, and mark it `card: false` when the card is deleted. A writer only ever writes a card to the `queries/*.sql` path that is its id, inside the folder. Such a card doesn't run until the user runs it.

### Node files

The file name is `<slug>.<kind>.<ext>`. The slug is readable and changes when you rename the node; the `id` inside the file never changes. Choosing a file type per kind means editors, linters and LLMs see SQL as SQL and Markdown as Markdown.

| Kind | Extension | Content |
|---|---|---|
| query | `.query.sql` | SQL body, with a comment header. A `-- param:` line ends the header: it declares a query variable and belongs to the SQL |
| note (markdown) | `.note.md` | Markdown, with YAML front matter |
| chart | `.chart.yml` | chart spec; `source:` node ID or inline `sql:` |
| test | `.test.yml` | `sql`, assertion, schedule |
| exercise | `.exercise.yml` | prompt, starter SQL, checks |
| ingest | `.ingest.yml` | generator SQL or URL, target, interval |
| table / data | `.table.yml` / `.data.yml` | column metadata and casts; rows in `data/<name>.parquet` |
| section | none | layout only (in `canvas.yml`) |

**Query.** It's plain SQL, so any SQL tool can run it as-is:

```sql
-- id: q_7f3a
-- name: Daily Temperature
-- view: false
-- refresh: 0
SELECT date, city, temp_high_c
FROM wx_daily
WHERE date >= current_date - INTERVAL 30 DAY;
```

**Note:**

```markdown
---
id: m_42aa
name: quickstart
---
# Welcome
...
```

**Chart:**

```yaml
id: c_19bd
name: Monthly Precipitation by City
source: q_7f3a          # or: sql: | SELECT ...
type: barY
x: month
y: precip_mm
color: city
```

**Test** (the base for checks and reconciliation):

```yaml
id: t_0b11
name: No unmatched trades
sql: |
  SELECT * FROM trades t
  LEFT JOIN fills f USING (trade_id)
  WHERE f.trade_id IS NULL
assert: no_rows          # no_rows | scalar_equals | row_count
schedule: 300            # seconds; 0 = manual
```

### What goes where

| Kind of data | Where | Shared or synced? |
|---|---|---|
| Content: SQL, markdown, chart specs, checks | node files | yes |
| Layout: positions, sizes, colours, view modes | `canvas.yml` | yes |
| Saved table data | `data/*.parquet` | excluded from git by default; one toggle to include |
| Runtime state: row counts, `lastRunAt`, test history, SQL history | `.garden/` | no |
| Secrets | OS keychain or environment variables | never in the folder |

Today `sqlHistory`, `rowCount`, `lastRunAt`/`lastRowsAdded` and test `history` are saved inside the node. Under this format they move to `.garden/`, so running a query never changes a shared file.

### `connections.yml`: no secrets

```yaml
connections:
  - id: conn_pg_prod
    name: Prod replica
    type: postgres
    host: db.internal
    port: 5432
    database: trading
    user: readonly
    password: { env: PG_PROD_PASSWORD }   # filled in from the active environment
    read_only: true          # default true; writes are opt-in per connection
  - id: conn_s3
    name: Recon drops
    type: s3
    region: us-east-1
    credentials: { env: AWS_PROFILE }
```

- Secret fields only accept a reference: `keychain:` or `env:`. A plain-text secret in this file is rejected when the file is read.
- **As implemented:**
  - **When entries are added:** the app adds an entry when a saved query first uses a connection: its `alias` followed by a dot, or for S3 its `s3://bucket/`, or when a card's `connection` field (`{catalog, schema}`, on query, chart and test nodes; an empty `schema` means the SQL runs on the Postgres server; a query card there with `asTable: true` also offers its result as a DuckDB table named after it) names it. `sqlgarden import` does the same from `state.db`.
  - **Existing entries:** never changed or removed, so hand edits survive.
  - **Entry fields:** `id`, `name`, `alias`, `type`, the connection string's non-secret parts (`host`, `port`, `database`, `user`, `path`, `bucket`, `prefix`, `region`, `endpoint`, plus other query parameters under `options`) and `read_only`.
  - **Secrets:** become `{ env: <ALIAS>_PASSWORD }` (`_TOKEN`, `_ACCESS_KEY_ID`, `_SECRET_ACCESS_KEY`).
  - **Connection strings that can't be split:** they're never copied. The entry gets `dsn: { env: <ALIAS>_DSN }`, or `dsn: { keychain: sql.garden/connection:<id> }` when `import` finds it in the credential store.
  - **Reading:** the app lists the file's entries in the Connections panel (except those with the alias of a saved connection) and connects one only when the user clicks Connect. A workspace can come from anyone, so nothing connects on its own and MCP can list entries (`list_workspace_connections`) but not connect them.
  - **References anywhere:** any field may be `{ env: NAME }`, not only secrets, so hosts, databases and paths can differ per environment. `{ env: NAME }` resolves from the app's active *environment* (named sets of variables in `state.db`, secret values in the credential store, managed in Settings or with `sqlgarden env`), then from the process environment.
  - **Keychain references:** only `dsn: { keychain: sql.garden/connection:<id> }` (the user's own saved connection string). A keychain reference in any other field or to any other entry is rejected by the app and by `sqlgarden lint`, so a workspace can't send another secret to a host it names.
- The in-app DuckDB engine is always writable. Any other connection is read-only unless `read_only: false`.

## Data storage (open decision, see Open Discussion Items #7)

**Recommendation: one parquet file per saved table in `data/`, with DuckDB running in memory and loading from them** (or from a cache in `.garden/`).

| | Parquet per table (recommended) | One `workspace.duckdb` file |
|---|---|---|
| Sync with your own tools | file-level, only changed tables move | the whole file changes on any write |
| Readable by other tools | pandas, polars, Spark, DuckDB | DuckDB only |
| Locking | none | one writer process at a time |
| Large data / fast startup | loads on open (lazy views possible) | instant, larger than RAM |
| Fit with today's code | matches the current snapshots | new code |

Large or external data doesn't need copying. A table file can point at a source instead of storing rows:

```yaml
id: d_9c01
name: eod_positions
external: s3://recon-drops/eod/2026-12-15/*.parquet   # read in place, never copied
```

## Agents

- `AGENTS.md` is generated at the workspace root. It's a short guide to this format: file kinds, ID rules, "drop a node file in and it gets placed automatically", and "never write secrets". It's regenerated when the format version changes.
- The app watches the folder and reloads changed files. The file on disk always wins. The app writes atomically (write a temp file, then rename).
- MCP tools keep working; they write the same files.
- Validation: `sqlgarden validate` checks the folder against JSON Schemas published with the app (`schemas/v1/*.json`).

## CLI (first version)

```
sqlgarden init     [<folder>] [--template blank|sample|ci] [--open]
sqlgarden open     [<workspace>]        # in the desktop app
sqlgarden new      query|note|test|chart|canvas <name>   # writes a node file with a new id
sqlgarden run      <query name|id> | -e <sql>  [--format table|csv|json] [--on <connection>]
sqlgarden lint     [<workspace>]        # schema + reference checks (was: validate)
sqlgarden test     [<workspace>]        # runs test nodes; exit 1 if any fail (was: check)
sqlgarden audit    [<workspace>]        # lint + secrets, unset env vars, missing or large data
sqlgarden info     [<workspace>]
sqlgarden ls       [<workspace>]        # cards, ids and variables
sqlgarden import   <state.db> [<workspace>]
sqlgarden export   <workspace> --format json|csv|parquet   # not built yet
```

Commands find the workspace by walking up from the current folder to `garden.yml`, or take `-w <folder>`. `run` reads `data/` tables and views. With `--on`, it sends the SQL to one of the user's saved Postgres connections, read-only; the connection is never taken from the workspace's files.

The CLI is built from the same Go core as the app. `test` is what runs reconciliations and system checks in cron or CI.

## Migration and compatibility

- **Existing users:** on first launch after the upgrade, the app exports `state.db` into a workspace folder (default `~/sql.garden/Default/`) and keeps `state.db` as a read-only backup. This is lossless; it's tested by a round-trip.
- **`.sql.garden.json` bundles** stay supported for import. Packs can become zipped workspace folders later, which is one format to maintain instead of two.
- **Web sandbox:** unchanged at first, using IndexedDB. Later it can import and export a workspace as a zip.

## Open questions

1. ✅ **Workspace location (decided 2026-12-15): open any folder**, like VS Code (File → Open Folder…, a recent-workspaces list, `sqlgarden://open?path=`). Migration still creates a first workspace at `~/sql.garden/Default/`. Still open: several workspaces open at once (one per window) vs one at a time.
2. ✅ **Node IDs (decided 2026-12-17): keep random IDs; slugs name the files.** A node's `id:` (e.g. `q_7f3a`) is what other nodes reference (`source: q_7f3a`), so renaming a node never breaks a chart → query link. The file name is the slug (`nodes/driver-standings.query.sql`) so diffs read well. Renaming a node renames its file; the reader matches files to layout entries by `id`, never by file name.
3. ✅ **Table data in git (decided 2026-12-15): `data/` is left out of git by default, and easy to include.** The generated `.gitignore` puts `data/` in its own commented block, so including it means deleting one line. `garden.yml` gets `share_data: false`; the app offers a "Include table data in sync" toggle that flips it and rewrites the block. A table can be pinned individually with `share: true` in its `.table.yml`. Above ~50 MB, the app suggests Git LFS.
4. ✅ **Chart spec (decided 2026-12-17): keep today's flat fields for format 1.** `.chart.yml` stores `type`, `x`, `y`, `color`, labels and formats as the app does now. A Vega-Lite export can come later as a separate command; it doesn't change the stored format.
5. ✅ **Schedules (decided 2026-12-15): the file suggests, each host decides.** `schedule:` in a node file records the intended cadence and is shared. A schedule only runs on a host where it's switched on (a "Run schedules on this machine" toggle, plus any interval overrides), stored in `.garden/` and never synced. `sqlgarden check`/`run` ignore `schedule:`; cron or CI decides when they run. This prevents duplicate runs across synced copies and duplicate ingest appends.
6. ✅ **Conflicts (decided 2026-12-17): the file wins, and the app keeps a local undo point.** When a watched file changes under a node with unsaved edits, the app reloads from disk, shows a toast, and pushes its in-memory version onto the undo stack so Cmd+Z brings it back.
7. ✅ **The `.garden/index.db` cache (decided 2026-12-17): query history, run logs and the schema cache only.** Everything in it can be rebuilt or lost without losing work; nothing authoritative lives there.

## Rollout

1. Accept this RFC and publish JSON Schemas for format 1.
2. Go reader/writer with round-trip tests against today's state, plus `sqlgarden validate` and `check`.
3. The app reads and writes the folder; SQLite becomes the cache; migration on first launch.
4. Folder watching for edits from agents; `AGENTS.md` generation.
5. Move the documentation into `docs/` once accepted.
