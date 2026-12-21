# Importing Data

## Drag and drop

Drop any supported file directly onto the canvas. sql.garden detects the format and loads it into DuckDB automatically.

**Supported formats:** CSV, TSV, Parquet, JSON, JSONL (plus SQLite `.sqlite`/`.db` and DuckDB `.duckdb` files on desktop)

## Import File

Click **Import** in the toolbar (or **File → Import Data…**) and click the drop zone in the **Files** tab to open a file picker. The file is read once and the data is stored in DuckDB — the original file is not needed after import.

## Import URL

Paste any public URL to a data file. sql.garden fetches it and loads the result into DuckDB.

```
https://example.com/data/sales.parquet
https://raw.githubusercontent.com/.../.../data.csv
```

DuckDB supports remote Parquet and CSV files natively via its `httpfs` extension.

## Import S3

Load a file directly from S3, Cloudflare R2, or MinIO using an `s3://` URI.

**Requires:** S3 credentials configured in Settings → S3 Storage.

```
s3://my-bucket/data/orders.parquet
s3://my-bucket/logs/2024/events.json
```

## Paste data

Open the **Paste** tab in the Import modal to paste raw CSV, TSV, or JSON directly from the clipboard. Useful for quick one-off exploration without creating a file.

## Sample datasets

**File → Open Sample…** opens a canvas built on a ready-made dataset, with notes, queries, charts and tests to start from. They work in the web sandbox too, and [`sqlgarden init --template <id>`](/cli/init) creates a workspace folder from any of them (`f1`, `markets`, `economy`, `ecommerce`, `weather` or `finance`).

| Sample | What's in it |
|--------|--------------|
| F1 2023 Season | Drivers, teams, races and results for all 22 rounds |
| Stock Markets | Daily prices for 10 tickers, 2020–2024 |
| Macroeconomics | Monthly US indicators, 2014–2024 |
| E-commerce | Users, products, orders and line items: good for practising joins |
| Global Weather | Daily weather for five cities, 2021–2023 |
| Personal Finance | A year of bank and credit card transactions and the rules that sort them into categories, with a test that lists anything no rule matches |

The Personal Finance sample is also a template for your own statements. Its **Use your own export** note shows how. You drop your bank's CSV on the canvas and select its columns under the sample's names. Then you save the result over `fin_transactions` with **→ Data**, and add a rule for each merchant the test lists.

## Via MCP

If you have an AI agent connected, you can ask it to import data:

> "Import s3://my-bucket/sales.parquet as the table sales_data"

The agent calls `import_s3` or `import_url` on your behalf. See the [MCP tools reference](/mcp/tools).
