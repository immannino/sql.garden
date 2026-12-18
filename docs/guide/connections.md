# Connections

sql.garden can query live databases in addition to imported files. Connections are managed in **Settings → Connections**.

## Supported sources

| Source | Notes |
|--------|-------|
| PostgreSQL | Via DuckDB `postgres_scanner` extension |
| MySQL | Via DuckDB `mysql_scanner` extension |
| SQLite | `.sqlite` / `.db` files opened directly |
| DuckDB file | `.duckdb` files opened directly |

## Adding a connection

1. Open **Settings → Connections**
2. Click **Add Connection**
3. Choose the database type and enter connection details
4. Click **Test** to verify, then **Save**

Once saved, the connection appears in the sidebar. Click it to browse tables — each table opens as a data node on the canvas.

You can also manage saved connections from a terminal, for example in a setup script, with [`sqlgarden connection`](/guide/workspace-cli#sqlgarden-connection):

```sh
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
```

An open app picks the change up within a second.

## S3 / object storage

S3 credentials are separate from database connections. Configure them in **Settings → S3 Storage**:

| Field | Description |
|-------|-------------|
| Endpoint | Leave blank for AWS S3; set for R2 (`https://<account>.r2.cloudflarestorage.com`) or MinIO |
| Key ID | AWS access key ID or equivalent |
| Secret | AWS secret access key or equivalent |
| Region | Required for AWS SigV4 signing (e.g. `us-east-1`) |

Once configured, you can import files via the `s3://` URI scheme or browse your buckets in the S3 panel.

## Where secrets are stored

On the desktop app, secrets never sit in sql.garden's own files:

- **Connection strings** (which can include passwords and keys)
- **S3 access key and secret** from Settings → S3 Storage
- **AI provider API key**

They are kept in your operating system's credential store: the **macOS Keychain**, **Windows Credential Manager**, or the **Secret Service** on Linux, under the service name `sql.garden`. The app's database (`state.db`) only records that a secret exists.

When you upgrade from a version that stored them in plain text, they're moved on first launch, and `state.db` is rewritten so the old values don't remain in the file.

If no credential store is available (for example a Linux machine without a Secret Service), secrets stay in `state.db` as before and the app logs a warning.

## In workspace folders

Saved connections belong to the app, not to a [workspace folder](/guide/workspaces). When a folder's queries use one, the app lists it in the folder's [`connections.yml`](/guide/workspaces#connections-yml): host, database and user, with every secret replaced by a reference such as `{ env: PROD_REPLICA_PASSWORD }`.
