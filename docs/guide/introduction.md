[![GitHub Stars](https://img.shields.io/github/stars/immannino/sql.garden?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden)
[![Latest Release](https://img.shields.io/github/v/release/immannino/sql.garden?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden/releases/latest)
[![License](https://img.shields.io/badge/license-GPL--3.0-18b569?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden/blob/main/LICENSE)
[![Build Status](https://img.shields.io/github/actions/workflow/status/immannino/sql.garden/deploy.yml?style=flat-square&labelColor=0c0e14&color=18b569)](https://github.com/immannino/sql.garden/actions)

# Introduction

sql.garden is a local desktop app for querying and exploring data on an infinite canvas. It runs [DuckDB](https://duckdb.org) in-process on your machine, so you can work with local files and live databases without spinning up a server.

## How it works

You lay out SQL queries, charts, tables, tests, and Markdown notes on a freeform canvas.

- **Local DuckDB engine:** Query Parquet, CSV, JSON, SQLite, DuckDB files, S3-compatible buckets, and live Postgres or MySQL databases.
- **Visual workspace:** Arrange queries and charts side by side, group related work into sections, and export canvases as standalone HTML reports.
- **Plain-file workspaces:** Save canvases as SQL, Markdown, and YAML files so you can review them in git or edit them from any editor.
- **Local MCP server:** Connect Claude, Cursor, Windsurf, or any MCP client to query tables and manipulate the canvas directly.

sql.garden is built for ad-hoc exploration, analysis, and lightweight dashboards rather than production database administration.

## Architecture

```
┌─────────────────────────────────┐
│          Desktop App            │
│  ┌──────────┐  ┌─────────────┐  │
│  │  Vue 3   │  │   Go/Wails  │  │
│  │ Frontend │◄─►│   Backend   │  │
│  └──────────┘  └──────┬──────┘  │
│                        │        │
│                ┌───────▼──────┐ │
│                │   DuckDB     │ │
│                │ (in-process) │ │
│                └──────┬───────┘ │
└───────────────────────┼─────────┘
                        │
          ┌─────────────▼──────────────┐
          │     MCP Server :37421      │
          │  Claude / Cursor / etc.    │
          └────────────────────────────┘
```

- **Frontend:** A Vue 3 app embedded with Wails. In the web sandbox, it runs as a standalone browser SPA using DuckDB-Wasm.
- **Backend:** A Go process that manages the in-process DuckDB instance and exposes it to the frontend over Wails bindings and to AI tools over MCP.
- **MCP server:** Listens on `http://127.0.0.1:37421/mcp` for local MCP clients.

## Open source

sql.garden is licensed under [GPL v3](https://github.com/immannino/sql.garden/blob/main/LICENSE). Source code is available on [GitHub](https://github.com/immannino/sql.garden).
