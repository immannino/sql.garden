# 🌱 sql.garden

[![GitHub Stars](https://img.shields.io/github/stars/immannino/sql.garden?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden)
[![Latest Release](https://img.shields.io/github/v/release/immannino/sql.garden?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden/releases/latest)
[![License](https://img.shields.io/badge/license-GPL--3.0-18b569?style=flat-square&labelColor=0c0e14)](https://github.com/immannino/sql.garden/blob/main/LICENSE)
[![Build](https://img.shields.io/github/actions/workflow/status/immannino/sql.garden/deploy.yml?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden/actions)

An infinite canvas for your data. Query, visualize, and explore with DuckDB running in-process. Wire up AI agents via MCP. Your data never leaves your machine.

**[sql.garden](https://sql.garden)** · **[Docs](https://sql.garden/guide/introduction)** · **[Sandbox](https://sql.garden/sandbox)**

![A sql.garden canvas with queries and charts](docs/public/screenshots/canvas-dark.webp)

---

## Features

- **Infinite canvas** — place SQL query nodes, charts, tables, and markdown notes anywhere; pan and zoom freely
- **Documents and dashboards** — read a canvas top to bottom, or lay chosen cards out as a dashboard with filters and refresh
- **Local DuckDB** — in-process, no servers; query Parquet, CSV, JSON, live databases, and S3-compatible stores at native speed
- **MCP server** — exposes a local Model Context Protocol server so Claude, Cursor, and Windsurf can control the canvas autonomously
- **S3 / object storage** — import directly from AWS S3, Cloudflare R2, or MinIO using `s3://` URIs
- **Database connections** — connect to Postgres, MySQL, and SQLite alongside your local files
- **Browser sandbox** — a WebAssembly build runs at [sql.garden/sandbox](https://sql.garden/sandbox) with no install required

## Download

| Platform | Link |
|----------|------|
| macOS (Apple Silicon / Intel) | [Latest release](https://github.com/immannino/sql.garden/releases/latest) |
| Windows 10+ | [Latest release](https://github.com/immannino/sql.garden/releases/latest) |
| Browser | [sql.garden/sandbox](https://sql.garden/sandbox) |

## MCP quick start

With sql.garden running, add this to your AI tool's config:

**Claude Desktop / Claude Code** (`~/.claude/claude_desktop_config.json`):
```json
{
  "mcpServers": {
    "sql-garden": {
      "url": "http://127.0.0.1:37421/mcp"
    }
  }
}
```

Or via CLI:
```bash
claude mcp add --transport http sql-garden http://127.0.0.1:37421/mcp
```

Then ask your agent:
> "Import the orders table from S3, run a revenue-by-month query, and add a bar chart."

See the [MCP tool reference](https://sql.garden/mcp/tools) for every tool.

## Building from source

**Prerequisites:** Go 1.26+, Node 22+, [Wails v3](https://wails.io)

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0

git clone https://github.com/immannino/sql.garden
cd sql.garden

# Dev mode (hot reload)
wails3 dev

# Production builds, written to bin/
wails3 task darwin:package            # macOS .app for this machine's architecture
wails3 task darwin:package:universal  # macOS .app, arm64 + amd64
wails3 task windows:build             # Windows .exe
```

Builds pass the `no_duckdb_arrow` tag by default (set in `Taskfile.yml`): the app doesn't use DuckDB's Arrow API, and those bindings fail to link in production builds.

### Web sandbox only

```bash
cd frontend
npm ci
npm run build:web        # outputs to frontend/dist-web/
npm run dev:web          # local dev server
```

### Docs

```bash
cd docs
npm install
npm run dev              # local VitePress dev server at :5173
```

## Project structure

```
sql.garden/
├── app.go               # Wails app — DuckDB, S3, canvas state
├── ai.go                # AI/MCP tool implementations
├── mcp.go               # MCP server (port 37421)
├── store.go             # Where a window's canvases live: state.db or a workspace folder
├── internal/appstate/   # The app's own state.db and OS credential store (shared with the CLI)
├── internal/workspace/  # Workspace folder format: read, write, lint
├── cmd/sqlgarden/       # The sqlgarden CLI
├── frontend/            # Vue 3 frontend (desktop + web builds)
├── website/             # Astro landing page → sql.garden/
├── docs/                # VitePress documentation → sql.garden/
├── cmd/mcp-test/        # Integration test suite for MCP tools
└── build/               # Wails build assets (icons, entitlements)
```

## License

sql.garden is open source under the [GNU General Public License v3.0](LICENSE).

Copyright © 2024–2026 Tony Mannino
