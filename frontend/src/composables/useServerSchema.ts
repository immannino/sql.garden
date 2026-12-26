// The tables and columns of a connected Postgres server, for completing SQL
// that runs there. Asked of the server itself: it knows its own search_path,
// and listing through DuckDB is slower and leaves views out.
import { ref } from 'vue'
import { useDuckDB } from './useDuckDB'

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

/** Reads a server's names, unless that was done just now. */
export async function loadServerSchema(catalog: string): Promise<void> {
  const last = asked.get(catalog)
  if (last !== undefined && Date.now() - last < STALE_MS) return
  asked.set(catalog, Date.now())
  try {
    const { queryPreview } = useDuckDB()
    const r = await queryPreview(COLUMNS_SQL, MAX_COLUMNS, { catalog, schema: '' })
    schemas.value = { ...schemas.value, [catalog]: toSqlSchema(r.rows as Record<string, unknown>[]) }
  } catch {
    asked.delete(catalog) // not connected yet, say: ask again next time
  }
}

export const serverSchema = (catalog: string): SqlSchema => schemas.value[catalog] ?? {}
