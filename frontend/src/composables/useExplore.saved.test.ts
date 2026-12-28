// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import { exploreCode } from '../lib/exploreCode'
import { paneState, useExplore } from './useExplore'

const explore = useExplore()
const names = () => explore.tabs.value.map((t) => t.name)
const tab = (id: string, name: string, sql: string) => ({
  id, name, dashboard: true,
  tree: { kind: 'pane', id: `${id}-q`, view: 'query' },
  panes: { [`${id}-q`]: { sql } },
})
const old = JSON.stringify({ tabs: [{ id: 'mine', name: 'Mine', dashboard: false, tree: { kind: 'pane', id: 'p', view: 'query' } }], states: { p: { sql: 'SELECT 9' } } })
let n = 0
const fresh = () => explore.load(`ws-${++n}`)

describe('saved Explore tabs', () => {
  beforeEach(() => { localStorage.clear(); fresh() })

  it('saves nothing for a tab nobody has touched', () => {
    paneState('chart-1').chart = { kind: 'chart', chartType: 'barY', sql: '', xColumn: '', yColumn: '' } as never
    expect(explore.snapshot()).toEqual([])
    paneState('query-1').sql = 'SELECT 1'
    expect(explore.snapshot()).toHaveLength(1)
  })

  it('leaves out the starting tab while it is untouched, whatever else there is', () => {
    explore.addCardTab('Sales', [['c']])
    expect(explore.snapshot().map((t) => t.name)).toEqual(['Sales'])
  })

  it('round-trips tabs and what their panes hold', () => {
    explore.restoreTabs([tab('a', 'Sales', 'SELECT 1'), { id: 'bad', name: 'x', tree: 'nonsense' }])
    expect(names()).toEqual(['Sales'])
    expect(paneState('a-q').sql).toBe('SELECT 1')
    expect(explore.snapshot()).toEqual([tab('a', 'Sales', 'SELECT 1')])
  })

  it('drops tabs that have gone from the folder', () => {
    explore.restoreTabs([tab('a', 'Sales', 'SELECT 1')])
    explore.restoreTabs([])
    expect(names()).toEqual(['Explore'])
  })

  it('takes over the layout this machine kept, until tabs are saved', () => {
    localStorage.setItem('explore:v1:legacy', old)
    explore.load('legacy')
    expect(names()).toEqual(['Mine'])
    expect(explore.takeAdopted()).toBe(true)

    fresh()
    explore.load('legacy') // nothing was saved, so it's still the only copy
    expect(names()).toEqual(['Mine'])

    explore.restoreTabs(explore.snapshot())
    explore.restoreTabs([]) // removed afterwards: the old layout stays gone
    expect(names()).toEqual(['Explore'])
  })

  it('lists the SQL a tab holds for review', () => {
    expect(exploreCode([tab('a', 'Sales', 'SELECT 1')])).toEqual([
      { kind: 'query', id: 'a-q', name: 'Sales (Explore)', sql: 'SELECT 1', file: 'explore', connection: undefined },
    ])
    expect(exploreCode(null)).toEqual([])
  })
})
