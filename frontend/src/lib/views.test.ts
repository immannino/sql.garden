import { describe, expect, it } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { addInOrder, cleanViews, moveInView, reportCards, viewCards } from './views'

const note = (id: string, y: number, extra = {}) => ({ kind: 'markdown', id, name: id, x: 60, y, w: 200, h: 80, color: '', content: '', ...extra }) as CanvasNode
const section = { kind: 'section', id: 's', name: 's', x: 40, y: 180, w: 400, h: 300, color: '' } as CanvasNode
const nodes = [note('a', 0), section, note('b', 220), note('c', 320), note('d', 600, { hideInDocument: true, docDisplay: 'sql' })]
const view = { id: 'v', name: 'V', cards: ['a', 's', 'b', 'c', 'd', 'gone'] }

describe('views', () => {
  it('shows its cards in its own order, skipping deleted ones', () => {
    expect(viewCards(nodes, { ...view, cards: ['d', 'gone', 'a'] }).map((n) => n.id)).toEqual(['d', 'a'])
  })

  it('moves a section with what is in it', () => {
    expect(moveInView(nodes, view, ['s'], { id: 'a', place: 'before' })).toEqual(['s', 'b', 'c', 'a', 'd'])
    expect(moveInView(nodes, view, ['d'], { id: 's', place: 'before' })).toEqual(['a', 'd', 's', 'b', 'c'])
    expect(moveInView(nodes, view, ['c'], { id: 'b', place: 'before' })).toEqual(['a', 's', 'c', 'b', 'd'])
    expect(moveInView(nodes, view, ['a'], { id: null, place: 'after' })).toEqual(['s', 'b', 'c', 'd', 'a'])
    expect(moveInView(nodes, view, ['s'], { id: 'b', place: 'after' })).toBe(view.cards)
  })

  it("reports a card the way the view shows it, whatever the document does", () => {
    const [d] = reportCards(nodes, { ...view, cards: ['d'] })
    expect(d.hideInDocument).toBeUndefined()
    expect(d.docDisplay).toBeUndefined()
  })

  it('drops saved views of the wrong shape', () => {
    expect(cleanViews([{ id: 'v', name: 'V', cards: ['a', 1], show: { a: 'sql', b: 'nonsense' } }, { id: 1 }, null]))
      .toEqual([{ id: 'v', name: 'V', cards: ['a'], show: { a: 'sql' } }])
  })
})

describe('dashboard settings', () => {
  it('keeps the kind, widths and offered intervals, and drops the rest', () => {
    const [kept, odd] = cleanViews([
      { id: 'a', name: 'A', cards: [], kind: 'dashboard', widths: { x: 6, y: 40 }, beside: ['x', 2], every: 60 },
      { id: 'b', name: 'B', cards: [], kind: 'slides', every: 1 },
    ])
    expect(kept).toEqual({ id: 'a', name: 'A', cards: [], kind: 'dashboard', widths: { x: 6 }, beside: ['x'], every: 60 })
    expect(odd).toEqual({ id: 'b', name: 'B', cards: [] })
  })
})

describe('ticking cards into a view', () => {
  it('puts each where the canvas has it, keeping the order already there', () => {
    expect(addInOrder(['d'], ['a', 'b'], ['a', 'b', 'c', 'd'])).toEqual(['a', 'b', 'd'])
    expect(addInOrder(['d', 'a'], ['b', 'c'], ['a', 'b', 'c', 'd'])).toEqual(['d', 'a', 'b', 'c'])
  })
})
