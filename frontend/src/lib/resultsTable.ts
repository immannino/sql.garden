import { reactive } from 'vue'
import { classifyColumnType } from './columnType'
import { createPivotConfig, type PivotConfig } from './pivot'

export type SortDir = 'asc' | 'desc'

export interface SortState {
  column: string
  dir: SortDir
}

export interface ResultsTableState {
  sort: SortState | null
  filters: Record<string, string>
  hidden: Set<string>
  showFilters: boolean
  pivot: PivotConfig
}

export function createResultsTableState(): ResultsTableState {
  return {
    sort: null,
    filters: {},
    hidden: new Set<string>(),
    showFilters: false,
    pivot: createPivotConfig(),
  }
}

// Ephemeral view state keyed by card/pane id; never persisted to workspace or storage.
const _states = new Map<string, ResultsTableState>()

export function getResultsTableState(key: string): ResultsTableState {
  let state = _states.get(key)
  if (!state) {
    state = reactive(createResultsTableState()) as ResultsTableState
    _states.set(key, state)
  }
  return state
}

export function clearResultsTableState(key?: string): void {
  if (key === undefined) _states.clear()
  else _states.delete(key)
}

/** Cycle sort order for a column header click: off -> asc -> desc -> off. */
export function nextSortState(current: SortState | null, column: string): SortState | null {
  if (!current || current.column !== column) return { column, dir: 'asc' }
  if (current.dir === 'asc') return { column, dir: 'desc' }
  return null
}

/** Format any cell value as plain text (never HTML). */
export function formatCellText(v: unknown): string {
  if (v === null || v === undefined) return 'NULL'
  if (v instanceof Date) return Number.isNaN(v.getTime()) ? String(v) : v.toISOString()
  if (typeof v === 'object') {
    try {
      return JSON.stringify(v)
    } catch {
      return String(v)
    }
  }
  return String(v)
}

const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?)?$/
const TIME_RE = /^(\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d+))?)?$/

function toNumber(v: unknown): number {
  if (typeof v === 'number') return v
  if (typeof v === 'bigint') return Number(v)
  if (typeof v === 'string') {
    const trimmed = v.trim()
    if (!trimmed) return Number.NaN
    return Number(trimmed)
  }
  return Number.NaN
}

function toTimeOfDayMs(s: string): number {
  const m = TIME_RE.exec(s.trim())
  if (!m) return Number.NaN
  const hours = Number(m[1])
  const mins = Number(m[2])
  const secs = m[3] ? Number(m[3]) : 0
  const frac = m[4] ? Number(`0.${m[4]}`) : 0
  return ((hours * 60 + mins) * 60 + secs + frac) * 1000
}

function toDateMs(v: unknown): number {
  if (v instanceof Date) return v.getTime()
  if (typeof v === 'number') return v
  if (typeof v === 'bigint') return Number(v)
  if (typeof v === 'string') {
    const s = v.trim()
    if (!s) return Number.NaN
    // Normalize SQL "YYYY-MM-DD HH:MM:SS..." to ISO "T" separator for cross-engine Date.parse consistency.
    const normalized = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(s) ? s.replace(' ', 'T') : s
    const parsed = Date.parse(normalized)
    if (!Number.isNaN(parsed)) return parsed
    return toTimeOfDayMs(s)
  }
  return Number.NaN
}

function toBoolNum(v: unknown): number | null {
  if (typeof v === 'boolean') return v ? 1 : 0
  if (typeof v === 'number') return v === 0 ? 0 : 1
  if (typeof v === 'string') {
    const lower = v.trim().toLowerCase()
    if (lower === 'false' || lower === '0' || lower === 'f') return 0
    if (lower === 'true' || lower === '1' || lower === 't') return 1
  }
  return null
}

function compareStrings(a: unknown, b: unknown): number {
  const sa = formatCellText(a)
  const sb = formatCellText(b)
  const ci = sa.localeCompare(sb, undefined, { sensitivity: 'base' })
  if (ci !== 0) return ci
  return sa.localeCompare(sb)
}

/**
 * Compare two cell values for sorting.
 * Nulls and undefined always sort last regardless of direction.
 * Numbers and dates sort by value.
 */
export function compareCellValues(
  a: unknown,
  b: unknown,
  columnType: string | undefined,
  dir: SortDir,
): number {
  const aNull = a === null || a === undefined
  const bNull = b === null || b === undefined
  if (aNull && bNull) return 0
  if (aNull) return 1
  if (bNull) return -1

  const sign = dir === 'asc' ? 1 : -1
  const badge = classifyColumnType(columnType)

  if (badge.category === 'int' || badge.category === 'float') {
    if (typeof a === 'bigint' && typeof b === 'bigint') {
      return (a < b ? -1 : a > b ? 1 : 0) * sign
    }
    const na = toNumber(a)
    const nb = toNumber(b)
    const aNaN = Number.isNaN(na)
    const bNaN = Number.isNaN(nb)
    if (aNaN && bNaN) return compareStrings(a, b) * sign
    if (aNaN) return 1
    if (bNaN) return -1
    if (na !== nb) return (na < nb ? -1 : 1) * sign
    return 0
  }

  if (badge.category === 'date') {
    const da = toDateMs(a)
    const db = toDateMs(b)
    const aNaN = Number.isNaN(da)
    const bNaN = Number.isNaN(db)
    if (!aNaN && !bNaN) {
      if (da !== db) return (da < db ? -1 : 1) * sign
      return 0
    }
    if (aNaN && bNaN) return compareStrings(a, b) * sign
    return aNaN ? 1 : -1
  }

  if (badge.category === 'bool') {
    const ba = toBoolNum(a)
    const bb = toBoolNum(b)
    if (ba !== null && bb !== null) return (ba - bb) * sign
  }

  if (badge.category === 'other') {
    if (typeof a === 'bigint' && typeof b === 'bigint') {
      return (a < b ? -1 : a > b ? 1 : 0) * sign
    }
    if (typeof a === 'number' && typeof b === 'number') {
      const aNaN = Number.isNaN(a)
      const bNaN = Number.isNaN(b)
      if (aNaN && bNaN) return 0
      if (aNaN) return 1
      if (bNaN) return -1
      return (a < b ? -1 : a > b ? 1 : 0) * sign
    }
    if (a instanceof Date && b instanceof Date) {
      const da = a.getTime()
      const db = b.getTime()
      if (!Number.isNaN(da) && !Number.isNaN(db)) {
        return (da < db ? -1 : da > db ? 1 : 0) * sign
      }
    }
    if (typeof a === 'boolean' && typeof b === 'boolean') {
      return (Number(a) - Number(b)) * sign
    }
    if (typeof a === 'string' && typeof b === 'string' && ISO_DATE_RE.test(a.trim()) && ISO_DATE_RE.test(b.trim())) {
      const da = toDateMs(a)
      const db = toDateMs(b)
      if (!Number.isNaN(da) && !Number.isNaN(db)) {
        return (da < db ? -1 : da > db ? 1 : 0) * sign
      }
    }
  }

  return compareStrings(a, b) * sign
}

export function filterAndSortRows(
  rows: readonly Record<string, unknown>[],
  columns: readonly string[],
  columnTypes: readonly string[] | undefined,
  filters: Readonly<Record<string, string>>,
  sort: SortState | null,
): Record<string, unknown>[] {
  const colSet = new Set(columns)
  const activeFilters: [string, string][] = []
  for (const [col, raw] of Object.entries(filters)) {
    if (raw && colSet.has(col)) activeFilters.push([col, raw.toLowerCase()])
  }

  let out: Record<string, unknown>[]
  if (activeFilters.length) {
    out = rows.filter((row) =>
      activeFilters.every(([col, needle]) => formatCellText(row[col]).toLowerCase().includes(needle)),
    )
  } else {
    out = sort ? rows.slice() : (rows as Record<string, unknown>[])
  }

  if (sort && colSet.has(sort.column)) {
    const colIdx = columns.indexOf(sort.column)
    const colType = columnTypes?.[colIdx]
    const colName = sort.column
    const dir = sort.dir
    // Ensure we never mutate the caller's rows array.
    if (out === rows) out = rows.slice()
    out.sort((a, b) => compareCellValues(a[colName], b[colName], colType, dir))
  }

  return out
}
