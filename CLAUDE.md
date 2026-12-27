# sql.garden — Claude Code Instructions

## Working agreements

### Every new node type requires all three:
1. **MCP tool** — `add_<kind>_node`: its definition in `mcpToolDefs` (`mcp.go`, the MCP server's list) and in `anthropicTools` (`ai.go`, the in-app assistant's list), plus an `execTool` case in `ai.go`. Fields must be added to `CanvasAction` struct first. Return a stable node ID in the response text.
2. **Integration test** — Red/Green test scenarios in `cmd/mcp-test/main.go`: happy path, missing-required-field errors, and `tools/list` assertion updated to include the new tool name.
3. **Docs** — `docs/mcp/tools.md` updated with parameter table and description before the task is considered done.

Skipping any of the three means the feature is incomplete. The MCP suite must pass against a running app: `go run -tags no_duckdb_arrow ./cmd/mcp-test`.

### Every change keeps every surface in sync
The app, its MCP server, the docs site and the file format describe the same product, so a change isn't done until each of these matches it:
- **MCP:** tool definitions in `mcp.go` and `ai.go`, `docs/mcp/tools.md` and `docs/mcp/overview.md`, plus `cmd/mcp-test` scenarios (the suite must pass).
- **Docs site:** `docs/guide/*`, the CLI reference in `docs/cli/*` (one page per command: usage, options, examples, exit status; new tasks go in `recipes.md`), and the sidebar in `docs/.vitepress/config.mts`.
- **Web sandbox:** `usePersistence.web.ts`, web sample data, and `npm run build:web`. Say so in the docs when a feature is desktop-only.
- **Samples:** each built-in sample is `sampledata/<id>/` (its CSVs and a `canvas.json` of tables and nodes), embedded by `sampledata` (`sampledata/sampledata.go`) and used by the desktop app, the `sqlgarden init --template <id>` CLI, and the web sandbox. Keep `frontend/public/sampledata/` an exact copy, and list a new sample in `sampledata.Datasets` (`sampledata/sampledata.go`), `WEB_DATASETS` (`webSampleData.ts`), `SAMPLE_LAYOUTS` (`frontend/src/lib/sampleLayout.ts` and `internal/workspace/sample_layout.go`) and the docs' Sample datasets table. `go test` runs every sample's SQL and checks the copies match.
- **Menus and shortcuts:** `frontend/src/lib/menus.json` is the one list. The desktop menu bar (`menus.go`), the web sandbox's menu bar, the keyboard handler (`commands` in `App.vue`), the Help panel and `docs/guide/menus-shortcuts.md` all read it, so add an item there and a command in `App.vue`; `menus_test.go` and `menus.test.ts` check they agree.
- **Workspace format:** `internal/workspace`, the generated `AGENTS.md` text, the `sqlgarden` CLI and `rfcs/0001-workspace-format.md`.
- **Agent and contributor guides:** this file and `CONTRIBUTING.md`.

Every PR description has a **Surfaces checked** table: what changed on each surface, or why it didn't need to.

### Parameter naming conventions (MCP ↔ Go ↔ Frontend)
- MCP tool params use `snake_case` (e.g. `source_id`, `canvas_id`, `target_table`)
- `CanvasAction` struct uses Go exported camelCase with `json:"camelCase"` tags (e.g. `SourceID`, `TargetTable`)
- Frontend reads JSON keys directly — they must match the struct tags

### workspace is always optional
Every MCP tool accepts an optional `workspace` (which open window's workspace to act on; default: the last-focused window). It's added to every tool's schema in `mcp.go`'s `init`, so new tools get it for free; `callTool` resolves it to a session before `execTool` runs. Canvas actions are pushed only to the window showing that workspace.

### canvas_id is always optional
Every node-creation and import tool must accept an optional `canvas_id` parameter that targets a specific canvas tab. Omitting it defaults to the active canvas. Use the `withTarget` helper in `App.vue`'s `handleCanvasAction`.

### Sensitive areas
- **App state** — `state.db` and the OS credential store live in `internal/appstate`, shared by the app and the `sqlgarden connection` / `config` commands. The CLI writes while the app runs; the app sees other processes' commits through `PRAGMA data_version` (`appstate_watch.go`) and emits `app-state-changed`, which reloads connections, theme and AI settings. Secrets never come from a command-line argument. Environments (named variable sets, `sqlgarden env`) live there too and resolve `{ env: NAME }` in a workspace's `connections.yml`; workspace connections connect only from the user's click in the Connections panel (`envconns.go`), never automatically or over MCP, and keychain references are only allowed as a whole `dsn` pointing at a sql.garden connection.
- **Templates** (`templates_app.go`) — someone else's canvas. Its engine is locked (`lockEngine`: no files, network or extensions) and its store keeps everything in memory. DuckDB doesn't cover what Go does itself, so a new bound method or MCP tool that reads files, fetches URLs or connects for a session must check `a.locked(ctx)`. Template SQL must never reach an unlocked engine without the user reviewing it. Published templates come from the catalog in `community_app.go`: the frontend passes only an id, and everything downloaded is treated as hostile.
- **Server queries** (`postgres.go`) — a card whose connection has an empty schema is sent to Postgres as written. Read-only rests on each query running in a READ ONLY transaction through the extended protocol (one statement), so keep both. `sqlgarden run --on` (`cmd/sqlgarden/server.go`) makes the same promise, always read-only, and takes the connection only from the command line, never from a workspace file; what both rely on is in `internal/pg`. Tests need a throwaway database in `SQG_TEST_POSTGRES` and are skipped without it.
- **Query variables** (`internal/params` and `frontend/src/lib/params.ts`) — the two must agree; add cases to `internal/params/testdata/cases.json`. A variable becomes one quoted literal, so every place that runs a card's SQL must fill it in first (`boundSql` in the app, `params.Bind` in Go). Never paste a value into SQL any other way.
- **Query files** (`internal/workspace/queries.go`) — `queries/*.sql` is the source of truth for its cards. A node is written to a file only when its id is that file's path inside the folder (`isFileNode`), since `file` in app state is otherwise a path anything could name. Such cards never run by themselves.
- **Workspace trust** (`trust_app.go`) — a folder the app hasn't opened before loads only after the user sees its SQL. Every new way of opening a folder must call `a.admit`; `rememberWorkspace` marks a folder trusted, so call it only after that. SQL that later arrives in a trusted folder is reviewed too (`sqlreview_app.go`): the window must pass a folder's state through `UnapprovedSQL` before restoring any card from it, and a new field that holds code must be added to `codeKeys`.
- **Shared workspaces** (`gitclone_app.go`, `gitsync_app.go`) — a cloned repository is someone else's. Only https and SSH, no symlinks, hooks or submodules, and a fresh clone forgets earlier trust for its path. git runs programs named in a repository's config, so sync works only on folders sql.garden cloned. It never commits or pushes, and never replaces a file the user changed without their choice.
- **Persistence migrations** — adding fields to persisted node types requires handling in both `usePersistence.ts` (desktop) and `usePersistence.web.ts` (web). Serialize and deserialize explicitly — no spread operators over unknown shapes.
- **Wails bindings** — `frontend/bindings/` is generated by Wails v3. Don't edit it manually; run `wails3 task common:generate:bindings` (or any `wails3 dev` / `wails3 task` build) after changing Go method signatures, and commit the output — CI and the web build use the committed copy.
- **DuckDB sessions** — each open workspace is a `session` (`session.go`) with its own DuckDB engine: one connection (`SetMaxOpenConns(1)`), not goroutine-safe, so calls are serialized. Reach it with `a.sess(ctx).duck`, never a shared field. Bound methods that touch DuckDB take `ctx context.Context` first (Wails fills it in with the calling window and leaves it out of the JS bindings); MCP and other non-window code passes `context.Background()`, which means the active session.
- **Windows and events** — each window shows one session; a workspace is open in at most one window (`windows.go`). Wails delivers every custom event to every window, so send window-specific events with `Window.EmitEvent` (or `emitToCurrent` for menu actions), never `app.Event.Emit`; the frontend drops events whose `sender` is another window.

### Compute & build efficiency (for local dev and agents)
- **Always pass `-tags no_duckdb_arrow` to Go commands** (`go test`, `go vet`, `go build`, `go run`). Alternating between default tags and `no_duckdb_arrow` thrashes Go's build cache and compiles 48 extra packages (including `apache/arrow-go/v18` + Arrow CGO bindings) that sql.garden never uses.
- **Keep the inner test loop targeted:** linking the root `sql.garden` package links Wails and the ~100 MB static `libduckdb.a`. During iteration, run the specific package or test (`go test -tags no_duckdb_arrow ./internal/workspace` or `-run TestFoo`) and reserve `go test -tags no_duckdb_arrow ./...` for final verification before opening a PR. Similarly, run `npx vitest run <file>` while iterating on frontend changes before running the full `npm test`.
- **Avoid redundant `vue-tsc -b` runs:** `vue-tsc -b` accounts for ~80% of frontend build CPU. When verifying both desktop and web builds, run `npm run typecheck` (or `npx vue-tsc -b`) once, then `npm run build:desktop:only` and `npm run build:web:only` (or `npx vite build` / `npx vite build --config vite.web.config.ts`).
- **Don't run `wails3 task` when only Go changed** (unless Go method signatures changed and `frontend/bindings/` needs regenerating): `go build -tags no_duckdb_arrow .` or `go build -tags no_duckdb_arrow ./cmd/sqlgarden` skips `go mod tidy`, bindings generation, and frontend bundling.
- **Avoid concurrent CGO DuckDB links:** don't run multiple `go build` / `go test` processes that link `go-duckdb` in parallel on the same machine — they contend heavily on CPU, RAM, and Go's build cache.
- **Avoid blocking `sleep` loops on CI/releases:** prefer background monitors or non-blocking status checks over long `until gh pr checks ...; do sleep 10; done` polling loops.
