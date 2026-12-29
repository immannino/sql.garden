import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { bundleViews } from '../lib/bundle'
import { useSchemaStore } from './schema'

describe('views from a bundle', () => {
  beforeEach(() => setActivePinia(createPinia()))

  const file = JSON.stringify({ version: 1, nodes: [], views: [
    { id: 'v1', name: 'Report', cards: ['a', 'gone', 'b'], beside: ['b'], widths: { b: 6, gone: 6 }, show: { a: 'sql' } },
    { id: 'v2', name: 'Empty', cards: ['gone'] },
    { id: 'bad', cards: 'all' },
  ] })

  it('arrive under the new card ids, without cards that did not', () => {
    const store = useSchemaStore()
    store.createView('Report', [])
    store.importViews(bundleViews(file), { a: 'a2', b: 'b2' })
    expect(store.views.map((v) => v.name)).toEqual(['Report', 'Report 2'])
    expect(store.views[1]).toMatchObject({ cards: ['a2', 'b2'], beside: ['b2'], widths: { b2: 6 }, show: { a2: 'sql' } })
    expect(store.views[1].id).not.toBe('v1')
  })

  it('are undone together with their cards, in one step', async () => {
    const store = useSchemaStore()
    await store.asOneStep(async () => {
      store.addMarkdownNode({ id: 'a2', name: 'a', x: 0, y: 0, w: 200, h: 100, content: '' })
      await Promise.resolve()
      store.addMarkdownNode({ id: 'b2', name: 'b', x: 0, y: 0, w: 200, h: 100, content: '' })
      store.importViews(bundleViews(file), { a: 'a2', b: 'b2' })
    })
    store.undo()
    expect(store.nodes).toEqual([])
    expect(store.views).toEqual([])
  })

  it('are absent from a file without any', () => {
    expect(bundleViews('{"version":1,"nodes":[]}')).toEqual([])
  })
})
