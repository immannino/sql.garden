import { describe, expect, it } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { documentOutline } from './documentOrder'
import { planMove, type OutlineTarget } from './outline'

const note = (id: string, x: number, y: number): CanvasNode =>
  ({ color: '#000', kind: 'markdown', id, name: id, x, y, w: 200, h: 100, content: '' })
const section = (id: string, x: number, y: number): CanvasNode =>
  ({ color: '#000', kind: 'section', id, name: id, x, y, w: 400, h: 300 })

// a, then section s holding b and c, then d.
const nodes = [note('d', 0, 900), section('s', 0, 200), note('c', 10, 360), note('a', 0, 0), note('b', 10, 220)]
const move = (dragId: string, target: OutlineTarget) => {
  const m = planMove(documentOutline(nodes), dragId, target)
  return m && { ids: m.nodes.map((n) => n.id).join(' '), joins: m.joins, leaves: m.leaves }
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
