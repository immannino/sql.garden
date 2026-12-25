# MCP Configuration

## Claude Desktop

Add `sql-garden` to your Claude Desktop config file:
- **macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
- **Linux:** `~/.config/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "sql-garden": {
      "url": "http://127.0.0.1:37421/mcp"
    }
  }
}
```

You can also open **Settings → MCP** in sql.garden and click **Auto-configure Claude Desktop** to write this automatically. It keeps your other servers, and leaves a file that isn't valid JSON unchanged.

Restart Claude Desktop after saving.

## Claude Code

```bash
claude mcp add --transport http sql-garden http://127.0.0.1:37421/mcp
```

## Cursor

Add to `.cursor/mcp.json` in your project root (or your global Cursor MCP config):

```json
{
  "mcpServers": {
    "sql-garden": {
      "url": "http://127.0.0.1:37421/mcp"
    }
  }
}
```

## Windsurf

Open **Windsurf → Settings → MCP Servers → Add Server** and set:
- **Transport:** HTTP
- **URL:** `http://127.0.0.1:37421/mcp`
- **Name:** `sql-garden`

## Verifying the connection

With sql.garden running, list the registered tools from a terminal:

```bash
curl -s http://127.0.0.1:37421/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}' \
  | jq '.result.tools[].name'
```

You should see the list of available tool names.
