// The tables and columns of a connected Postgres server, for completing SQL
// that runs there. Asked of the server itself: it knows its own search_path,
// and listing through DuckDB is slower and leaves views out.
import { ref } from 'vue'
import { useDuckDB } from './useDuckDB'
import { setExtras, type SchemaExtras, type TableName } from '../lib/sqlCompletions'

export const COLUMNS_SQL = `
SELECT n.nspname AS schema_name, c.relname AS table_name, a.attname AS column_name,
       pg_table_is_visible(c.oid) AS visible
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
WHERE c.relkind IN ('r', 'v', 'm', 'p', 'f') AND NOT c.relispartition
  AND n.nspname <> 'information_schema' AND n.nspname !~ '^pg_'
  AND has_schema_privilege(n.oid, 'USAGE')
ORDER BY 1, 2, a.attnum`

const SEEN = `n.nspname <> 'information_schema' AND n.nspname !~ '^pg_' AND has_schema_privilege(n.oid, 'USAGE')`

export const JOINS_SQL = `
SELECT con.oid::text AS key, n.nspname AS schema_name, c.relname AS table_name, a.attname AS column_name,
       pg_table_is_visible(c.oid) AS visible,
       fn.nspname AS ref_schema, fc.relname AS ref_table, fa.attname AS ref_column, pg_table_is_visible(fc.oid) AS ref_visible
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class c ON c.oid = con.conrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_class fc ON fc.oid = con.confrelid
JOIN pg_catalog.pg_namespace fn ON fn.oid = fc.relnamespace
CROSS JOIN LATERAL unnest(con.conkey, con.confkey) WITH ORDINALITY AS k(col, ref, position)
JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.col
JOIN pg_catalog.pg_attribute fa ON fa.attrelid = fc.oid AND fa.attnum = k.ref
WHERE con.contype = 'f' AND NOT c.relispartition AND ${SEEN}
ORDER BY con.oid, k.position`

export const ENUMS_SQL = `
SELECT n.nspname AS schema_name, c.relname AS table_name, a.attname AS column_name,
       pg_table_is_visible(c.oid) AS visible, e.enumlabel AS value
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
JOIN pg_catalog.pg_enum e ON e.enumtypid = a.atttypid
WHERE c.relkind IN ('r', 'v', 'm', 'p', 'f') AND NOT c.relispartition AND ${SEEN}
ORDER BY 1, 2, a.attnum, e.enumsortorder`

export const FUNCTIONS_SQL = `
SELECT DISTINCT n.nspname AS schema_name, p.proname AS name, pg_function_is_visible(p.oid) AS visible
FROM pg_catalog.pg_proc p
JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
WHERE p.prorettype <> 'trigger'::regtype AND ${SEEN}
ORDER BY 1, 2`

const MAX_COLUMNS = 50_000
const STALE_MS = 30_000

export type SqlSchema = Record<string, readonly string[]>

const schemas = ref<Record<string, SqlSchema>>({})
const asked = new Map<string, number>()

/** Columns by table name: bare where search_path finds it, and schema.table. */
export function toSqlSchema(rows: readonly Record<string, unknown>[]): SqlSchema {
  const out: Record<string, string[]> = {}
  for (const r of rows) {
    const table = String(r.table_name)
    const full = `${String(r.schema_name)}.${table}`
    ;(out[full] ??= []).push(String(r.column_name))
    if (r.visible) out[table] = out[full]
  }
  return out
}

type Rows = readonly Record<string, unknown>[]
const named = (schema: unknown, table: unknown, visible: unknown): TableName =>
  ({ full: `${schema}.${table}`, ...(visible ? { bare: String(table) } : {}) })

export function toExtras(joins: Rows, enums: Rows, functions: Rows): SchemaExtras {
  const keys = new Map<string, SchemaExtras['joins'][number]>()
  for (const r of joins) {
    let join = keys.get(String(r.key))
    if (!join) keys.set(String(r.key), (join = { from: named(r.schema_name, r.table_name, r.visible), columns: [], to: named(r.ref_schema, r.ref_table, r.ref_visible), references: [] }))
    join.columns.push(String(r.column_name))
    join.references.push(String(r.ref_column))
  }
  const columns = new Map<string, SchemaExtras['enums'][number]>()
  for (const r of enums) {
    const key = `${r.schema_name}.${r.table_name}.${r.column_name}`
    let column = columns.get(key)
    if (!column) columns.set(key, (column = { table: named(r.schema_name, r.table_name, r.visible), column: String(r.column_name), values: [] }))
    column.values.push(String(r.value))
  }
  return {
    joins: [...keys.values()],
    enums: [...columns.values()],
    functions: functions.map((r) => (r.visible ? String(r.name) : `${r.schema_name}.${r.name}`)),
  }
}

/** Reads a server's names, unless that was done just now. */
export async function loadServerSchema(catalog: string): Promise<void> {
  const last = asked.get(catalog)
  if (last !== undefined && Date.now() - last < STALE_MS) return
  asked.set(catalog, Date.now())
  try {
    const { queryPreview } = useDuckDB()
    const r = await queryPreview(COLUMNS_SQL, MAX_COLUMNS, { catalog, schema: '' })
    const names = toSqlSchema(r.rows as Record<string, unknown>[])
    // Each on its own: a server that refuses one still completes the rest.
    const [joins, enums, functions] = await Promise.all([JOINS_SQL, ENUMS_SQL, FUNCTIONS_SQL].map((sql) =>
      queryPreview(sql, MAX_COLUMNS, { catalog, schema: '' }).then((x) => x.rows as Record<string, unknown>[], () => [])))
    setExtras(names, toExtras(joins, enums, functions))
    schemas.value = { ...schemas.value, [catalog]: names }
  } catch {
    asked.delete(catalog) // not connected yet, say: ask again next time
  }
}

export const serverSchema = (catalog: string): SqlSchema => schemas.value[catalog] ?? {}
