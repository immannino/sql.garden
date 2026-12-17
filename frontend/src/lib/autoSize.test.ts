import { describe, it, expect } from 'vitest'
import type { CanvasNode, QueryNode, MarkdownNode } from '../stores/schema'
import {
  isAutoSized, fitQuerySql, fitQueryResults, clampToFreeSpace, pushNeighbors, chromeHeight, resolveOverlaps, fitTableChart,
  FIT_GAP, QUERY_MIN_W, QUERY_MAX_W, QUERY_MIN_H,
} from './autoSize'
import { getNodeCanvasBounds } from './canvasGeometry'

const q = (id: string, x: number, y: number, extra: Partial<QueryNode> = {}): QueryNode =>
  ({ kind: 'query', id, name: id, x, y, sql: 'SELECT 1', color: '#000', ...extra })
const md = (id: string, x: number, y: number, extra: Partial<MarkdownNode> = {}): MarkdownNode =>
  ({ kind: 'markdown', id, name: id, x, y, content: '# hi', color: '#000', ...extra })

const rows = (n: number, cols: Record<string, unknown>) => Array.from({ length: n }, () => ({ ...cols }))

describe('isAutoSized', () => {
  it('is auto until sized explicitly', () => {
    expect(isAutoSized(q('a', 0, 0))).toBe(true)
    expect(isAutoSized(q('a', 0, 0, { w: 500, h: 200 }))).toBe(false)          // manual / legacy size
    expect(isAutoSized(q('a', 0, 0, { w: 500, h: 200, autoSize: true }))).toBe(true)
    expect(isAutoSized(q('a', 0, 0, { viewMode: 'collapsed' }))).toBe(false)
  })
})

describe('content estimates', () => {
  it('fits SQL: short stays at the minimum, long lines widen, many lines grow and cap', () => {
    expect(fitQuerySql({ sql: 'SELECT 1' })).toEqual({ w: QUERY_MIN_W, h: QUERY_MIN_H })
    const wide = fitQuerySql({ sql: 'SELECT ' + 'x, '.repeat(40) + 'y FROM t' })
    expect(wide.w).toBeGreaterThan(QUERY_MIN_W)
    expect(wide.w).toBeLessThanOrEqual(720)
    const tall = fitQuerySql({ sql: Array(10).fill('SELECT 1').join('\n') })
    expect(tall.h).toBeGreaterThan(QUERY_MIN_H)
    expect(fitQuerySql({ sql: Array(100).fill('x').join('\n') }).h).toBe(fitQuerySql({ sql: Array(16).fill('x').join('\n') }).h)
  })

  it('fits results: width follows columns (capped), height shows up to 12 rows', () => {
    const narrow = fitQueryResults({ columns: ['a'], rows: rows(2, { a: 1 }) })
    expect(narrow.w).toBe(QUERY_MIN_W)
    const many = Array.from({ length: 12 }, (_, i) => `column_${i}`)
    const wide = fitQueryResults({ columns: many, rows: rows(3, Object.fromEntries(many.map((c) => [c, 'some value']))) })
    expect(wide.w).toBeGreaterThan(QUERY_MIN_W)
    expect(fitQueryResults({ columns: Array.from({ length: 40 }, (_, i) => `c${i}`), rows: [] }).w).toBe(QUERY_MAX_W)
    const h12 = fitQueryResults({ columns: ['a'], rows: rows(12, { a: 1 }) }).h
    expect(fitQueryResults({ columns: ['a'], rows: rows(500, { a: 1 }) }).h).toBe(h12)
    expect(fitQueryResults({ columns: ['a'], rows: rows(3, { a: 1 }) }).h).toBeLessThan(h12)
  })
})

describe('clampToFreeSpace (option B)', () => {
  it('grows freely on an empty canvas', () => {
    const a = q('a', 0, 0)
    expect(clampToFreeSpace(a, { w: 800, h: 300 }, [a])).toEqual({ w: 800, h: 300 })
  })

  it('stops short of a neighbour to the right and below', () => {
    const a = q('a', 0, 0)
    const right = md('r', 500, 0)
    const below = md('b', 0, 400)
    const fit = clampToFreeSpace(a, { w: 900, h: 600 }, [a, right, below])
    expect(fit.w).toBe(500 - FIT_GAP)
    const b = getNodeCanvasBounds({ ...a, ...fit })
    expect(b.y + b.h).toBe(400 - FIT_GAP)
  })

  it('never shrinks, even when already crowded', () => {
    const a = q('a', 0, 0, { w: 400, h: 100, autoSize: true })
    const touching = md('r', 400, 0)
    expect(clampToFreeSpace(a, { w: 900, h: 100 }, [a, touching])).toEqual({ w: 400, h: 100 })
  })

  it('stops short of a section it is not in', () => {
    const a = q('a', 0, 0)
    const other: CanvasNode = { kind: 'section', id: 's2', name: 's2', x: 600, y: -50, w: 400, h: 400, color: '#000' }
    expect(clampToFreeSpace(a, { w: 900, h: 200 }, [a, other]).w).toBe(600 - FIT_GAP)
  })

  it('ignores its own section and nodes that already overlap', () => {
    const a = q('a', 100, 100)
    const section: CanvasNode = { kind: 'section', id: 's', name: 's', x: 0, y: 0, w: 600, h: 600, color: '#000' }
    const overlapping = md('o', 200, 120)
    expect(clampToFreeSpace(a, { w: 700, h: 200 }, [section, a, overlapping]).w).toBe(700)
  })
})

describe('pushNeighbors (explicit fit)', () => {
  it('moves the node to the right just enough, and anything it then runs into', () => {
    const a = q('a', 0, 0)                     // 360 wide
    const b = md('b', 400, 0)                  // directly right
    const c = md('c', 740, 0)                  // right of b
    const far = md('far', 400, 2000)           // not in the band: stays
    const moves = pushNeighbors(a, { w: 700, h: QUERY_MIN_H }, [a, b, c, far])
    expect(moves.get('b')!.x).toBe(700 + FIT_GAP)
    expect(moves.get('c')!.x).toBeGreaterThan(moves.get('b')!.x)
    expect(moves.has('far')).toBe(false)
  })

  it('moves nodes below down by the growth', () => {
    const a = q('a', 0, 0)
    const below = md('b', 0, 300)
    const newH = 300
    const moves = pushNeighbors(a, { w: QUERY_MIN_W, h: newH }, [a, below])
    const bottom = getNodeCanvasBounds({ ...a, h: newH }).y + newH + chromeHeight(a)
    expect(moves.get('b')!.y).toBe(bottom + FIT_GAP)
  })

  it('only moves nodes in scope', () => {
    const a = q('a', 0, 0)
    const b = md('b', 380, 0)
    expect(pushNeighbors(a, { w: 800, h: 84 }, [a, b], new Set(['a'])).size).toBe(0)
  })

  it('does nothing when the new size already fits', () => {
    const a = q('a', 0, 0)
    const b = md('b', 600, 0)
    expect(pushNeighbors(a, { w: 400, h: 84 }, [a, b]).size).toBe(0)
  })
})

describe('resolveOverlaps (fresh loads)', () => {
  it('moves later overlapping nodes below earlier ones, only within scope', () => {
    const intro = md('intro', 0, 0)                 // 300 × 234 bounds
    const table = md('t', 0, 160)                   // overlaps intro
    const mine = md('mine', 10, 170)                // not in scope: never moves
    const moves = resolveOverlaps([intro, table, mine], new Set(['intro', 't']))
    const ib = getNodeCanvasBounds(intro)
    expect(moves.get('t')!.y).toBeGreaterThanOrEqual(ib.y + ib.h)
    expect(moves.has('intro')).toBe(false)
    expect(moves.has('mine')).toBe(false)
  })
})

describe('fitTableChart', () => {
  const id = (c: string) => c
  const str = (v: unknown) => (v == null ? '—' : String(v))
  it('fits the displayed columns and up to 12 rows', () => {
    const cols = ['driver', 'team', 'points']
    const small = fitTableChart(cols, rows(3, { driver: 'Max Verstappen', team: 'Red Bull Racing', points: 553 }), id, str)
    const big = fitTableChart(cols, rows(50, { driver: 'Max Verstappen', team: 'Red Bull Racing', points: 553 }), id, str)
    expect(small.w).toBeGreaterThanOrEqual(340)
    expect(big.h).toBeGreaterThan(small.h)
    expect(fitTableChart(cols, rows(500, { driver: 'x' }), id, str).h).toBe(big.h)
  })
  it('uses labels and formatted values, not raw ones', () => {
    const r = rows(2, { v: 1 })
    const raw = fitTableChart(['v'], r, id, str).w
    const wide = fitTableChart(Array(8).fill(0).map((_, i) => `c${i}`), rows(2, {}), (c) => `A very long label ${c}`, () => '$1,234,567.89')
    expect(wide.w).toBeGreaterThan(raw)
    expect(wide.w).toBeLessThanOrEqual(960)
  })
})
