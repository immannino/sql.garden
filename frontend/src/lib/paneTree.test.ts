import { describe, expect, it } from 'vitest'
import { close, isTree, layout, neighbor, pane, setRatio, setView, split, restore, spotOf, type Tree } from './paneTree'

// schema | query over chart
const three = (): Tree =>
  split(split(pane('s', 'schema'), 's', 'row', pane('q', 'query'), '1'), 'q', 'column', pane('c', 'chart'), '2')

describe('paneTree', () => {
  it('tiles panes without gaps', () => {
    const { panes, dividers } = layout(three())
    expect(panes.map((p) => [p.id, p.x, p.y, p.w, p.h])).toEqual([
      ['s', 0, 0, 0.5, 1], ['q', 0.5, 0, 0.5, 0.5], ['c', 0.5, 0.5, 0.5, 0.5],
    ])
    expect(dividers).toHaveLength(2)
  })

  it('gives a closed pane’s space to its neighbour, and keeps the last pane', () => {
    expect(layout(close(three(), 'q')).panes.map((p) => [p.id, p.h])).toEqual([['s', 1], ['c', 1]])
    const one = pane('s', 'schema')
    expect(close(one, 's')).toEqual(one)
  })

  it('moves focus by position', () => {
    const { panes } = layout(three())
    expect(neighbor(panes, 's', 'right')).toBe('q')
    expect(neighbor(panes, 'q', 'down')).toBe('c')
    expect(neighbor(panes, 'c', 'left')).toBe('s')
    expect(neighbor(panes, 's', 'left')).toBeNull()
  })

  it('swaps a view and limits how far a divider goes', () => {
    expect(layout(setView(three(), 'c', 'query')).panes[2].view).toBe('query')
    expect(layout(setRatio(three(), '1', 0.99)).panes[0].w).toBeCloseTo(0.9)
  })

  it('rejects a damaged saved layout', () => {
    expect(isTree(JSON.parse(JSON.stringify(three())))).toBe(true)
    expect(isTree({ kind: 'split', id: 'x', dir: 'row', ratio: 0.5, a: pane('a', 'query') })).toBe(false)
    expect(isTree({ kind: 'pane', id: 'a', view: 'nope' })).toBe(false)
  })
})

describe('reopening a pane', () => {
  const tree = split(split(pane('a', 'query'), 'a', 'row', pane('b', 'schema'), 's1'), 'b', 'column', pane('c', 'chart'), 's2')

  it('goes back where it was', () => {
    for (const id of ['a', 'b', 'c']) expect(restore(close(tree, id), spotOf(tree, id)!)).toEqual(tree)
  })

  it('says when that place is gone', () => {
    expect(restore(pane('a', 'query'), spotOf(tree, 'c')!)).toBeNull()
  })
})
