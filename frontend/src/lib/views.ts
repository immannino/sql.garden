// Named views of a canvas. The canvas holds the cards; a view only says which
// of them it shows, in what order, and how.

import type { CanvasNode, CanvasView } from '../stores/schema'
import { ON_DASHBOARD, REFRESH_SECONDS } from './dashboard'
import { COLUMNS, MIN_SPAN } from './tileRows'
import type { DocDisplay } from './presentation'
import type { OutlineTarget } from './outline'
import { outlineTree, type OutlineItem } from './report'

/** The view's cards in its order. Ids of cards since deleted are skipped. */
export function viewCards(nodes: readonly CanvasNode[], view: CanvasView): CanvasNode[] {
  const byId = new Map(nodes.map((n) => [n.id, n]))
  return view.cards.flatMap((id) => byId.get(id) ?? [])
}

/**
 * The cards of a view that follows a section: the section and what's in it,
 * in the view's own order, newcomers beside their neighbours. Undefined when
 * the section is gone.
 */
export function followedCards(nodes: readonly CanvasNode[], view: CanvasView, manual = false): string[] | undefined {
  const flat = (items: OutlineItem[]): OutlineItem[] => items.flatMap((i) => [i, ...flat(i.children)])
  const section = flat(outlineTree(nodes, manual)).find((i) => i.node.id === view.follows && i.node.kind === 'section')
  if (!section) return
  const members = flat([section])
    .filter((i) => view.kind !== 'dashboard' || ON_DASHBOARD.has(i.node.kind))
    .map((i) => i.node.id)
  const wanted = new Set(members)
  return addInOrder(view.cards.filter((c) => wanted.has(c)), members, members)
}

/** Replaces a view's cards, keeping its rows sound. */
export function setCards(view: CanvasView, cards: string[]) {
  // Taking the first card out of a row leaves the next one to start it.
  if (view.beside) {
    const kept = new Set(cards)
    const beside = new Set(view.beside)
    let headless = false
    for (const card of view.cards) {
      if (!beside.has(card)) headless = !kept.has(card)
      else if (!kept.has(card)) beside.delete(card)
      else if (headless) { beside.delete(card); headless = false }
    }
    view.beside = [...beside]
  }
  view.cards = [...cards]
}

/** The cards as a view shows them, for the exported report. */
export function reportCards(nodes: readonly CanvasNode[], view: CanvasView): CanvasNode[] {
  return viewCards(nodes, view).map((n) => {
    const card = { ...n, docDisplay: view.show?.[n.id] }
    delete card.hideInDocument
    return card
  })
}

/**
 * The view's ids after moving some of them. Sections follow where they lie on
 * the canvas, so a move only changes order: a section takes what's in it along,
 * and "into" puts a card last in that section.
 */
export function moveInView(nodes: readonly CanvasNode[], view: CanvasView, ids: readonly string[], target: OutlineTarget): string[] {
  const tree = outlineTree(viewCards(nodes, view), true)
  const flat = (items: OutlineItem[]): string[] => items.flatMap((i) => [i.node.id, ...flat(i.children)])
  const find = (items: OutlineItem[], id: string): OutlineItem | undefined => {
    for (const i of items) {
      const found = i.node.id === id ? i : find(i.children, id)
      if (found) return found
    }
  }
  const moving = new Set(ids.flatMap((id) => {
    const item = find(tree, id)
    return item ? flat([item]) : []
  }))
  const order = flat(tree)
  const block = order.filter((id) => moving.has(id))
  const rest = order.filter((id) => !moving.has(id))
  if (!block.length || (target.id !== null && moving.has(target.id))) return view.cards
  let at = rest.length
  const item = target.id === null ? undefined : find(tree, target.id)
  if (item) {
    if (target.place === 'before') at = rest.indexOf(item.node.id)
    else at = Math.max(...flat([item]).map((id) => rest.indexOf(id))) + 1
  }
  return [...rest.slice(0, at), ...block, ...rest.slice(at)]
}

/**
 * A view's ids with more ticked, each going in after the nearest card before
 * it in the canvas's order (`all`) that the view already shows.
 */
export function addInOrder(cards: readonly string[], added: readonly string[], all: readonly string[]): string[] {
  const next = [...cards]
  const wanted = new Set(added)
  all.forEach((id, i) => {
    if (!wanted.has(id) || next.includes(id)) return
    const before = all.slice(0, i).reverse().find((c) => next.includes(c))
    next.splice(before === undefined ? 0 : next.indexOf(before) + 1, 0, id)
  })
  return next
}

/** Saved views, keeping only what has the right shape. */
export function cleanViews(saved: unknown): CanvasView[] {
  return (Array.isArray(saved) ? saved : []).flatMap((v) => {
    if (!v || typeof v.id !== 'string' || typeof v.name !== 'string' || !Array.isArray(v.cards)) return []
    const show = Object.entries((v.show ?? {}) as Record<string, unknown>).filter(([, d]) => d === 'result' || d === 'sql')
    const widths = Object.entries((v.widths ?? {}) as Record<string, unknown>).filter(([, w]) => Number.isInteger(w) && (w as number) >= MIN_SPAN && (w as number) <= COLUMNS)
    const beside = (Array.isArray(v.beside) ? v.beside : []).filter((c: unknown): c is string => typeof c === 'string')
    return [{
      id: v.id, name: v.name, cards: v.cards.filter((c: unknown): c is string => typeof c === 'string'),
      ...(typeof v.follows === 'string' && v.follows ? { follows: v.follows as string } : {}),
      ...(show.length ? { show: Object.fromEntries(show) as Record<string, DocDisplay> } : {}),
      ...(v.kind === 'dashboard' ? { kind: 'dashboard' as const } : {}),
      ...(widths.length ? { widths: Object.fromEntries(widths) as Record<string, number> } : {}),
      ...(beside.length ? { beside } : {}),
      // Only the offered intervals, so a saved file can't make it re-run every second.
      ...(v.every && REFRESH_SECONDS.includes(v.every) ? { every: v.every as number } : {}),
    }]
  })
}
