import { describe, expect, it } from 'vitest'
import {
  compareCellValues,
  filterAndSortRows,
  formatCellText,
  nextSortState,
} from './resultsTable'

describe('nextSortState', () => {
  it('cycles off -> asc -> desc -> off on the same column', () => {
    const s1 = nextSortState(null, 'a')
    expect(s1).toEqual({ column: 'a', dir: 'asc' })
    const s2 = nextSortState(s1, 'a')
    expect(s2).toEqual({ column: 'a', dir: 'desc' })
    const s3 = nextSortState(s2, 'a')
    expect(s3).toBeNull()
  })

  it('switches immediately to asc when clicking a different column', () => {
    expect(nextSortState({ column: 'a', dir: 'desc' }, 'b')).toEqual({ column: 'b', dir: 'asc' })
  })
})

describe('formatCellText', () => {
  it('formats primitives, null, dates, and objects as plain text', () => {
    expect(formatCellText(null)).toBe('NULL')
    expect(formatCellText(undefined)).toBe('NULL')
    expect(formatCellText(42)).toBe('42')
    expect(formatCellText(false)).toBe('false')
    expect(formatCellText('<b>hi</b>')).toBe('<b>hi</b>')
    expect(formatCellText(new Date('2024-03-01T12:00:00.000Z'))).toBe('2024-03-01T12:00:00.000Z')
    expect(formatCellText({ a: 1 })).toBe('{"a":1}')
    expect(formatCellText([1, 2])).toBe('[1,2]')
  })
})

describe('filterAndSortRows', () => {
  it('sorts numbers by numeric value with nulls always last', () => {
    const rows = [
      { id: 1, n: 10 },
      { id: 2, n: null },
      { id: 3, n: -2 },
      { id: 4, n: 2 },
      { id: 5, n: -10 },
      { id: 6, n: 2.5 },
      { id: 7, n: undefined },
    ]
    const asc = filterAndSortRows(rows, ['id', 'n'], ['INTEGER', 'DOUBLE'], {}, { column: 'n', dir: 'asc' })
    expect(asc.map((r) => r.n)).toEqual([-10, -2, 2, 2.5, 10, null, undefined])

    const desc = filterAndSortRows(rows, ['id', 'n'], ['INTEGER', 'DOUBLE'], {}, { column: 'n', dir: 'desc' })
    expect(desc.map((r) => r.n)).toEqual([10, 2.5, 2, -2, -10, null, undefined])

    // Never mutates the original array
    expect(rows[0].n).toBe(10)
  })

  it('sorts numeric strings in numeric columns by numeric value', () => {
    const rows = [{ v: '100' }, { v: '20' }, { v: '-5.5' }, { v: '3' }]
    const asc = filterAndSortRows(rows, ['v'], ['DECIMAL(10,2)'], {}, { column: 'v', dir: 'asc' })
    expect(asc.map((r) => r.v)).toEqual(['-5.5', '3', '20', '100'])
  })

  it('sorts dates and timestamps by value across formats, with nulls last', () => {
    const rows = [
      { d: '2024-01-15T11:00:00Z' },
      { d: null },
      { d: '2024-01-15T12:00:00+02:00' }, // 10:00Z — earlier than 11:00Z
      { d: '2023-12-31T23:59:59Z' },
    ]
    const asc = filterAndSortRows(rows, ['d'], ['TIMESTAMP'], {}, { column: 'd', dir: 'asc' })
    expect(asc.map((r) => r.d)).toEqual([
      '2023-12-31T23:59:59Z',
      '2024-01-15T12:00:00+02:00',
      '2024-01-15T11:00:00Z',
      null,
    ])
    const desc = filterAndSortRows(rows, ['d'], ['TIMESTAMP'], {}, { column: 'd', dir: 'desc' })
    expect(desc.map((r) => r.d)).toEqual([
      '2024-01-15T11:00:00Z',
      '2024-01-15T12:00:00+02:00',
      '2023-12-31T23:59:59Z',
      null,
    ])
  })

  it('sorts human date strings, Date objects, Arrow numeric timestamps, and TIME values by value', () => {
    const human = [{ d: 'Jan 10, 2024' }, { d: 'Jan 2, 2024' }, { d: 'Feb 1, 2024' }]
    expect(filterAndSortRows(human, ['d'], ['DATE'], {}, { column: 'd', dir: 'asc' }).map((r) => r.d))
      .toEqual(['Jan 2, 2024', 'Jan 10, 2024', 'Feb 1, 2024'])

    const times = [{ t: '14:30:00' }, { t: '9:05:00' }, { t: '09:04:59' }]
    expect(filterAndSortRows(times, ['t'], ['TIME'], {}, { column: 't', dir: 'asc' }).map((r) => r.t))
      .toEqual(['09:04:59', '9:05:00', '14:30:00'])

    const arrowMs = [{ ts: 1700000000000 }, { ts: 900000000000 }, { ts: null }]
    expect(filterAndSortRows(arrowMs, ['ts'], ['Timestamp[us]'], {}, { column: 'ts', dir: 'asc' }).map((r) => r.ts))
      .toEqual([900000000000, 1700000000000, null])
  })

  it('sorts text alphabetically and keeps numeric strings lexicographical in VARCHAR columns', () => {
    const rows = [{ s: 'Banana' }, { s: 'apple' }, { s: null }, { s: 'cherry' }]
    expect(filterAndSortRows(rows, ['s'], ['VARCHAR'], {}, { column: 's', dir: 'asc' }).map((r) => r.s))
      .toEqual(['apple', 'Banana', 'cherry', null])

    const codes = [{ c: '100' }, { c: '20' }]
    expect(filterAndSortRows(codes, ['c'], ['VARCHAR'], {}, { column: 'c', dir: 'asc' }).map((r) => r.c))
      .toEqual(['100', '20'])
  })

  it('sorts booleans with nulls last', () => {
    const rows = [{ b: true }, { b: null }, { b: false }]
    expect(filterAndSortRows(rows, ['b'], ['BOOLEAN'], {}, { column: 'b', dir: 'asc' }).map((r) => r.b))
      .toEqual([false, true, null])
    expect(filterAndSortRows(rows, ['b'], ['BOOLEAN'], {}, { column: 'b', dir: 'desc' }).map((r) => r.b))
      .toEqual([true, false, null])
  })

  it('infers numeric and ISO date sort when columnTypes is omitted', () => {
    expect(compareCellValues(2, 10, undefined, 'asc')).toBeLessThan(0)
    expect(compareCellValues('2024-01-15T12:00:00+02:00', '2024-01-15T11:00:00Z', undefined, 'asc')).toBeLessThan(0)
  })

  it('filters case-insensitively per column with AND semantics and ignores unknown columns', () => {
    const rows = [
      { name: 'Alice', city: 'Paris', score: 10 },
      { name: 'Bob', city: 'Paris', score: 20 },
      { name: 'Alicia', city: 'Berlin', score: 30 },
      { name: null, city: 'Paris', score: 40 },
    ]
    const filtered = filterAndSortRows(
      rows,
      ['name', 'city', 'score'],
      ['VARCHAR', 'VARCHAR', 'INTEGER'],
      { name: 'ali', city: 'PAR', nonexistent: 'zzz' },
      null,
    )
    expect(filtered.map((r) => r.name)).toEqual(['Alice'])

    const nullsOnly = filterAndSortRows(rows, ['name', 'city', 'score'], undefined, { name: 'null' }, null)
    expect(nullsOnly.map((r) => r.score)).toEqual([40])
  })
})
