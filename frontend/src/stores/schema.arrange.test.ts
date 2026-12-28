import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useSchemaStore } from './schema'
import { sectionMembership } from '../lib/sectionGrow'

function setup() {
  const store = useSchemaStore()
  store.addSection({ id: 's', name: 's', x: 0, y: 200, w: 400, h: 200 })
  store.addMarkdownNode({ id: 'a', name: 'a', x: 0, y: 0, w: 200, h: 100, content: '' })
  store.addMarkdownNode({ id: 'b', name: 'b', x: 20, y: 250, w: 200, h: 100, content: '' })
  return store
}
const ids = (store: ReturnType<typeof useSchemaStore>) => store.nodes.map((n) => n.id).join(' ')
const at = (store: ReturnType<typeof useSchemaStore>, id: string) => store.nodes.find((n) => n.id === id)!

describe('arrange', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('fixes the order on the first move and leaves positions alone', () => {
    const store = setup()
    expect(store.manualOrder).toBe(false)
    store.arrange('a', { id: null, place: 'after' })
    expect(store.manualOrder).toBe(true)
    expect(ids(store)).toBe('s b a')
    expect([at(store, 'a').x, at(store, 'a').y]).toEqual([0, 0])
  })

  it('stays following the layout when a drop changes nothing', () => {
    const store = setup()
    store.arrange('a', { id: 's', place: 'before' })
    expect(store.manualOrder).toBe(false)
  })

  it('moves a card into the section on the canvas, growing it to fit', () => {
    const store = setup()
    store.arrange('a', { id: 'b', place: 'after' })
    expect(sectionMembership(store.nodes).get('s')).toEqual(['b', 'a'])
    const s = at(store, 's') as { y: number; h: number }
    expect(at(store, 'a').y).toBeGreaterThanOrEqual(350)
    expect(s.y + s.h).toBeGreaterThanOrEqual(at(store, 'a').y + 100)
  })

  it('moves a card out of the section on the canvas', () => {
    const store = setup()
    store.arrange('b', { id: 'a', place: 'before' })
    expect(sectionMembership(store.nodes).get('s')).toBeUndefined()
    expect(ids(store)).toBe('b a s')
  })

  it('undoes back to following the layout, and redoes', () => {
    const store = setup()
    const before = ids(store)
    store.arrange('a', { id: null, place: 'after' })
    store.undo()
    expect([store.manualOrder, ids(store)]).toEqual([false, before])
    store.redo()
    expect([store.manualOrder, ids(store)]).toEqual([true, 's b a'])
  })

  it('adds a new section at the end of an arranged canvas', () => {
    const store = setup()
    store.arrange('a', { id: null, place: 'after' })
    store.addSection({ id: 's2', name: 's2', x: 0, y: 900, w: 400, h: 200 })
    expect(ids(store)).toBe('s b a s2')
  })
})
