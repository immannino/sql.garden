# Common tasks

Short recipes for things people do with [`sqlgarden`](/cli/). Each links to the commands it uses.

## Start a workspace and open it

```sh
sqlgarden init ~/sql.garden/shop --template sample --open
```

This creates a workspace with a small `orders` table, a query, a chart and a passing test, then opens it in the app. Use `--template blank` (the default) for an empty canvas, or pass any built-in sample (`f1`, `markets`, `economy`, `ecommerce`, `weather` or `finance`):

```sh
sqlgarden init ~/sql.garden/finance --template finance --open
```

See [`init`](/cli/init) and [`open`](/cli/open).

To open a workspace you already have:

```sh
cd ~/sql.garden/shop && sqlgarden open
```

## Add queries and tests from a script

Each [`new`](/cli/new) writes one node file. If the workspace is open, the app shows the node within a second.

```sh
cd ~/sql.garden/shop
sqlgarden new query "Big orders" --sql "SELECT * FROM orders WHERE amount > 400"
sqlgarden new chart "Big orders by region" --source "Big orders" --type barY -x region -y amount
sqlgarden new test "No negative amounts" --sql "SELECT * FROM orders WHERE amount < 0"
sqlgarden new test "At least 1,000 orders" \
  --sql "SELECT count(*) FROM orders" --assert scalar_equals --operator ">=" --expected 1000
sqlgarden test
```

Coding agents can do the same, or write the files directly; every workspace has an `AGENTS.md` that explains the format.

## Run tests in CI

The quickest way to set this up is to start from the `ci` template, which writes a GitHub Actions workflow:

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

[`test`](/cli/test) exits with `1` when a test fails, which fails the job.

::: warning Tables in CI
`test` runs against the tables in `data/`, and a new workspace's `.gitignore` leaves `data/` out of git. Commit the Parquet files the tests need (remove `data/` from `.gitignore`; the `ci` template does this), or create them in an earlier step. `lint` and `audit` need no data.
:::

## Check before you commit

A git pre-commit hook that stops a commit with errors or secrets in it. Save it as `.git/hooks/pre-commit` and make it executable:

```sh
#!/bin/sh
exec sqlgarden audit
```

[`audit`](/cli/audit) runs every [`lint`](/cli/lint) check, and also looks for passwords and keys written into any file.

## Export a query's results

```sh
sqlgarden run "Revenue by region" -f csv > revenue.csv
sqlgarden run -e "SELECT region, count(*) AS n FROM orders GROUP BY 1" -f json | jq '.[] | select(.n > 200)'
```

`-f table` (the default) prints 100 rows; `--limit 0` prints them all. See [`run`](/cli/run).

## Run checks on a schedule

[`test`](/cli/test) and [`audit`](/cli/audit) exit non-zero on failure, so they fit cron:

```sh
# every morning at 7:00, report failing tests
0 7 * * * cd ~/sql.garden/recon && sqlgarden test --json > /tmp/recon-tests.json || notify-send "Recon tests failed"
```

## Set up a new machine

Add the desktop app's connections and settings from a script, with secrets coming from your environment or a password manager, never from the script itself:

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

If the app is open, it connects the new connections within a second. See [`connection`](/cli/connection) and [`config`](/cli/config).

## Use one workspace with dev and prod

Write the parts that differ as references in the workspace's `connections.yml`:

```yaml
connections:
  - name: Warehouse
    type: postgres
    host: { env: WAREHOUSE_HOST }
    database: analytics
    user: analyst
    password: { env: WAREHOUSE_PASSWORD }
```

Give each environment its values, once per machine:

```sh
sqlgarden env set dev WAREHOUSE_HOST localhost
sqlgarden env set dev WAREHOUSE_PASSWORD --from-env DEV_PG_PASSWORD
sqlgarden env set prod WAREHOUSE_HOST db.prod.internal
op read "op://Data/Warehouse prod/password" | sqlgarden env set prod WAREHOUSE_PASSWORD --stdin
```

Then pick one, here or in the app's Connections panel, and click **Connect** next to Warehouse:

```sh
sqlgarden env use dev
```

Switching environments later reconnects it with the other values. See [`env`](/cli/env) and [Environments](/guide/connections#environments).

## Rotate a password

```sh
sqlgarden connection set warehouse --dsn        # asks for the new connection string
```

The open app reconnects with it. See [`connection set`](/cli/connection#set).

## Move the app's canvases into a folder

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
sqlgarden open ~/sql.garden/Default
```

See [`import`](/cli/import). In the app, **File → Save as Workspace Folder** does the same.

## Keep the CLI up to date

```sh
sqlgarden upgrade --check || sqlgarden upgrade
```

See [`upgrade`](/cli/upgrade).
