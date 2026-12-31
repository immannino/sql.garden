# Connections

In addition to imported files, sql.garden can query live databases. Manage them from the **Connections** tab in the left sidebar.

## Supported sources

| Source | Notes |
|--------|-------|
| PostgreSQL | Uses DuckDB's `postgres_scanner` extension |
| MySQL | Uses DuckDB's `mysql_scanner` extension |
| SQLite | Opens `.sqlite` and `.db` files directly |
| DuckDB file | Opens `.duckdb` files directly |

## Adding a connection

1. Open the **Connections** tab in the left sidebar.
2. Click **+ Add connection**.
3. Choose a database type and enter your connection details.
4. Click **Save**, then click **Connect**.

Once connected, expand a schema in the sidebar to browse tables. Click **+** next to any table to add a query node for it on the canvas.

You can also manage saved connections from the terminal (for example, in a setup script) with [`sqlgarden connection`](/cli/connection):

```sh
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
```

If the desktop app is open, it picks up the change within a second.

## SSH tunnels

For a Postgres server you can only reach through another machine, such as a bastion, enter that machine in **SSH host** when adding the connection. Use a host from `~/.ssh/config` or `user@host`. The connection string names the database as that machine sees it.

```sh
sqlgarden connection add Warehouse --type postgres --ssh-host bastion --from-env WAREHOUSE_URL
```

sql.garden runs your system's `ssh`, so your SSH config, agent, jump hosts and `known_hosts` apply, and it stores no keys. Both ways of querying use the tunnel, as does `sqlgarden run --on`. TLS checks the database's own host name.

- `ssh` can't prompt for anything. Load a key that has a passphrase into your agent (`ssh-add`), and connect to a new host once in a terminal to accept its key.
- The tunnel is a port on `127.0.0.1` that stays open while you're connected. Other users of the same computer can reach it, and the database still asks them to sign in.
- If the SSH connection drops, disconnect and connect again.
- Workspace files can't name an SSH host. An entry that refers to one of your saved connections uses that connection's.

## S3 / object storage

S3 credentials are configured separately under **Settings → S3 Storage**:

| Field | Description |
|-------|-------------|
| Access Key ID | AWS access key ID or equivalent |
| Secret Access Key | AWS secret access key or equivalent |
| Region | Required for AWS SigV4 signing (for example, `us-east-1`) |
| Endpoint URL | Leave blank for AWS S3; set for R2 (`https://<account>.r2.cloudflarestorage.com`) or MinIO |

Once configured, you can import files via `s3://` URIs. To browse files in a bucket, add an **Amazon S3 / R2** connection in the **Connections** tab.

## Where secrets are stored

On desktop, sql.garden doesn't store secrets in its own files:

- **Connection strings** (including passwords and tokens)
- **S3 access key and secret** from **Settings → S3 Storage**
- **AI provider API key**

These are stored in your OS credential store (**macOS Keychain**, **Windows Credential Manager**, or **Secret Service** on Linux) under the service name `sql.garden`. The app's local database (`state.db`) only records whether a secret is set.

When upgrading from an older version that stored secrets in plain text, sql.garden migrates them on first launch and rewrites `state.db` to remove the old values.

If no OS credential store is available (for example, on a Linux system without a Secret Service), secrets remain in `state.db` and the app logs a warning.

## In workspace folders

Saved connections belong to the app, not to a [workspace folder](/guide/workspaces). When queries in a workspace reference a connection, sql.garden records its non-secret fields (host, database, user) in [`connections.yml`](/guide/workspaces#connections-yml) and replaces secrets with references such as `{ env: PROD_REPLICA_PASSWORD }`.

### Workspace connections

When a workspace folder is open, the **Connections** panel lists entries from its `connections.yml` under **This workspace**, showing each target and a **Connect** button. If an entry shares an alias with one of your saved connections, it appears under saved connections instead.

- **Variable resolution:** References are resolved when you click **Connect**, checking the active environment first and then the app's process environment. If a variable is missing, the panel lists it and disables **Connect** until it's set.
- **Manual connect only:** Nothing connects automatically. Because a workspace can come from an external source, you can review the host before connecting. AI agents can list workspace connections via [`list_workspace_connections`](/mcp/tools#list-workspace-connections), but can't connect them.
- **Keychain references:** Keychain references are only allowed for full connection strings pointing to one of your saved connections (`dsn: { keychain: sql.garden/connection:<id> }`), preventing a workspace from sending other secrets to an arbitrary host.
- **Read-only by default:** Connections defined in `connections.yml` are read-only unless `read_only: false` is set.
- **Refreshing:** The panel reads `connections.yml` when you open the **Connections** tab. Click **↻** to reload it.

### Environments

An environment is a named set of variables (such as `dev` and `prod`). Switch the active environment at the top of the **Connections** panel, and manage environments in **Settings → Environments** or with [`sqlgarden env`](/cli/env).

- The active environment resolves `{ env: NAME }` references in workspace connections. Any unset variable falls back to the app's process environment (note that apps launched from macOS Finder or the Dock inherit very few shell variables).
- Switching environments reconnects active workspace connections with the new values and reruns the canvas ([Run All](/guide/nodes#run-all)).
- Secret variables (marked secret, or named with `…PASSWORD`, `…TOKEN`, `…KEY`, etc.) are stored in your [credential store](#where-secrets-are-stored) and never displayed again in the app or CLI. To stop keeping one secret, type its value again.

Connections and environments are desktop-only. The [browser sandbox](/guide/installation#browser-sandbox) doesn't include the **Connections** tab; import files or URLs there instead.

## Choosing where a node runs {#choosing-where-a-card-runs}

Once a database is connected, query nodes, test nodes, charts with inline SQL, and the Query panel show a target menu that defaults to **Canvas** (local DuckDB tables). Select a connected database and schema to query its tables without the `alias.schema.` prefix.

### On the Postgres server

Postgres connections also include a server-level target, such as **prod (Postgres)**. Selecting it sends your SQL directly to PostgreSQL rather than going through DuckDB:

- Use native Postgres SQL, including system views like `pg_stat_activity` that DuckDB doesn't support. Table names resolve just like in `psql`.
- The editor completes the server's tables, views and columns, Postgres functions and the server's own. After `ON` it offers the joins your foreign keys give, and inside quotes an enum column's values. Once a statement names a table, its columns are suggested with or without a prefix. Tables outside your `search_path` complete as `schema.table`.
- Filtering, joins, and sorting happen on the server, which is much faster for large tables.
- Local canvas tables aren't accessible in this mode. To join Postgres data with local tables, select a schema instead.
- Only one statement runs at a time.
- On read-only connections, streaming stops once the displayed rows are fetched (shown as **1,000+**). Read-write connections run the statement to completion.

#### Using the result as a table

Click **Table** on a server-backed node to load its full result into an in-memory DuckDB table named after the node. Other nodes can then query and join it in DuckDB SQL:

```sql
-- node "recent_orders", running on prod (Postgres)
SELECT customer_id, amount FROM orders WHERE created_at > now() - interval '7 days';

-- another node, running on Canvas
SELECT segment, sum(amount) FROM recent_orders JOIN customer_segments USING (customer_id) GROUP BY 1;
```

- **Snapshot semantics:** The table is a copy. Rerunning the server node refreshes it and triggers downstream nodes that read from it.
- **Lazy reload:** If a downstream query reads the table before it's populated (for example, after a restart), sql.garden runs the server query first in read-only mode.
- **In-memory only:** The table isn't persisted to disk.
- **Row limit:** Results over 1,000,000 rows are rejected rather than truncated.
- **Type mapping:** Arrays, JSON, intervals, and enums come across as text. Unconstrained `numeric` values map to `DOUBLE`.
- **Desktop only:** Not available in the web sandbox or the `sqlgarden` CLI.

### Behavior and limits

- The target selection is saved with the node in both canvas files and workspace folders. If the connection isn't available, the node returns an error rather than falling back to a local table with the same name.
- **→ Data** copies the result into a persistent local table on your canvas. Refreshing reruns the query against the connection. Server results over 1,000,000 rows are rejected.
- **View** only applies to local DuckDB queries and is disabled when a node targets a connection.
- `sqlgarden run`, `sqlgarden test`, and the web sandbox don't connect to databases and report an error for connection-targeted nodes.
- Versions of sql.garden before v0.5.3 ignore the target and run the SQL locally. v0.5.3 reports an error for a node set to run on the Postgres server.

