// @vitest-environment happy-dom
import { nextTick } from 'vue'
import { describe, expect, it } from 'vitest'
import { layout } from '../lib/paneTree'
import { paneState, useExplore } from './useExplore'

const explore = useExplore()
const cards = () => layout(explore.tree.value).panes.filter((p) => p.view === 'node').map((p) => paneState(p.id).nodeId)
const dash = { name: 'Dashboard', dashboard: true, rows: [['a', 'b']] }

describe("a template's Explore tabs", () => {
  it('open in a workspace with no layout of its own, and only there', async () => {
    explore.offer([dash]) // the canvas can load before the layout
    explore.load('/templates/one')
    expect(explore.tabs.value.map((t) => t.name)).toEqual(['Dashboard', 'Explore'])
    expect(explore.dashboard.value).toBe(true)
    expect(cards()).toEqual(['a', 'b'])
    await nextTick()
    const saved = JSON.parse(JSON.stringify(explore.snapshot()))

    explore.load('/templates/two')
    explore.load('/templates/one')
    explore.restoreTabs(saved) // saved now, so not offered again
    explore.offer([dash])
    expect(explore.tabs.value.map((t) => t.name)).toEqual(['Dashboard']) // the untouched tab isn't saved
    explore.load('/templates/three')
    expect(explore.tabs.value.map((t) => t.name)).toEqual(['Explore'])
  })

  it('takes cards from the canvas, into the tab or a new one', () => {
    explore.load('/cards')
    explore.showCards(['a'])
    expect(cards()).toEqual(['a'])
    explore.showCards(['b', 'c', 'd'], true)
    expect(explore.tabs.value).toHaveLength(2)
    expect(cards()).toEqual(['b', 'c', 'd'])
  })
})
