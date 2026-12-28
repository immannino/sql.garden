// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { paneState, useExplore } from './useExplore'

describe('addCardTab', () => {
  const explore = useExplore()
  const named = (name: string) => explore.tabs.value.filter((t) => t.name === name)

  it('adds a tab, and replaces it when called again', () => {
    explore.addCardTab('Sales', [['a', 'b'], ['c']], true)
    const first = named('Sales')[0]
    expect(first.dashboard).toBe(true)
    expect(explore.activeId.value).toBe(first.id)

    explore.addCardTab('Sales', [['c']])
    expect(named('Sales')).toHaveLength(1)
    expect(named('Sales')[0].id).toBe(first.id)
    const tree = named('Sales')[0].tree
    expect(tree.kind === 'pane' && paneState(tree.id).nodeId).toBe('c')
  })

  it('keeps a tab that holds more than cards', () => {
    explore.addCardTab('Explore', [['a']])
    expect(named('Explore')).toHaveLength(1)
    expect(named('Explore 2')).toHaveLength(1)
  })
})
