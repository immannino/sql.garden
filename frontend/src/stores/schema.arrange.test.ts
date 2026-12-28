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

describe('group', () => {
  beforeEach(() => setActivePinia(createPinia()))

  const note = (store: ReturnType<typeof useSchemaStore>, id: string, x: number, y: number) =>
    store.addMarkdownNode({ id, name: id, x, y, w: 200, h: 100, content: '' })
  const held = (store: ReturnType<typeof useSchemaStore>, id: string) => sectionMembership(store.nodes).get(id)
  const boxOf = (store: ReturnType<typeof useSchemaStore>, id: string) => at(store, id) as { x: number; y: number; w: number; h: number }

  it('draws a section around cards that can stay where they are', () => {
    const store = useSchemaStore()
    note(store, 'a', 100, 100)
    note(store, 'b', 100, 240)
    note(store, 'c', 900, 100)
    const id = store.group(['a', 'b'])!
    expect(held(store, id)).toEqual(['a', 'b'])
    expect([at(store, 'a').y, at(store, 'b').y]).toEqual([100, 240])
    expect(at(store, id).name).toBe('Group')
    expect(ids(store)).toBe(`${id} a b c`)
  })

  it('gathers cards when a box round them would take in others', () => {
    const store = useSchemaStore()
    note(store, 'a', 0, 0)
    note(store, 'between', 0, 200)
    note(store, 'b', 0, 400)
    const id = store.group(['a', 'b'])!
    expect(held(store, id)).toEqual(['a', 'b'])
    expect(held(store, id)).not.toContain('between')
    expect([at(store, 'between').x, at(store, 'between').y]).toEqual([0, 200])
    expect(ids(store)).toBe(`${id} a b between`)
  })

  it('nests groups, growing the outer one, and ungroups one level', () => {
    const store = useSchemaStore()
    note(store, 'a', 100, 100)
    note(store, 'b', 100, 240)
    note(store, 'c', 100, 380)
    const outer = store.group(['a', 'b', 'c'])!
    const inner = store.group(['b', 'c'])!
    expect(held(store, outer)?.sort()).toEqual(['a', inner].sort())
    expect(held(store, inner)).toEqual(['b', 'c'])
    const o = boxOf(store, outer)
    const i = boxOf(store, inner)
    expect(i.x >= o.x && i.y >= o.y && i.x + i.w <= o.x + o.w && i.y + i.h <= o.y + o.h).toBe(true)
    expect(at(store, inner).name).toBe('Group 2')

    store.ungroup([inner])
    expect(held(store, outer)?.sort()).toEqual(['a', 'b', 'c'])
  })

  it('moves a whole section into another on the canvas, and is one undo step', () => {
    const store = useSchemaStore()
    note(store, 'a', 0, 0)
    note(store, 'b', 1000, 0)
    const first = store.group(['a'])!
    const second = `${first}-2`
    store.addSection({ id: second, name: 'other', x: 940, y: -60, w: 400, h: 200 })
    const before = [at(store, 'a').x, at(store, 'a').y]
    store.arrange(first, { id: second, place: 'into' })
    expect(held(store, second)).toContain(first)
    expect(held(store, first)).toEqual(['a'])
    store.undo()
    expect([at(store, 'a').x, at(store, 'a').y]).toEqual(before)
  })
})

describe('a section growing', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('pushes the cards below it out of the way instead of taking them in', () => {
    const store = useSchemaStore()
    const note = (id: string, y: number) => store.addMarkdownNode({ id, name: id, x: 60, y, w: 300, h: 120, content: '' })
    store.addSection({ id: 's', name: 'S', x: 40, y: 200, w: 500, h: 200 })
    note('in', 250)
    note('below', 440)
    note('further', 580)
    note('moved', 2000)
    store.arrange('moved', { id: 'in', place: 'after' })
    expect(sectionMembership(store.nodes).get('s')).toEqual(['in', 'moved'])
    const s = at(store, 's') as { y: number; h: number }
    expect(at(store, 'below').y).toBeGreaterThan(s.y + s.h)
    expect(at(store, 'further').y).toBeGreaterThan(at(store, 'below').y + 120)
  })
})
