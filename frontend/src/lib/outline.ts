// Moving cards and sections around the sidebar outline (the document's order).

import type { CanvasNode, SectionNode } from '../stores/schema'
import type { DocumentSection } from './documentOrder'

/** Where a dragged row was dropped. `into` is only meaningful on a section. */
export interface OutlineTarget {
  /** null: the end of the list, outside any section. */
  id: string | null
  place: 'before' | 'after' | 'into'
}

export interface OutlineMove {
  /** Every node, in the new order: each section followed by its cards. */
  nodes: CanvasNode[]
  /** The section the card moved into, if it wasn't in it before. */
  joins: string | null
  /** The card left its section and is in none. */
  leaves: boolean
}

interface Item {
  head: CanvasNode
  members: CanvasNode[]
}

/** Sections and loose cards, one entry each. */
export function outlineItems(blocks: readonly DocumentSection[]): Item[] {
  return blocks.flatMap((b): Item[] =>
    b.section ? [{ head: b.section, members: [...b.nodes] }] : b.nodes.map((head) => ({ head, members: [] })),
  )
}

const flatten = (items: readonly Item[]) => items.flatMap((i) => [i.head, ...i.members])

const sectionOf = (items: readonly Item[], id: string): SectionNode | null =>
  (items.find((i) => i.members.some((m) => m.id === id))?.head as SectionNode | undefined) ?? null

/** The outline after a drop, or null if nothing would change. */
export function planMove(blocks: readonly DocumentSection[], dragId: string, target: OutlineTarget): OutlineMove | null {
  if (target.id === dragId) return null
  const items = outlineItems(blocks)
  const before = flatten(items)
  const node = before.find((n) => n.id === dragId)
  if (!node) return null
  const from = sectionOf(items, dragId)

  let dragged: Item
  const own = items.findIndex((i) => i.head.id === dragId)
  if (own >= 0) {
    // A section takes its cards with it, so it can't be dropped on one of them.
    if (items[own].members.some((m) => m.id === target.id)) return null
    dragged = items.splice(own, 1)[0]
  } else {
    const host = items.find((i) => i.head.id === from!.id)!
    host.members = host.members.filter((m) => m.id !== dragId)
    dragged = { head: node, members: [] }
  }

  const isSection = node.kind === 'section'
  const offset = target.place === 'before' ? 0 : 1
  if (target.id === null) {
    items.push(dragged)
  } else {
    const at = items.findIndex((i) => i.head.id === target.id)
    if (at >= 0) {
      if (target.place === 'into' && !isSection && items[at].head.kind === 'section') items[at].members.unshift(node)
      else items.splice(at + offset, 0, dragged)
    } else {
      const host = items.findIndex((i) => i.members.some((m) => m.id === target.id))
      if (host < 0) return null
      // Sections don't nest: one dropped on a card goes beside that card's section.
      if (isSection) items.splice(host + offset, 0, dragged)
      else {
        const members = items[host].members
        members.splice(members.findIndex((m) => m.id === target.id) + offset, 0, node)
      }
    }
  }

  const nodes = flatten(items)
  const to = sectionOf(items, dragId)
  const sameOrder = nodes.every((n, i) => n.id === before[i].id)
  if (sameOrder && to?.id === from?.id) return null
  return { nodes, joins: to && to.id !== from?.id ? to.id : null, leaves: !!from && !to }
}
