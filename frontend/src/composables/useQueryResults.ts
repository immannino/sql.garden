import { reactive, markRaw } from 'vue'

export interface NodeQueryResult {
  columns: string[]
  columnTypes?: string[]
  rows: Record<string, unknown>[]
  error: string | null
  isRunning: boolean
  /** Total rows the query produced; rows may hold only the first RESULT_ROW_LIMIT. */
  totalRows?: number
  truncated?: boolean
  /** There are more rows than totalRows. */
  more?: boolean
  /** How long the query took to run and be read. */
  durationMs?: number
}

// Module-level — shared across all composable consumers so ChartCards can
// reactively consume the latest output of any QueryCard.
const _results = reactive<Record<string, NodeQueryResult>>({})

type ResultListener = (id: string, r: NodeQueryResult) => void
const _listeners = new Set<ResultListener>()

/** Called whenever a node's query finishes successfully. Returns an unsubscribe function. */
export function onQueryResult(fn: ResultListener): () => void {
  _listeners.add(fn)
  return () => { _listeners.delete(fn) }
}

export function useQueryResults() {
  return {
    results: _results,
    setResult(id: string, r: NodeQueryResult) {
      // markRaw prevents Vue from deep-proxying every row object — rows are
      // read-only display data and don't need per-property change tracking.
      // Guard against Go returning null for empty result sets.
      _results[id] = { ...r, rows: markRaw(r.rows ?? []), columns: r.columns ?? [] }
      if (!r.isRunning && !r.error) {
        const stored = _results[id]
        for (const fn of _listeners) fn(id, stored)
      }
    },
    clearResult(id: string) { delete _results[id] },
  }
}
