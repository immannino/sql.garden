import { describe, expect, it } from 'vitest'
import {
  buildProfileQueries,
  formatBinRange,
  formatDateEpoch,
  formatNumber,
  formatPercent,
  parseHistogram,
  parseSummary,
  parseTopValues,
  profileKind,
  quoteIdent,
} from './columnProfile'

describe('columnProfile SQL builder', () => {
  it('quotes identifiers by doubling double quotes', () => {
    expect(quoteIdent('orders')).toBe('"orders"')
    expect(quoteIdent('my "weird" col')).toBe('"my ""weird"" col"')
  })

  it('classifies numeric, date/timestamp, and other column types', () => {
    for (const t of ['INTEGER', 'BIGINT', 'DOUBLE', 'DECIMAL(18,2)', 'Int64', 'Float64']) {
      expect(profileKind(t), t).toEqual({ kind: 'number', isTimestamp: false })
    }
    expect(profileKind('DATE')).toEqual({ kind: 'date', isTimestamp: false })
    expect(profileKind('Date32')).toEqual({ kind: 'date', isTimestamp: false })
    expect(profileKind('TIMESTAMP')).toEqual({ kind: 'date', isTimestamp: true })
    expect(profileKind('TIMESTAMP WITH TIME ZONE')).toEqual({ kind: 'date', isTimestamp: true })
    expect(profileKind('Timestamp[us]')).toEqual({ kind: 'date', isTimestamp: true })
    for (const t of ['VARCHAR', 'BOOLEAN', 'TIME', 'INTERVAL', 'UUID', 'LIST<INT>', undefined]) {
      expect(profileKind(t), String(t)).toEqual({ kind: 'other', isTimestamp: false })
    }
  })

  it('builds read-only summary, top 10, and histogram queries for numbers', () => {
    const q = buildProfileQueries('my "tbl"', 'price "usd"', 'DOUBLE', 10)
    expect(q.kind).toBe('number')
    expect(q.summarySql).toContain('FROM "my ""tbl"""')
    expect(q.summarySql).toContain('COUNT(*) AS total_rows')
    expect(q.summarySql).toContain('COUNT(*) - COUNT("price ""usd""") AS null_count')
    expect(q.summarySql).toContain('COUNT(DISTINCT "price ""usd""") AS distinct_count')
    expect(q.summarySql).toContain('CAST(MIN("price ""usd""") AS VARCHAR) AS min_val')
    expect(q.summarySql).toContain('CAST(MAX("price ""usd""") AS VARCHAR) AS max_val')
    expect(q.summarySql).toContain('AVG(CAST("price ""usd""" AS DOUBLE)) AS mean_val')

    expect(q.topValuesSql).toContain('FROM "my ""tbl"""')
    expect(q.topValuesSql).toContain('WHERE "price ""usd""" IS NOT NULL')
    expect(q.topValuesSql).toContain('GROUP BY "price ""usd"""')
    expect(q.topValuesSql).toContain('LIMIT 10')

    expect(q.histogramSql).not.toBeNull()
    expect(q.histogramSql).toContain('CAST("price ""usd""" AS DOUBLE)')
    expect(q.histogramSql).toContain('isfinite(')
    expect(q.histogramSql).toContain('* 10')
    expect(q.histogramSql).toContain(', 9)')

    for (const sql of [q.summarySql, q.topValuesSql, q.histogramSql!]) {
      expect(sql).toMatch(/^(SELECT|WITH)\b/)
      expect(sql).not.toMatch(/\b(CREATE|INSERT|UPDATE|DELETE|ALTER|DROP|TRUNCATE|COPY)\b/i)
    }
  })

  it('uses EPOCH for date and timestamp histograms and omits mean', () => {
    const q = buildProfileQueries('events', 'created_at', 'TIMESTAMP')
    expect(q.kind).toBe('date')
    expect(q.isTimestamp).toBe(true)
    expect(q.summarySql).not.toContain('AVG(')
    expect(q.histogramSql).not.toBeNull()
    expect(q.histogramSql).toContain('CAST(EPOCH("created_at") AS DOUBLE)')
  })

  it('omits mean and histogram for text/other columns', () => {
    const q = buildProfileQueries('users', 'name', 'VARCHAR')
    expect(q.kind).toBe('other')
    expect(q.summarySql).not.toContain('AVG(')
    expect(q.histogramSql).toBeNull()
    expect(q.topValuesSql).toContain('LIMIT 10')
  })
})

describe('columnProfile parsers and formatters', () => {
  it('parses summary rows including nulls and bigint values', () => {
    expect(
      parseSummary(
        [{ total_rows: 100n, null_count: 5n, distinct_count: 42n, min_val: '1', max_val: '99', mean_val: 50.5 }],
        'number',
      ),
    ).toEqual({
      totalRows: 100,
      nullCount: 5,
      distinctCount: 42,
      min: '1',
      max: '99',
      mean: 50.5,
    })

    expect(
      parseSummary(
        [{ total_rows: 0, null_count: 0, distinct_count: 0, min_val: null, max_val: null, mean_val: null }],
        'number',
      ),
    ).toEqual({
      totalRows: 0,
      nullCount: 0,
      distinctCount: 0,
      min: null,
      max: null,
      mean: null,
    })

    expect(parseSummary([{ total_rows: 3, null_count: 0, distinct_count: 2, min_val: 'a', max_val: 'b' }], 'other').mean).toBeNull()
  })

  it('parses top values', () => {
    expect(parseTopValues([{ value: 'alice', count: 4n }, { value: '', count: 2 }])).toEqual([
      { value: 'alice', count: 4 },
      { value: '', count: 2 },
    ])
  })

  it('fills sparse histogram bins and handles constant values', () => {
    expect(parseHistogram([])).toEqual([])

    expect(parseHistogram([{ bucket: 0, count: 7, range_min: 5, range_max: 5 }], 4)).toEqual([
      { bucket: 0, count: 7, lo: 5, hi: 5 },
    ])

    const bins = parseHistogram(
      [
        { bucket: 0, count: 2, range_min: 0, range_max: 100 },
        { bucket: 3, count: 5, range_min: 0, range_max: 100 },
      ],
      4,
    )
    expect(bins).toEqual([
      { bucket: 0, count: 2, lo: 0, hi: 25 },
      { bucket: 1, count: 0, lo: 25, hi: 50 },
      { bucket: 2, count: 0, lo: 50, hi: 75 },
      { bucket: 3, count: 5, lo: 75, hi: 100 },
    ])
  })

  it('formats percentages, numbers, dates, and bin ranges', () => {
    expect(formatPercent(0, 10)).toBe('0%')
    expect(formatPercent(10, 10)).toBe('100%')
    expect(formatPercent(1, 2000)).toBe('<0.1%')
    expect(formatPercent(1, 4)).toBe('25.0%')
    expect(formatPercent(1, 0)).toBe('0%')

    expect(formatNumber(12.34567)).toBe('12.3457')
    expect(formatNumber(2.5e10)).toBe('2.50e+10')

    const d = Date.UTC(2024, 0, 15, 13, 45, 30) / 1000
    expect(formatDateEpoch(d, false)).toBe('2024-01-15')
    expect(formatDateEpoch(d, true, 3600)).toBe('2024-01-15 13:45')
    expect(formatDateEpoch(d, true, 60)).toBe('2024-01-15 13:45:30')
    expect(formatDateEpoch(d, true, 86400 * 10)).toBe('2024-01-15')

    expect(formatBinRange({ bucket: 0, count: 3, lo: 5, hi: 5 }, 'number', false)).toBe('5')
    expect(formatBinRange({ bucket: 0, count: 3, lo: 0, hi: 10 }, 'number', false)).toBe('0 – 10')
  })
})
