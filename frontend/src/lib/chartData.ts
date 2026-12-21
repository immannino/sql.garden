// Prepares query rows for Observable Plot.

// ISO-style dates as text: 2025-01, 2025-01-31, 2025-01-31 10:00, 2025-01-31T10:00:00Z.
const DATE_TEXT = /^\d{4}-\d{2}(-\d{2})?([T ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}(:?\d{2})?)?)?$/

/**
 * If every value in `column` is date-like text, returns copies of the rows
 * with those values as Dates, so a continuous axis becomes a time axis with
 * spaced-out ticks. Otherwise returns the rows unchanged.
 */
export function withDateColumn<T extends Record<string, unknown>>(rows: T[], column: string | null | undefined): T[] {
  if (!column) return rows
  let seen = 0
  for (const row of rows) {
    const v = row[column]
    if (v === null || v === undefined) continue
    if (typeof v !== 'string' || !DATE_TEXT.test(v)) return rows
    seen++
  }
  if (!seen) return rows
  return rows.map((row) => {
    const v = row[column]
    if (typeof v !== 'string') return row
    const d = new Date(v.length === 7 ? `${v}-01` : v.replace(' ', 'T'))
    return Number.isNaN(d.getTime()) ? row : { ...row, [column]: d }
  })
}

/**
 * Axis options for a category (band) x axis: when the labels won't fit side
 * by side in `width`, angle them and make room below, cutting long ones.
 */
export function bandAxisFit(values: unknown[], width: number): { tickRotate?: number; tickFormat?: (v: unknown) => string; marginBottom: number } {
  const labels = [...new Set(values.map((v) => String(v ?? '')))]
  const longest = labels.reduce((n, l) => Math.max(n, l.length), 0)
  const CHAR = 6 // px per character at the chart's 10px font
  if (!labels.length || labels.length * (longest * CHAR + 6) <= width) return { marginBottom: 36 }
  const MAX = 14
  const shown = Math.min(longest, MAX)
  return {
    tickRotate: -35,
    tickFormat: (v) => { const s = String(v ?? ''); return s.length > MAX ? s.slice(0, MAX - 1) + '…' : s },
    // the angled label's height, plus room for the axis title
    marginBottom: Math.min(110, Math.ceil(shown * CHAR * Math.sin(Math.PI * 35 / 180)) + 28),
  }
}
