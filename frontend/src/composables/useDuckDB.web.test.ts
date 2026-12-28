import { describe, it, expect, vi } from 'vitest'

vi.mock('@duckdb/duckdb-wasm', () => ({}))
vi.mock('@duckdb/duckdb-wasm/dist/duckdb-eh.wasm?url', () => ({ default: '' }))
vi.mock('@duckdb/duckdb-wasm/dist/duckdb-browser-eh.worker.js?url', () => ({ default: '' }))

const { decimalToNumber, inferUrlExt, temporalToText } = await import('./useDuckDB.web')

describe('decimalToNumber', () => {
  it('places the decimal point by the scale', () => {
    expect(decimalToNumber('90', 1)).toBe(9)
    expect(decimalToNumber('925', 2)).toBe(9.25)
    expect(decimalToNumber('12345', 3)).toBe(12.345)
    expect(decimalToNumber('-12345', 2)).toBe(-123.45)
    expect(decimalToNumber('5', 3)).toBe(0.005)
    expect(decimalToNumber('-5', 2)).toBe(-0.05)
    expect(decimalToNumber('0', 2)).toBe(0)
    expect(decimalToNumber('42', 0)).toBe(42)
    expect(decimalToNumber(null, 2)).toBeNull()
  })

  it('reads Arrow decimal values through String()', () => {
    const arrowLike = { toString: () => '-1999' }
    expect(decimalToNumber(arrowLike, 2)).toBe(-19.99)
  })
})

describe('temporalToText', () => {
  it('writes dates and timestamps as text, and leaves the rest', () => {
    const ms = Date.UTC(2026, 1, 1, 13, 5)
    expect(temporalToText(ms, 'Date32<DAY>')).toBe('2026-02-01')
    expect(temporalToText(ms, 'Timestamp<MICROSECOND>')).toBe('2026-02-01T13:05:00Z')
    expect(temporalToText(ms, 'Int64')).toBe(ms)
    expect(temporalToText(null, 'Date32<DAY>')).toBeNull()
  })
})

describe('inferUrlExt', () => {
  it('handles extensionless URLs, fragments, query strings, and unsafe characters', () => {
    expect(inferUrlExt('https://example.com/api/data')).toBe('csv')
    expect(inferUrlExt('https://example.com/data.parquet#section')).toBe('parquet')
    expect(inferUrlExt('https://example.com/data.json?token=1#top')).toBe('json')
    expect(inferUrlExt('https://example.com/data.jsonl')).toBe('jsonl')
    expect(inferUrlExt("https://example.com/evil.'+sql")).toBe('csv')
  })
})
