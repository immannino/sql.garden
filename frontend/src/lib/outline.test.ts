import { describe, expect, it } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { planGroup, planMove, type OutlineTarget } from './outline'
import { documentOutline } from './documentOrder'
import { outlineTree } from './report'

const note = (id: string, x: number, y: number): CanvasNode =>
  ({ color: '#000', kind: 'markdown', id, name: id, x, y, w: 200, h: 100, content: '' })
const section = (id: string, x: number, y: number): CanvasNode =>
  ({ color: '#000', kind: 'section', id, name: id, x, y, w: 400, h: 300 })

// a, then section s holding b and c, then d.
const nodes = [note('d', 0, 900), section('s', 0, 200), note('c', 10, 360), note('a', 0, 0), note('b', 10, 220)]
const move = (dragId: string, target: OutlineTarget) => {
  const m = planMove(outlineTree(nodes), [dragId], target)
  if (!m) return null
  const to = m.moved.find((x) => x.id === dragId)
  return { ids: m.nodes.map((n) => n.id).join(' '), joins: to?.to ?? null, leaves: !!to && to.to === null }
}

describe('planMove', () => {
  it('reorders loose cards without touching sections', () => {
    expect(move('d', { id: 'a', place: 'before' })).toEqual({ ids: 'd a s b c', joins: null, leaves: false })
  })

  it('reorders cards within a section', () => {
    expect(move('c', { id: 'b', place: 'before' })).toEqual({ ids: 'a s c b d', joins: null, leaves: false })
  })

  it('moves a section with its cards, also when dropped on a card of another', () => {
    expect(move('s', { id: 'a', place: 'before' })?.ids).toBe('s b c a d')
    expect(move('s', { id: 'd', place: 'after' })?.ids).toBe('a d s b c')
  })

  it('refuses to drop a section on itself or its own card', () => {
    expect(move('s', { id: 's', place: 'after' })).toBeNull()
    expect(move('s', { id: 'b', place: 'after' })).toBeNull()
  })

  it('says when a card joins a section', () => {
    expect(move('d', { id: 's', place: 'into' })).toEqual({ ids: 'a s d b c', joins: 's', leaves: false })
    expect(move('a', { id: 'c', place: 'after' })).toEqual({ ids: 's b c a d', joins: 's', leaves: false })
  })

  it('says when a card leaves its section, even if the order stays', () => {
    expect(move('c', { id: 'd', place: 'before' })).toEqual({ ids: 'a s b c d', joins: null, leaves: true })
    expect(move('b', { id: null, place: 'after' })).toEqual({ ids: 'a s c d b', joins: null, leaves: true })
  })

  it('is nothing when nothing would change', () => {
    expect(move('a', { id: 's', place: 'before' })).toBeNull()
    expect(move('b', { id: 'c', place: 'before' })).toBeNull()
  })
})

describe('documentOutline with a sidebar order', () => {
  const ids = (list: CanvasNode[], manual: boolean) =>
    documentOutline(list, manual).flatMap((b) => [...(b.section ? [b.section.id] : []), ...b.nodes.map((n) => n.id)]).join(' ')

  it('follows the array instead of positions', () => {
    const list = [note('low', 0, 900), note('high', 0, 0)]
    expect(ids(list, false)).toBe('high low')
    expect(ids(list, true)).toBe('low high')
  })

  it('puts a section where the first of it or its cards is', () => {
    expect(ids(nodes, true)).toBe('d s c b a')
  })
})

describe('sections inside sections', () => {
  const box = (id: string, x: number, y: number, w: number, h: number): CanvasNode =>
    ({ color: '#000', kind: 'section', id, name: id, x, y, w, h })
  const nested = [box('outer', 0, 0, 600, 600), box('inner', 20, 200, 300, 200), note('top', 20, 40), note('deep', 30, 250)]
  const show = (items: ReturnType<typeof outlineTree>): string =>
    items.map((i) => i.node.id + (i.children.length ? `(${show(i.children)})` : '')).join(' ')

  it('nests by what lies inside what', () => {
    expect(show(outlineTree(nested))).toBe('outer(top inner(deep))')
    expect(documentOutline(nested).map((b) => [b.section?.id ?? null, b.depth, b.nodes.map((n) => n.id).join()]))
      .toEqual([['outer', 0, 'top'], ['inner', 1, 'deep']])
  })

  it('returns to the outer heading\'s depth after an inner one', () => {
    const after = [...nested, note('tail', 20, 450)]
    expect(documentOutline(after).map((b) => [b.section?.id ?? null, b.depth, b.nodes.map((n) => n.id).join()]))
      .toEqual([['outer', 0, 'top'], ['inner', 1, 'deep'], [null, 1, 'tail']])
  })

  it('moves a section into another, but not into itself', () => {
    expect(planMove(outlineTree(nested), ['outer'], { id: 'inner', place: 'into' })).toBeNull()
    expect(planMove(outlineTree(nested), ['inner'], { id: 'outer', place: 'before' })?.moved).toEqual([{ id: 'inner', to: null }])
  })

  it('moves several at once, in the order they were in', () => {
    const m = planMove(outlineTree(nested), ['deep', 'top'], { id: 'outer', place: 'before' })
    expect(m?.nodes.map((n) => n.id)).toEqual(['top', 'deep', 'outer', 'inner'])
  })

  it('groups where the topmost chosen row is', () => {
    const made = box('g', 0, 0, 0, 0) as Extract<CanvasNode, { kind: 'section' }>
    const plan = planGroup(outlineTree(nested), ['deep', 'top'], made)
    expect(plan?.parent?.id).toBe('outer')
    expect(plan?.nodes.map((n) => n.id)).toEqual(['outer', 'g', 'top', 'deep', 'inner'])
  })
})
