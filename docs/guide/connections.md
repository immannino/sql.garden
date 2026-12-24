# Connections

sql.garden can query live databases in addition to imported files. Connections are managed in the **Connections** tab of the left sidebar.

## Supported sources

| Source | Notes |
|--------|-------|
| PostgreSQL | Via DuckDB `postgres_scanner` extension |
| MySQL | Via DuckDB `mysql_scanner` extension |
| SQLite | `.sqlite` / `.db` files opened directly |
| DuckDB file | `.duckdb` files opened directly |

## Adding a connection

1. Open the **Connections** tab in the left sidebar
2. Click **+ Add connection**
3. Choose the database type and enter connection details
4. Click **Save**, then click **Connect** on the saved connection

Once connected, expand a schema in the sidebar to browse tables — click **+** next to a table to create a query node on the canvas.

You can also manage saved connections from a terminal, for example in a setup script, with [`sqlgarden connection`](/cli/connection):

```sh
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
```

An open app picks the change up within a second.

## S3 / object storage

S3 credentials are separate from database connections. Configure them in **Settings → S3 Storage**:

| Field | Description |
|-------|-------------|
| Access Key ID | AWS access key ID or equivalent |
| Secret Access Key | AWS secret access key or equivalent |
| Region | Required for AWS SigV4 signing (e.g. `us-east-1`) |
| Endpoint URL | Leave blank for AWS S3; set for R2 (`https://<account>.r2.cloudflarestorage.com`) or MinIO |

Once configured, you can import files via the `s3://` URI scheme. To browse files in a bucket, add an **Amazon S3 / R2** connection in the sidebar's **Connections** tab.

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

### Workspace connections

When a window shows a workspace folder, the Connections panel lists its `connections.yml` under **This workspace**: each connection with where it points, and **Connect**. A connection that has the same alias as one of your saved connections is listed with the saved ones instead.

- **References are filled in when you connect,** from the active environment, then from the app's own environment. If one isn't set, the panel says which, and Connect stays off until you set it.
- **Nothing connects on its own.** A workspace can come from anyone, so you see the host before you click Connect, and AI agents can list workspace connections ([`list_workspace_connections`](/mcp/tools#list-workspace-connections)) but can't connect them.
- **Keychain references** are only accepted for a whole connection string, pointing at one of your saved connections (`dsn: { keychain: sql.garden/connection:<id> }`), so a workspace can't send your other secrets to a host it names.
- Connections from the file are read-only unless the entry says `read_only: false`.
- The panel reads the file when you open the Connections tab; **↻** reads it again.

### Environments

An environment is a named set of variables, such as `dev` and `prod`. Pick the active one at the top of the Connections panel. Manage them in **Settings → Environments**, or from a terminal with [`sqlgarden env`](/cli/env).

- The active environment fills in `{ env: NAME }` references in workspace connections. Variables it doesn't set come from the app's own environment (an app opened from the Dock or Finder sees very few shell variables).
- Switching environments reconnects connected workspace connections with the new values, then reruns the canvas ([Run All](/guide/nodes#run-all)) so it shows the new environment's data.
- Secret values (a variable marked secret, or named like one: `…PASSWORD`, `…TOKEN`, `…KEY`) are kept in your [credential store](#where-secrets-are-stored) and never shown again, in the app or the CLI.

Connections are desktop only, environments included. The [browser sandbox](/guide/installation#browser-sandbox) has no Connections tab: import files or URLs to add tables there.

## Choosing where a card runs

Once a database is connected, query cards, test cards, charts with their own SQL and the query panel offer a menu that starts on **Canvas** (the tables on your canvas). Pick a database and schema there and write table names without the `name.schema.` prefix.

### On the Postgres server

A Postgres connection also has its own entry, such as **prod (Postgres)**. With it, your SQL goes to the server as it is:

- Write Postgres SQL, including `pg_stat_activity` and other things DuckDB doesn't have. Names resolve as they do in `psql`.
- The server does the filtering, joining and sorting, so large tables are much faster to query.
- Your canvas tables aren't visible to it. To join them with Postgres data, pick a schema instead.
- One statement at a time.
- On a read-only connection, reading stops at the rows shown, and the count reads **1,000+**. A connection that can write runs the statement to the end.

#### Using the result as a table

Press **Table** on a card that runs on the server, and its whole result becomes a DuckDB table named after the card. Other cards then query it in DuckDB SQL and join it with anything else:

```sql
-- card "recent_orders", on prod (Postgres)
SELECT customer_id, amount FROM orders WHERE created_at > now() - interval '7 days';

-- another card, on Canvas
SELECT segment, sum(amount) FROM recent_orders JOIN customer_segments USING (customer_id) GROUP BY 1;
```

- It's a copy. Run the server card again to refresh it, and the cards that read it run again.
- A query that reads it pulls it first if need be, such as after a restart. That query is always read-only.
- It's held in memory and not saved to disk.
- Results over 1,000,000 rows are refused rather than cut short.
- Arrays, JSON, intervals and enums arrive as text. A `numeric` without a set precision becomes `DOUBLE`.
- It's desktop only, and `sqlgarden` doesn't have these tables.

- The choice is saved with the card, in canvas files and in workspace folders. If the connection isn't there, the card fails with an error; it never falls back to a local table of the same name.
- **→ Data** copies the result into a table on your canvas, which is saved like other tables. Refreshing it runs the SQL against the connection again. A server result over 1,000,000 rows is refused.
- **View** works on local tables only, so it's off while a card runs against a connection.
- `sqlgarden run` and `sqlgarden test` don't connect to databases, and report an error for these cards. The browser version does too.
- Versions of sql.garden before this one ignore the choice and run the SQL locally.

