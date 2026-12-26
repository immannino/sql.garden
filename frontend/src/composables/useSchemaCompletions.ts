import { computed, watch } from 'vue'
import { useSchemaStore } from '../stores/schema'
import { useQueryResults } from './useQueryResults'
import { useTables } from './useTables'
import { loadServerSchema, serverSchema } from './useServerSchema'
import type { Connection } from '../lib/connection'
import { IS_DESKTOP } from '../lib/env'

/**
 * What an SQL editor should complete, for the place its SQL runs: the canvas's
 * tables, a connected database through DuckDB (theirs and the canvas's), or a
 * Postgres server (only the server's).
 */
export function useSchemaCompletions(connection: () => Connection | undefined = () => undefined) {
  const schemaStore = useSchemaStore()
  const { results } = useQueryResults()
  const { tables, refresh } = useTables()

  const target = computed(() => (IS_DESKTOP ? connection() : undefined))
  /** The SQL is sent to a Postgres server as it is. */
  const onServer = computed(() => !!target.value && !target.value.schema)

  watch(target, (t) => {
    if (!t) return
    if (!t.schema) loadServerSchema(t.catalog)
    else if (!tables.value.some((x) => x.catalog === t.catalog)) refresh()
  }, { immediate: true })

  /** Tables and query cards of this canvas, with the columns known so far. */
  function canvas(): Record<string, readonly string[]> {
    const schema: Record<string, readonly string[]> = {}
    for (const node of schemaStore.nodes) {
      if (node.kind === 'table' || node.kind === 'data') {
        schema[node.name] = node.columns.map((c) => c.name)
      } else if (node.kind === 'query') {
        const r = results[node.id]
        if (r?.columns?.length) {
          schema[node.name] = r.columns
        } else if (node.isView) {
          // View exists but hasn't been run yet — list it with no columns
          schema[node.name] = []
        }
      }
    }
    return schema
  }

  const sqlSchema = computed<Record<string, readonly string[]>>(() => {
    const t = target.value
    if (!t) return canvas()
    if (!t.schema) return serverSchema(t.catalog)
    const theirs = tables.value
      .filter((x) => x.catalog === t.catalog && x.schema === t.schema)
      .map((x) => [x.table, x.columns.map((c) => c.name)])
    return { ...canvas(), ...Object.fromEntries(theirs) }
  })

  return { sqlSchema, onServer }
}
