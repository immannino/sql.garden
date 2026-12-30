# Quick Start

## 1. Open the app

Launch sql.garden to start on an empty canvas.

## 2. Import data

Drag and drop a CSV or Parquet file, or a [folder of them](/guide/import#folders), onto the canvas. It loads into DuckDB and appears as a table node.

You can also click **Import** in the toolbar (**File → Import Data…**, **⌘I**):
- **Files:** Pick local files (CSV, TSV, Parquet, JSON, JSONL), or paste a public URL or `s3://` URI. Configure S3 credentials under **Settings → S3 Storage**.
- **Paste:** Paste CSV, TSV, or JSON directly from your clipboard.

If you want sample data to start with, select **File → Open Sample…** to open a pre-built canvas.

## 3. Write a query

Click **SQL** in the bottom toolbar (or press **Q**) to add a query node. Write your SQL and press `⌘ Enter` (macOS) or `Ctrl Enter` (Windows) to run it.

```sql
SELECT *
FROM your_table
LIMIT 100
```

Results appear directly below the editor.

## 4. Add a chart

Click **Chart** in the bottom toolbar (or press **C**), select the query node as its data source, pick a chart type, and map your columns to axes. The chart updates automatically whenever you rerun the query.

## 5. Connect an AI agent

Open **Settings → MCP**, copy the config snippet, and add it to your AI tool. Then try a prompt like:

> "Show me the top 10 customers by revenue from the orders table and add a bar chart."

See the [MCP overview](/mcp/overview) for setup details.
