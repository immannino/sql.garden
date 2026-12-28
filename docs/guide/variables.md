# Query variables

Put a variable in a query and the card shows a box for its value, so one query can answer for any customer, date or limit.

```sql
-- param: since = 2026-01-01
-- param: max_rows int = 50
SELECT *
FROM orders
WHERE customer_id = @customer
  AND created_at >= @since
ORDER BY created_at DESC
LIMIT @max_rows
```

Type values in the boxes under the editor and press **Enter** to run.

## Writing variables

| Form | Example |
| --- | --- |
| Name with `@` or `$` | `@customer`, `$customer` |
| Position | `$1`, `$2` |
| sqlc style | `sqlc.arg(customer)`, `sqlc.narg(status)` |

A name used twice is one variable. Text inside strings, quoted names and comments is left alone, as are operators such as `@>`. Don't put quotes around a variable: `name = @name`, not `name = '@name'`.

## Defaults and types

A comment line declares a variable's default, its type, or both:

```sql
-- param: name [type] [= default]
```

| Type | A value is |
| --- | --- |
| `text` (the default) | Text. The database reads it as whatever it's compared with, so dates and ids work too |
| `int` | A whole number |
| `number` | A number |
| `bool` | `true` or `false`, chosen from a menu |

An empty box uses the default. `= null` makes the default `NULL`, and an empty `sqlc.narg()` is `NULL` too. A variable with neither a value nor a default stops the query with an error that names it.

## Where values are kept

Defaults are part of the SQL, so they're saved with the query and shared with your team. Values you type—per card, per pane, or in an [Explore tab's filter bar](/guide/explore#filters)—stay on your computer for each workspace. They aren't written to the workspace folder. Tab filter values last only until you close the workspace.

## How values are used

Each value replaces its variable as a single quoted value (a number or `TRUE`/`FALSE` for those types) before the query runs, so a value can't change what the query does. This works the same for local tables, connections and the Postgres server.

- A chart linked to a query card, **→ Data**, **View** and **Table** use that card's values.
- Tests have the same boxes. A chart with its own SQL has them in its settings, under the editor.
- [`sqlgarden run`](/cli/run) takes `--param name=value`. [`sqlgarden test`](/cli/test) uses the defaults.
- The Query panel and [Explore](/guide/explore) query panes have the same boxes. A timed re-run repeats the values it last ran with.
- An Explore tab with named variables also shows a [tab-level filter bar](/guide/explore#filters) (including in Dashboard mode): one shared input per variable name across the tab's panes and canvas cards. Non-empty filter values override matching pane or card values on **Apply** and re-run only the affected read-only panes; **Reset** clears them back to pane values and SQL defaults. Filtered canvas-card panes keep their results scoped to the pane rather than overwriting the canvas tab.
- **Add to canvas** and **Query card** keep your values. A chart made from the panel or a pane has them written into its SQL.
