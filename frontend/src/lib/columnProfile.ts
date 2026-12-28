// Read-only DuckDB profiling queries and result parsers for a local table column.

import { classifyColumnType } from './columnType'

export type ProfileKind = 'number' | 'date' | 'other'

export const DEFAULT_HISTOGRAM_BINS = 12

export interface ColumnProfileQueries {
  kind: ProfileKind
  isTimestamp: boolean
  summarySql: string
  topValuesSql: string
  histogramSql: string | null
}

export interface ProfileSummary {
  totalRows: number
  nullCount: number
  distinctCount: number
  min: string | null
  max: string | null
  mean: number | null
}

export interface TopValue {
  value: string
  count: number
}

export interface HistogramBin {
  bucket: number
  count: number
  lo: number
  hi: number
}

export interface ColumnProfileData {
  kind: ProfileKind
  isTimestamp: boolean
  summary: ProfileSummary
  topValues: TopValue[]
  histogram: HistogramBin[]
}

/** Quotes a SQL identifier by doubling embedded double quotes. */
export function quoteIdent(name: string): string {
  return `"${name.replace(/"/g, '""')}"`
}

/** Classifies a DuckDB/Arrow column type for profiling (mean & histogram eligibility). */
export function profileKind(rawType: string | undefined): { kind: ProfileKind; isTimestamp: boolean } {
  const badge = classifyColumnType(rawType)
  if (badge.category === 'int' || badge.category === 'float') {
    return { kind: 'number', isTimestamp: false }
  }
  if (badge.category === 'date' && badge.label === 'DATE') {
    return { kind: 'date', isTimestamp: false }
  }
  if (badge.category === 'date' && badge.label === 'TS') {
    return { kind: 'date', isTimestamp: true }
  }
  return { kind: 'other', isTimestamp: false }
}

/** Builds read-only SELECT queries to profile a column of a local DuckDB table. */
export function buildProfileQueries(
  table: string,
  column: string,
  rawType?: string,
  bins = DEFAULT_HISTOGRAM_BINS,
): ColumnProfileQueries {
  const t = quoteIdent(table)
  const c = quoteIdent(column)
  const { kind, isTimestamp } = profileKind(rawType)
  const safeBins = Math.max(1, Math.floor(bins))

  const summaryCols = [
    'COUNT(*) AS total_rows',
    `COUNT(*) - COUNT(${c}) AS null_count`,
    `COUNT(DISTINCT ${c}) AS distinct_count`,
    `CAST(MIN(${c}) AS VARCHAR) AS min_val`,
    `CAST(MAX(${c}) AS VARCHAR) AS max_val`,
  ]
  if (kind === 'number') {
    summaryCols.push(`AVG(CAST(${c} AS DOUBLE)) AS mean_val`)
  }
  const summarySql = `SELECT ${summaryCols.join(', ')} FROM ${t}`

  const topValuesSql =
    `SELECT CAST(${c} AS VARCHAR) AS value, COUNT(*) AS count ` +
    `FROM ${t} WHERE ${c} IS NOT NULL ` +
    `GROUP BY ${c} ORDER BY count DESC, value ASC LIMIT 10`

  let histogramSql: string | null = null
  if (kind === 'number' || kind === 'date') {
    const expr = kind === 'date' ? `CAST(EPOCH(${c}) AS DOUBLE)` : `CAST(${c} AS DOUBLE)`
    histogramSql =
      `WITH vals AS (SELECT ${expr} AS v FROM ${t} WHERE ${c} IS NOT NULL AND isfinite(${expr})), ` +
      `bounds AS (SELECT MIN(v) AS lo, MAX(v) AS hi FROM vals) ` +
      `SELECT ` +
      `CASE WHEN b.hi = b.lo THEN 0 ` +
      `ELSE LEAST(GREATEST(CAST(FLOOR(((vals.v - b.lo) / (b.hi - b.lo)) * ${safeBins}) AS INTEGER), 0), ${safeBins - 1}) END AS bucket, ` +
      `COUNT(*) AS count, b.lo AS range_min, b.hi AS range_max ` +
      `FROM vals, bounds b WHERE b.lo IS NOT NULL ` +
      `GROUP BY bucket, b.lo, b.hi ORDER BY bucket`
  }

  return { kind, isTimestamp, summarySql, topValuesSql, histogramSql }
}

function toCount(v: unknown): number {
  if (typeof v === 'bigint') return Math.max(0, Number(v))
  const n = Number(v)
  return Number.isFinite(n) && n >= 0 ? n : 0
}

function toNullableNumber(v: unknown): number | null {
  if (v === null || v === undefined) return null
  if (typeof v === 'bigint') return Number(v)
  const n = Number(v)
  return Number.isFinite(n) ? n : null
}

export function parseSummary(rows: Record<string, unknown>[], kind: ProfileKind): ProfileSummary {
  const row = rows[0] ?? {}
  return {
    totalRows: toCount(row.total_rows),
    nullCount: toCount(row.null_count),
    distinctCount: toCount(row.distinct_count),
    min: row.min_val === null || row.min_val === undefined ? null : String(row.min_val),
    max: row.max_val === null || row.max_val === undefined ? null : String(row.max_val),
    mean: kind === 'number' ? toNullableNumber(row.mean_val) : null,
  }
}

export function parseTopValues(rows: Record<string, unknown>[]): TopValue[] {
  return rows.map((row) => ({
    value: row.value === null || row.value === undefined ? '' : String(row.value),
    count: toCount(row.count),
  }))
}

export function parseHistogram(
  rows: Record<string, unknown>[],
  bins = DEFAULT_HISTOGRAM_BINS,
): HistogramBin[] {
  if (!rows.length) return []
  const rangeMin = Number(rows[0].range_min)
  const rangeMax = Number(rows[0].range_max)
  if (!Number.isFinite(rangeMin) || !Number.isFinite(rangeMax)) return []

  if (rangeMin === rangeMax) {
    const count = rows.reduce((sum, r) => sum + toCount(r.count), 0)
    return [{ bucket: 0, count, lo: rangeMin, hi: rangeMax }]
  }

  const safeBins = Math.max(1, Math.floor(bins))
  const counts = new Map<number, number>()
  for (const row of rows) {
    const b = Number(row.bucket)
    if (Number.isInteger(b) && b >= 0 && b < safeBins) {
      counts.set(b, (counts.get(b) ?? 0) + toCount(row.count))
    }
  }

  const span = rangeMax - rangeMin
  const out: HistogramBin[] = []
  for (let i = 0; i < safeBins; i++) {
    out.push({
      bucket: i,
      count: counts.get(i) ?? 0,
      lo: rangeMin + (i / safeBins) * span,
      hi: rangeMin + ((i + 1) / safeBins) * span,
    })
  }
  return out
}

export function formatPercent(part: number, total: number): string {
  if (total <= 0 || part <= 0) return '0%'
  const pct = (part / total) * 100
  if (pct >= 100) return '100%'
  if (pct < 0.1) return '<0.1%'
  return `${pct.toFixed(1)}%`
}

export function formatNumber(n: number): string {
  if (!Number.isFinite(n)) return String(n)
  const abs = Math.abs(n)
  if (abs >= 1e9 || (abs > 0 && abs < 1e-4)) return n.toExponential(2)
  return n.toLocaleString(undefined, { maximumFractionDigits: 4 })
}

export function formatDateEpoch(seconds: number, isTimestamp: boolean, spanSeconds?: number): string {
  const d = new Date(seconds * 1000)
  if (Number.isNaN(d.getTime())) return ''
  const iso = d.toISOString()
  if (!isTimestamp) return iso.slice(0, 10)
  if (spanSeconds !== undefined && spanSeconds < 120) return iso.slice(0, 19).replace('T', ' ')
  if (spanSeconds !== undefined && spanSeconds >= 86400 * 3) return iso.slice(0, 10)
  return iso.slice(0, 16).replace('T', ' ')
}

export function formatBinEdge(
  value: number,
  kind: ProfileKind,
  isTimestamp: boolean,
  spanSeconds?: number,
): string {
  return kind === 'date' ? formatDateEpoch(value, isTimestamp, spanSeconds) : formatNumber(value)
}

export function formatBinRange(
  bin: HistogramBin,
  kind: ProfileKind,
  isTimestamp: boolean,
  spanSeconds?: number,
): string {
  const lo = formatBinEdge(bin.lo, kind, isTimestamp, spanSeconds)
  if (bin.lo === bin.hi) return lo
  const hi = formatBinEdge(bin.hi, kind, isTimestamp, spanSeconds)
  return `${lo} – ${hi}`
}
