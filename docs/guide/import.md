# Importing Data

## Drag and drop

Drop any supported file directly onto the canvas. sql.garden detects the format and loads it into DuckDB automatically.

**Supported formats:** CSV, TSV, Parquet, JSON, JSONL (plus SQLite `.sqlite`/`.db` and DuckDB `.duckdb` files on desktop).

## Folders

Drop a folder of data files onto the canvas, or click **Import → Choose a folder…**, to query across them without writing `ATTACH` or `read_parquet` yourself. Pick how to load it:

- **One table:** every file is read into a single table, under the name you give it. Columns are matched by name, so a column that only some files have is empty for the others. `key=value` subfolders, such as `year=2025/`, become columns. The files must all be the same type.
- **Leave in place** (desktop): nothing is copied. You get a query card published as a [view](/guide/nodes) over the folder, so later changes to the files show up, files added later are read, and the data doesn't have to fit in memory. The card's SQL holds the folder's path on this computer.
- **A table per file:** each file becomes its own table, named after the file, ready to join. Offered for up to 50 files.

Subfolders are included. Hidden files and files starting with `_` (such as `_SUCCESS`) are skipped.

Except with **Leave in place**, the data is copied into DuckDB, as with a single file: later changes to the folder aren't picked up, and the data has to fit in memory. Choosing a folder isn't offered on small screens.

## Find public datasets

**Import → Find data** searches several public catalogs at once. Switch sources on or off, then search; your words are sent only to the sources left on.

Each source shows how many matches it has (`10+` where the source gives no total), and **More from …** loads the next ones. Under a result are the facts the source states, such as size, columns, downloads and when it was last updated, and **Files** carries the number of files once it's known. **Sort** reorders what has been loaded by downloads or date.

| Source | What you can import |
|---|---|
| Hugging Face | Its Parquet copy of a dataset, file by file |
| Our World in Data | A chart's data as CSV |
| Socrata portals (many city, state and agency sites) | A dataset as CSV, up to 500,000 rows |
| Zenodo | The CSV files of a record |
| Kaggle | Search only: **Page** opens the dataset on Kaggle, to download and import |

**Files** lists what a result holds, with sizes where the source gives them, and **Import** adds one as a table. Files over 500 MB are left for you to download. Each result shows its license as the source states it; check it before you share what you make.

## Import File

Click **Import** in the toolbar (or **File → Import Data…**), then click the drop zone in the **Files** tab to pick a file. The data is copied into DuckDB once, so the original file isn't needed afterward.

## Import URL

Paste a public URL pointing to a data file to fetch and load it into DuckDB.

```
https://example.com/data/sales.parquet
https://raw.githubusercontent.com/.../.../data.csv
```

DuckDB reads remote Parquet and CSV files directly via its `httpfs` extension.

## Import S3

Load files from AWS S3, Cloudflare R2, or MinIO using an `s3://` URI.

**Requires:** S3 credentials configured in **Settings → S3 Storage**.

```
s3://my-bucket/data/orders.parquet
s3://my-bucket/logs/2024/events.json
```

## Paste data

Open the **Paste** tab in the Import dialog to paste raw CSV, TSV, or JSON directly from your clipboard without saving a file first.

## Sample datasets

Select **File → Open Sample…** to open a pre-built canvas with notes, queries, charts, and tests. Samples work in the web sandbox too, and [`sqlgarden init --template <id>`](/cli/init) initializes a workspace folder from any of them (`f1`, `markets`, `economy`, `ecommerce`, `weather`, or `finance`).

| Sample | What's in it |
|--------|--------------|
| F1 2023 Season | Drivers, teams, races, and results across all 22 rounds |
| Stock Markets | Daily prices for 10 tickers (2020–2024) |
| Macroeconomics | Monthly US indicators (2014–2024) |
| E-commerce | Users, products, orders, and line items (good for practicing joins) |
| Global Weather | Daily weather for five cities (2021–2023) |
| Personal Finance | A year of bank and credit card transactions, categorization rules, and a test flagging unmatched rows |

The Personal Finance sample also doubles as a starter template for your own statements. See its **Use your own export** note for steps: drop your bank's CSV onto the canvas, map its columns to the sample schema, materialize the result over `fin_transactions` with **→ Data**, and add rules for any unmatched merchants flagged by the test.

## Via MCP

With an AI agent connected, you can ask it to import data directly:

> "Import s3://my-bucket/sales.parquet as the table sales_data"

The agent invokes `import_s3` or `import_url`. See the [MCP tools reference](/mcp/tools).
