import { describe, expect, it } from 'vitest'
import { addPane, fromRows, toExploreLayouts } from './exploreLayout'
import { layout, pane, split } from './paneTree'

let n = 0
const newId = (p: string) => `${p}-${++n}`

describe('explore layouts', () => {
  it('lays rows of cards out evenly', () => {
    const built = fromRows([['a', 'b', 'c'], ['d']], newId)!
    const panes = layout(built.tree).panes
    expect(panes.map((p) => built.cards[p.id])).toEqual(['a', 'b', 'c', 'd'])
    expect(panes.map((p) => [Math.round(p.w * 100), Math.round(p.h * 100)])).toEqual([[33, 50], [33, 50], [33, 50], [100, 50]])
    expect(fromRows([[]], newId)).toBeUndefined()
  })

  it('adds a card by splitting the largest pane', () => {
    const tree = addPane(addPane(pane('x', 'query'), 'y', newId), 'z', newId)
    expect(layout(tree).panes.map((p) => p.id)).toEqual(['x', 'z', 'y'])
  })

  it('exports card panes back into rows and drops non-card panes', () => {
    const built = fromRows([['q1', 'c1'], ['q2']], newId)!
    const withSchema = split(built.tree, Object.keys(built.cards)[0], 'row', pane('schema-1', 'schema'), newId('split'))
    const layouts = toExploreLayouts(
      [
        { name: 'Dashboard', tree: withSchema, dashboard: true },
        { name: 'Scratch', tree: pane('q-scratch', 'query'), dashboard: false },
      ],
      (id) => built.cards[id],
    )
    expect(layouts).toEqual([
      { name: 'Dashboard', dashboard: true, rows: [['q1', 'c1'], ['q2']] },
    ])
  })
})
