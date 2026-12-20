# MCP Overview

sql.garden runs a local [Model Context Protocol](https://modelcontextprotocol.io) server on `http://127.0.0.1:37421/mcp`. Any MCP-compatible AI tool can connect to it and control the canvas programmatically.

## What the agent can do

- Query tables and inspect schemas
- Add query nodes, chart nodes, markdown notes, and sections to the canvas
- Import files from disk, URLs, or S3
- Move, resize, and color nodes
- Materialize query results as persistent tables
- Clear the canvas, fit the view, or rerun everything on it
- See whether the canvases are in a [workspace folder](/guide/workspaces), where the agent can also edit the files directly
- See the workspace's connections and what each needs, without connecting them
- Work in any open window: tools act on the window you used last, or on the `workspace` they name

## Supported clients

| Client | Method |
|--------|--------|
| Claude Desktop | `claude_desktop_config.json` |
| Claude Code | `claude mcp add` CLI command |
| Cursor | `.cursor/mcp.json` |
| Windsurf | MCP settings panel |
| Any MCP client | HTTP streamable transport at `:37421/mcp` |

## How it works

The MCP server starts automatically when sql.garden launches. It binds to `127.0.0.1:37421` — localhost only, never exposed to the network.

Each tool call is executed synchronously against the live DuckDB instance and canvas state. Results are returned as plain text so any model can consume them.

## Security

Binding to localhost keeps the network out, but web pages in your browser can still send requests to `127.0.0.1`. To stop a website from calling tools (for example `run_query`) behind your back, the server rejects:

- requests whose `Origin` header isn't the sql.garden app window itself. Browsers always send `Origin` on cross-site requests; MCP clients (Claude Code, Claude Desktop through the bridge, Cursor, Windsurf) don't, so they aren't affected;
- requests whose `Host` header isn't `127.0.0.1:37421`, `localhost:37421` or `[::1]:37421`. This blocks DNS-rebinding attacks.

Rejected requests get `403` and are logged as `sql.garden MCP: rejected request …`.
