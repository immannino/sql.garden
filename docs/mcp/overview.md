# MCP Overview

sql.garden exposes a local [Model Context Protocol](https://modelcontextprotocol.io) server at `http://127.0.0.1:37421/mcp`. Any MCP-compatible client can connect to inspect data, run queries, and edit the canvas.

## Capabilities

- Query tables and inspect schemas
- Add query, chart, markdown, test, exercise, ingest, and section nodes
- Import local files, remote URLs, or S3 objects
- Move, resize, and color nodes
- Materialize query results into persistent DuckDB tables
- Clear the canvas, fit the viewport, or rerun all nodes
- Detect whether a window is backed by a [workspace folder](/guide/workspaces) so the agent can edit files directly
- Inspect workspace connections and missing variables (without connecting them)
- Target any open window via the optional `workspace` parameter (defaults to the last active window)

## Supported clients

| Client | Configuration |
|--------|---------------|
| Claude Desktop | `claude_desktop_config.json` |
| Claude Code | `claude mcp add` CLI command |
| Cursor | `.cursor/mcp.json` |
| Windsurf | MCP settings panel |
| Any MCP client | Streamable HTTP transport at `http://127.0.0.1:37421/mcp` |

## How it works

The MCP server starts automatically with the desktop app and binds to `127.0.0.1:37421` (loopback only, never exposed on the network).

Tool calls run synchronously against the live DuckDB instance and canvas state, returning plain-text results.

## Security

Binding to localhost blocks remote traffic, but web pages open in your browser can still attempt cross-origin requests to `127.0.0.1`. To prevent websites from invoking tools like `run_query`, the server rejects:

- Requests with an `Origin` header that doesn't match the sql.garden app window. Browsers attach `Origin` to cross-site requests, while desktop MCP clients (Claude Code, Claude Desktop, Cursor, Windsurf) don't.
- Requests whose `Host` header isn't `127.0.0.1:37421`, `localhost:37421`, or `[::1]:37421`, blocking DNS-rebinding attacks.

Rejected requests receive `403` and log `sql.garden MCP: rejected request …`.
