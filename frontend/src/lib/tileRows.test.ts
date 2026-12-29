import { describe, expect, it } from 'vitest'
import { besideOf, placeBeside, resizeInRow, rowsOf, sideOf } from './tileRows'

const rows = (ids: string[], beside: string[], alone: string[] = []) =>
  rowsOf(ids, (id) => beside.includes(id), (id) => (alone.includes(id) ? null : ''))

describe('rows of a view', () => {
  it('joins a card to the row before it, up to four, never a heading', () => {
    expect(rows(['a', 'b', 'c'], ['b'])).toEqual([['a', 'b'], ['c']])
    expect(rows(['a', 'b', 'c', 'd', 'e'], ['b', 'c', 'd', 'e'])).toEqual([['a', 'b', 'c', 'd'], ['e']])
    expect(rows(['head', 'a'], ['a'], ['head'])).toEqual([['head'], ['a']])
  })

  it('shares a row out when a card is dropped beside another', () => {
    const out = placeBeside([['a'], ['b'], ['c']], {}, 'c', 'a', 'right')!
    expect(out.rows).toEqual([['a', 'c'], ['b']])
    expect(out.widths).toEqual({ a: 6, c: 6 })
    expect(besideOf(out.rows)).toEqual(['c'])
  })

  it('gives widths back when a card leaves a row', () => {
    const out = placeBeside([['a', 'b'], ['c']], { a: 8, b: 4 }, 'b', 'c', 'below')!
    expect(out.rows).toEqual([['a'], ['c'], ['b']])
    expect(out.widths).toEqual({})
  })

  it('refuses a fifth card in a row', () => {
    expect(placeBeside([['a', 'b', 'c', 'd'], ['e']], {}, 'e', 'a', 'left')).toBeNull()
  })

  it('trades width with the neighbour, leaving each at least a quarter', () => {
    expect(resizeInRow([6, 6], 0, 8.2)).toEqual([8, 4])
    expect(resizeInRow([6, 6], 0, 12)).toEqual([9, 3])
    expect(resizeInRow([6], 0, 1)).toEqual([3])
    expect(resizeInRow([4, 4], 1, 12)).toEqual([4, 8])
  })

  it('reads the edges of a tile as left and right', () => {
    const rect = { left: 0, top: 0, width: 100, height: 100 } as DOMRect
    expect([sideOf(rect, 5, 50), sideOf(rect, 95, 50), sideOf(rect, 50, 10), sideOf(rect, 50, 90)]).toEqual(['left', 'right', 'above', 'below'])
  })
})
