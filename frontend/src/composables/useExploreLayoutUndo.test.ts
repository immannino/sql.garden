// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { newId, useExplore } from './useExplore'
import { layout, pane, split, type Tree } from '../lib/paneTree'

const paneIds = (t: Tree) => layout(t).panes.map((p) => p.id)

describe('undoing an Explore split', () => {
  it('takes the pane away and puts it back', () => {
    const ex = useExplore()
    const before = paneIds(ex.tree.value)
    const step = ex.layoutStep(() => {
      ex.tree.value = split(ex.tree.value, before[0], 'row', pane(newId('query'), 'query'), newId('split'))
    })!
    expect(paneIds(ex.tree.value)).toHaveLength(before.length + 1)
    step.undo()
    expect(paneIds(ex.tree.value)).toEqual(before)
    step.redo()
    expect(paneIds(ex.tree.value)).toHaveLength(before.length + 1)
    expect(ex.layoutStep(() => {})).toBeUndefined()
  })
})
