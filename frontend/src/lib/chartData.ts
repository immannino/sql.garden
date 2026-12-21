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
