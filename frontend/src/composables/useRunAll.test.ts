import { describe, it, expect } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { runAll, runnableIds, isStale, takeStale } from './useRunAll'

const base = { name: 'n', x: 0, y: 0, color: '#000' }
const nodes = [
  { ...base, kind: 'query', id: 'q', sql: 'SELECT 1' },
  { ...base, kind: 'query', id: 'q_empty', sql: '  ' },
  { ...base, kind: 'data', id: 'd', columns: [], rowCount: 0 },
  { ...base, kind: 'chart', id: 'c_query', sourceId: 'q', sql: '', chartType: 'barY', xColumn: 'a', yColumn: 'b' },
  { ...base, kind: 'chart', id: 'c_data', sourceId: 'd', sql: '', chartType: 'barY', xColumn: 'a', yColumn: 'b' },
  { ...base, kind: 'chart', id: 'c_inline', sourceId: null, sql: 'SELECT 2', chartType: 'barY', xColumn: 'a', yColumn: 'b' },
  { ...base, kind: 'test', id: 't', sql: 'SELECT 3', assertionMode: 'no_rows', interval: 0, history: [] },
  { ...base, kind: 'ingest', id: 'i', mode: 'generator', sql: 'SELECT now()', targetTable: 'x', interval: 0 },
  { ...base, kind: 'markdown', id: 'm', content: '' },
] as unknown as CanvasNode[]

describe('Run All', () => {
  it('reruns queries, inline and data-backed charts, and tests, never ingest', () => {
    expect(runnableIds(nodes)).toEqual(['q', 'c_data', 'c_inline', 't'])
  })

  it('marks nodes stale until each card takes its mark', () => {
    expect(runAll(nodes)).toBe(4)
    expect(isStale('q')).toBe(true)
    expect(takeStale('q')).toBe(true)
    expect(takeStale('q')).toBe(false)
    expect(isStale('i')).toBe(false)
    for (const id of ['c_data', 'c_inline', 't']) takeStale(id)
  })
})
