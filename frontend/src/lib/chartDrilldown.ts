// Explore chart drill-down: maps clicked marks on supported chart types to
// column/value criteria and builds a read-only SELECT wrapping the source query
// using the same literal quoting rules as query variables (params.ts).
import type { ChartNode } from '../stores/schema'
import { coerceTabFilterValue, type TabFilter } from './exploreFilters'
import { formatParamLiteral, type Dialect, type ParamType } from './params'
import { isReadOnly } from './sqlText'

export const DRILLABLE_CHART_TYPES: ReadonlySet<ChartNode['chartType']> = new Set([
  'barY',
  'barX',
  'pie',
  'donut',
  'cell',
  'dot',
])

export function isDrillableChartType(chartType: ChartNode['chartType']): boolean {
  return DRILLABLE_CHART_TYPES.has(chartType)
}

export interface DrillCriterion {
  column: string
  value: unknown
}

export interface DrillFilterMatch {
  name: string
  value: string
}

/**
 * Matches clicked chart criteria against the active Explore tab's filters.
 * Returns only criteria whose column name equals a tab filter's variable name
 * and whose value is non-null and accepted by the variable's declared type(s).
 */
export function matchDrillFilters(
  criteria: readonly DrillCriterion[],
  filters: readonly TabFilter[],
): DrillFilterMatch[] {
  if (!criteria.length || !filters.length) return []
  const byName = new Map(filters.map((f) => [f.name, f]))
  const matches: DrillFilterMatch[] = []
  const seen = new Set<string>()
  for (const c of criteria) {
    if (seen.has(c.column)) continue
    const filter = byName.get(c.column)
    if (!filter) continue
    const value = coerceTabFilterValue(filter, c.value)
    if (value === null) continue
    seen.add(c.column)
    matches.push({ name: filter.name, value })
  }
  return matches
}

export interface ChartDrillEvent {
  criteria: DrillCriterion[]
  row: Record<string, unknown>
  /** Viewport coordinates for anchoring the popover. */
  clientX: number
  clientY: number
  /** Triggering SVG mark element, so focus can return on Escape. */
  anchorEl: Element | null
}

/** Column/value filters represented by a single mark on a drillable chart. */
export function drillCriteria(
  chartType: ChartNode['chartType'],
  row: Record<string, unknown>,
  cols: { xColumn?: string; yColumn?: string; colorColumn?: string },
): DrillCriterion[] {
  const out: DrillCriterion[] = []
  const add = (col?: string) => {
    if (!col || out.some((c) => c.column === col)) return
    out.push({ column: col, value: row[col] })
  }
  switch (chartType) {
    case 'barY':
      add(cols.xColumn)
      if (cols.colorColumn) add(cols.colorColumn)
      break
    case 'barX':
      add(cols.yColumn)
      if (cols.colorColumn) add(cols.colorColumn)
      break
    case 'pie':
    case 'donut':
      add(cols.xColumn)
      break
    case 'cell':
      add(cols.xColumn)
      add(cols.yColumn)
      break
    case 'dot':
      add(cols.xColumn)
      add(cols.yColumn)
      if (cols.colorColumn) add(cols.colorColumn)
      break
  }
  return out
}

export function formatDrillValue(value: unknown): string {
  if (value === null || value === undefined) return 'NULL'
  if (typeof value === 'object') {
    if (value instanceof Date && !Number.isNaN(value.getTime())) return value.toISOString()
    try { return JSON.stringify(value) } catch { return String(value) }
  }
  return String(value)
}

export function formatDrillCriteria(criteria: DrillCriterion[]): string {
  return criteria
    .map((c) => (c.value === null || c.value === undefined ? `${c.column} IS NULL` : `${c.column} = ${formatDrillValue(c.value)}`))
    .join(' · ')
}

const isWord = (c: string) => /[\w\u0080-\uffff]/.test(c)
const dollarTag = /\$(?:[A-Za-z_]\w*)?\$/y

/**
 * Extracts a single read-only SQL statement without a trailing semicolon, or
 * returns null if the SQL is empty, has multiple statements, or is not read-only.
 */
export function singleReadOnlyStatement(sql: string): string | null {
  const n = sql.length
  const parts: Array<{ raw: string; stripped: string }> = []
  let start = 0
  let stripped = ''
  for (let i = 0; i < n;) {
    const c = sql[i]
    const prev = sql[i - 1] ?? ''
    if (c === "'" || c === '"') {
      const escapes = c === "'" && (prev === 'e' || prev === 'E') && !isWord(sql[i - 2] ?? '')
      for (i++; i < n; i++) {
        if (escapes && sql[i] === '\\') { i++; continue }
        if (sql[i] !== c) continue
        if (sql[i + 1] === c) { i++; continue }
        i++
        break
      }
      stripped += ' '
    } else if (sql.startsWith('--', i)) {
      const end = sql.indexOf('\n', i)
      i = end < 0 ? n : end + 1
      stripped += ' '
    } else if (sql.startsWith('/*', i)) {
      let depth = 1
      for (i += 2; i < n && depth > 0;) {
        if (sql.startsWith('/*', i)) { depth++; i += 2 }
        else if (sql.startsWith('*/', i)) { depth--; i += 2 }
        else i++
      }
      stripped += ' '
    } else if (c === '$' && !isWord(prev)) {
      dollarTag.lastIndex = i
      const m = dollarTag.exec(sql)
      if (m) {
        const close = sql.indexOf(m[0], i + m[0].length)
        i = close < 0 ? n : close + m[0].length
        stripped += ' '
      } else {
        stripped += c
        i++
      }
    } else if (c === ';') {
      parts.push({ raw: sql.slice(start, i), stripped })
      stripped = ''
      i++
      start = i
    } else {
      stripped += c
      i++
    }
  }
  parts.push({ raw: sql.slice(start), stripped })

  const nonEmpty = parts.filter((p) => p.stripped.trim().length > 0)
  if (nonEmpty.length !== 1) return null
  if (!isReadOnly(nonEmpty[0].stripped)) return null
  return nonEmpty[0].raw.trim()
}

function quoteIdent(name: string): string {
  if (!name || name.includes('\0')) throw new Error('Invalid column name')
  return `"${name.replaceAll('"', '""')}"`
}

function toParamInput(value: unknown): { type: ParamType; text: string } {
  if (typeof value === 'boolean') return { type: 'bool', text: value ? 'true' : 'false' }
  if (typeof value === 'number' && Number.isFinite(value)) {
    return { type: Number.isInteger(value) ? 'int' : 'number', text: String(value) }
  }
  if (typeof value === 'bigint') return { type: 'int', text: value.toString() }
  if (typeof value === 'string') return { type: 'text', text: value }
  if (value instanceof Date && !Number.isNaN(value.getTime())) return { type: 'text', text: value.toISOString() }
  if (typeof value === 'object' && value !== null) return { type: 'text', text: JSON.stringify(value) }
  return { type: 'text', text: String(value) }
}

/**
 * Wraps a single read-only source query in a SELECT filtered by `criteria`.
 * Values are serialized exclusively via `formatParamLiteral` from `params.ts`.
 * Returns null if `sourceSql` cannot be safely wrapped as a read-only SELECT.
 */
export function buildDrillSql(
  sourceSql: string,
  criteria: DrillCriterion[],
  dialect: Dialect = 'duckdb',
): string | null {
  if (!criteria.length) return null
  const inner = singleReadOnlyStatement(sourceSql)
  if (!inner) return null
  const predicates = criteria.map((c) => {
    const col = quoteIdent(c.column)
    if (c.value === null || c.value === undefined) return `${col} IS NULL`
    const { type, text } = toParamInput(c.value)
    return `${col} = ${formatParamLiteral(type, text, dialect)}`
  })
  return `SELECT * FROM (\n${inner}\n) AS _sqg_drill\nWHERE ${predicates.join(' AND ')}`
}

/** Above this mark count, use roving tabindex so Tab doesn't trap focus across hundreds of dots. */
const DIRECT_TAB_LIMIT = 50

/**
 * Makes a set of SVG marks clickable and keyboard-accessible (Enter/Space to
 * activate, Arrow/Home/End to navigate between marks). Uses one delegated
 * click/keydown handler on `container`.
 */
export function wireDrillMarks(
  container: SVGElement,
  items: Array<{ el: SVGElement; row: Record<string, unknown> }>,
  chartType: ChartNode['chartType'],
  cols: { xColumn?: string; yColumn?: string; colorColumn?: string },
  onSelect: (ev: ChartDrillEvent) => void,
): void {
  interface Entry { index: number; el: SVGElement; row: Record<string, unknown>; criteria: DrillCriterion[] }
  const entries: Entry[] = []
  const byEl = new WeakMap<Element, Entry>()

  for (const item of items) {
    const criteria = drillCriteria(chartType, item.row, cols)
    if (!criteria.length) continue
    const entry: Entry = { index: entries.length, el: item.el, row: item.row, criteria }
    entries.push(entry)
    byEl.set(item.el, entry)
  }
  if (!entries.length) return

  const roving = entries.length > DIRECT_TAB_LIMIT
  let active = 0

  for (const e of entries) {
    e.el.classList.add('drill-mark')
    e.el.setAttribute('role', 'button')
    e.el.setAttribute('aria-label', formatDrillCriteria(e.criteria))
    e.el.setAttribute('tabindex', !roving || e.index === 0 ? '0' : '-1')
    e.el.setAttribute('data-drill-mark', String(e.index))
  }

  const activateRoving = (idx: number) => {
    if (!roving || idx === active) return
    entries[active]?.el.setAttribute('tabindex', '-1')
    entries[idx]?.el.setAttribute('tabindex', '0')
    active = idx
  }

  const findEntry = (target: EventTarget | null): Entry | undefined => {
    let cur = target instanceof Element ? target : null
    while (cur && cur !== container) {
      const hit = byEl.get(cur)
      if (hit) return hit
      cur = cur.parentElement
    }
    return undefined
  }

  const focusEntry = (idx: number) => {
    const clamped = (idx + entries.length) % entries.length
    activateRoving(clamped)
    entries[clamped].el.focus()
  }

  container.addEventListener('click', (e: MouseEvent) => {
    const hit = findEntry(e.target)
    if (!hit) return
    e.stopPropagation()
    activateRoving(hit.index)
    onSelect({
      criteria: hit.criteria,
      row: hit.row,
      clientX: e.clientX,
      clientY: e.clientY,
      anchorEl: hit.el,
    })
  })

  container.addEventListener('keydown', (e: KeyboardEvent) => {
    const hit = findEntry(e.target)
    if (!hit) return
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      e.stopPropagation()
      activateRoving(hit.index)
      const rect = hit.el.getBoundingClientRect()
      onSelect({
        criteria: hit.criteria,
        row: hit.row,
        clientX: rect.left + rect.width / 2,
        clientY: rect.top + rect.height / 2,
        anchorEl: hit.el,
      })
    } else if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
      e.preventDefault()
      e.stopPropagation()
      focusEntry(hit.index + 1)
    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
      e.preventDefault()
      e.stopPropagation()
      focusEntry(hit.index - 1)
    } else if (e.key === 'Home') {
      e.preventDefault()
      e.stopPropagation()
      focusEntry(0)
    } else if (e.key === 'End') {
      e.preventDefault()
      e.stopPropagation()
      focusEntry(entries.length - 1)
    }
  })
}
