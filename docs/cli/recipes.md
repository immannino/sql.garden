# Common tasks

Practical recipes for everyday [`sqlgarden`](/cli/) workflows.

## Start a workspace and open it

```sh
sqlgarden init ~/sql.garden/shop --template sample --open
```

Creates a workspace with a sample `orders` table, a query, a chart, and a passing test, then opens it in the desktop app. Use `--template blank` (the default) for an empty canvas, or any built-in sample (`f1`, `markets`, `economy`, `ecommerce`, `weather`, or `finance`):

```sh
sqlgarden init ~/sql.garden/finance --template finance --open
```

See [`init`](/cli/init) and [`open`](/cli/open).

To open an existing workspace:

```sh
cd ~/sql.garden/shop && sqlgarden open
```

## Add queries and tests from a script

Each [`new`](/cli/new) call writes a single node file. If the workspace is open in the desktop app, the new node appears within a second.

```sh
cd ~/sql.garden/shop
sqlgarden new query "Big orders" --sql "SELECT * FROM orders WHERE amount > 400"
sqlgarden new chart "Big orders by region" --source "Big orders" --type barY -x region -y amount
sqlgarden new test "No negative amounts" --sql "SELECT * FROM orders WHERE amount < 0"
sqlgarden new test "At least 1,000 orders" \
  --sql "SELECT count(*) FROM orders" --assert scalar_equals --operator ">=" --expected 1000
sqlgarden test
```

Coding agents can call these commands or edit the workspace files directly using the included `AGENTS.md` format reference.

## Find a query and run it

[`ls`](/cli/ls) prints each card with its id and variables, and [`run`](/cli/run) takes a query's name or id.

```sh
sqlgarden ls --kind query
sqlgarden run "Big orders"
```

## Run a saved query on a server

Keep your monitoring queries in the workspace, and pick the database when you run one. The connection is one of [your own](/cli/connection), and the query runs read-only.

```sh
sqlgarden run "Slow queries" --on prod
sqlgarden run "Slow queries" --on staging -f csv > slow.csv
```

## Run tests in CI

The fastest setup is the `ci` template, which includes a GitHub Actions workflow:

```sh
sqlgarden init my-workspace --template ci
```

Or add a step to an existing workflow:

```yaml
- name: Test the workspace
  run: |
    curl -sSL https://github.com/immannino/sql.garden/releases/latest/download/sqlgarden-linux-amd64.tar.gz | tar -xz
    ./sqlgarden lint -w my-workspace
    ./sqlgarden test -w my-workspace
```

[`test`](/cli/test) exits with `1` when any test fails, failing the job.

::: warning Tables in CI
`test` executes against the Parquet files in `data/`, which a new workspace's `.gitignore` excludes by default. Either commit the required Parquet files (remove `data/` from `.gitignore`; the `ci` template does this for you) or generate them in an earlier step. `lint` and `audit` don't require table data.
:::

## Check before you commit

Block commits that contain lint errors or accidental secrets with a git pre-commit hook. Save this as `.git/hooks/pre-commit` and make it executable:

```sh
#!/bin/sh
exec sqlgarden audit
```

[`audit`](/cli/audit) runs all [`lint`](/cli/lint) checks and scans shared files for hardcoded passwords, tokens, and keys.

## Export a query's results

```sh
sqlgarden run "Revenue by region" -f csv > revenue.csv
sqlgarden run -e "SELECT region, count(*) AS n FROM orders GROUP BY 1" -f json | jq '.[] | select(.n > 200)'
```

`-f table` (default) caps output at 100 rows; pass `--limit 0` for all rows. See [`run`](/cli/run).

## Run checks on a schedule

[`test`](/cli/test) and [`audit`](/cli/audit) exit non-zero on failure, making them straightforward to schedule with cron:

```sh
# every morning at 7:00, report failing tests
0 7 * * * cd ~/sql.garden/recon && sqlgarden test --json > /tmp/recon-tests.json || notify-send "Recon tests failed"
```

## Set up a new machine

Provision desktop app connections and settings from a bootstrap script, pulling secrets from environment variables or a password manager instead of hardcoding them:

```sh
#!/bin/sh
set -e
sqlgarden connection add Warehouse --type postgres --from-env WAREHOUSE_URL
op read "op://Data/Analytics DB/url" | sqlgarden connection add Analytics --type postgres --stdin
sqlgarden connection add Lake --type s3 --bucket company-lake --prefix raw/ --region eu-west-1
sqlgarden config set theme dark
sqlgarden config set ai.enabled true
sqlgarden config set ai.api_key --from-env ANTHROPIC_API_KEY
sqlgarden connection list
```

If the app is running, it picks up and connects the new connections within a second. See [`connection`](/cli/connection) and [`config`](/cli/config).

## Use one workspace with dev and prod

Parameterize environment-specific fields in `connections.yml` with `{ env: ... }` references:

```yaml
connections:
  - name: Warehouse
    type: postgres
    host: { env: WAREHOUSE_HOST }
    database: analytics
    user: analyst
    password: { env: WAREHOUSE_PASSWORD }
```

Configure each environment once per machine:

```sh
sqlgarden env set dev WAREHOUSE_HOST localhost
sqlgarden env set dev WAREHOUSE_PASSWORD --from-env DEV_PG_PASSWORD
sqlgarden env set prod WAREHOUSE_HOST db.prod.internal
op read "op://Data/Warehouse prod/password" | sqlgarden env set prod WAREHOUSE_PASSWORD --stdin
```

Select an environment from the CLI (or in the app's **Connections** panel), then click **Connect** next to Warehouse:

```sh
sqlgarden env use dev
```

Switching environments later automatically reconnects active workspace connections with the new values. See [`env`](/cli/env) and [Environments](/guide/connections#environments).

## Rotate a password

```sh
sqlgarden connection set warehouse --dsn        # prompts for the new connection string
```

If the app is running, it reconnects with the updated credentials. See [`connection set`](/cli/connection#set).

## Move the app's canvases into a folder

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
sqlgarden open ~/sql.garden/Default
```

See [`import`](/cli/import). In the desktop app, **File → Save as Workspace Folder…** does the same thing.

## Keep the CLI up to date

```sh
sqlgarden upgrade --check || sqlgarden upgrade
```

See [`upgrade`](/cli/upgrade).
