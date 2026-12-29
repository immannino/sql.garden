import { reactive, markRaw } from 'vue'

export interface ChartResult {
  columns: string[]
  /** The columns' types, where the source gave them. */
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
  /** Inline SQL that produced this result (runtime only). Lets a remounted
   *  card reuse the result instead of re-querying. */
  sql?: string
}

// Module-level — shared between ChartCard (writes after running inline SQL)
// and ChartPropertiesPanel (reads for column lists, also runs SQL).
const _results = reactive<Record<string, ChartResult>>({})

export function useChartResults() {
  return {
    chartResults: _results,
    setChartResult(id: string, r: ChartResult) {
      _results[id] = { ...r, rows: markRaw(r.rows) }
    },
    clearChartResult(id: string) { delete _results[id] },
  }
}
