// The tables DuckDB can see, local and in connected databases, for Explore's
// schema pane and the query panes' connection picker.
import { computed, ref } from 'vue'
import { useDuckDB } from './useDuckDB'
import { IS_DESKTOP } from '../lib/env'

export interface TableInfo { catalog: string; schema: string; table: string; columns: { name: string; type: string }[] }
export interface Target { catalog: string; schema: string }

const tables = ref<TableInfo[]>([])
const error = ref('')
/** Connected Postgres databases, whose SQL can run on the server. */
const servers = ref<string[]>([])

export const isLocal = (t: { catalog: string; schema: string }) =>
  t.schema === 'main' && (t.catalog === 'memory' || t.catalog === 'temp')

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`

/** A table's name as SQL: bare when local, in full otherwise. */
export function sqlName(t: TableInfo): string {
  return isLocal(t) ? quote(t.table) : [t.catalog, t.schema, t.table].map(quote).join('.')
}

/** The connected databases and schemas that have tables. */
const targets = computed<Target[]>(() => {
  const seen = new Map<string, Target>()
  for (const t of tables.value) {
    if (!isLocal(t) && t.catalog !== 'memory' && t.catalog !== 'temp') {
      seen.set(`${t.catalog}\n${t.schema}`, { catalog: t.catalog, schema: t.schema })
    }
  }
  return [...servers.value.map((catalog) => ({ catalog, schema: '' })), ...seen.values()]
})

// Every card with a picker asks on mount; they share one read.
let pending: Promise<void> | null = null
const refresh = () => (pending ??= read().finally(() => { pending = null }))

async function read() {
  const { queryPreview } = useDuckDB()
  error.value = ''
  // First, and apart: it's quick, while listing a remote database's columns isn't.
  if (IS_DESKTOP) {
    try {
      const { ServerConnections } = await import('../../bindings/sql.garden/app')
      servers.value = (await ServerConnections()) ?? []
    } catch {
      servers.value = []
    }
  }
  try {
    const r = await queryPreview(
      `SELECT table_catalog, table_schema, table_name, column_name, data_type FROM information_schema.columns ORDER BY 1, 2, 3, ordinal_position`,
      20000,
    )
    const byName = new Map<string, TableInfo>()
    for (const row of r.rows as Record<string, string>[]) {
      const key = `${row.table_catalog}\n${row.table_schema}\n${row.table_name}`
      let t = byName.get(key)
      if (!t) byName.set(key, (t = { catalog: row.table_catalog, schema: row.table_schema, table: row.table_name, columns: [] }))
      t.columns.push({ name: row.column_name, type: row.data_type })
    }
    tables.value = [...byName.values()]
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

/** Reads again after a change, even if a read that missed it is under way. */
const invalidate = () => (pending ? pending.then(refresh) : refresh())

export function useTables() {
  return { tables, targets, error, refresh, invalidate }
}
