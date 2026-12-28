// Moving and grouping cards and sections in the sidebar outline (the
// document's order). A group is a section, and sections can hold sections.

import type { CanvasNode, SectionNode } from '../stores/schema'
import type { OutlineItem } from './report'

/** Where dragged rows were dropped. `into` is only meaningful on a section. */
export interface OutlineTarget {
  /** null: the end of the list, outside any section. */
  id: string | null
  place: 'before' | 'after' | 'into'
}

export interface OutlineChange {
  /** Every node, in the new order: each section followed by its contents. */
  nodes: CanvasNode[]
  /** What ended up in a different section, and which (null: none). */
  moved: { id: string; to: string | null }[]
}

export const flatten = (items: readonly OutlineItem[]): CanvasNode[] =>
  items.flatMap((i) => [i.node, ...flatten(i.children)])

interface Spot {
  item: OutlineItem
  list: OutlineItem[]
  parent: SectionNode | null
}

const clone = (items: readonly OutlineItem[]): OutlineItem[] =>
  items.map((i) => ({ node: i.node, children: clone(i.children) }))

function spots(items: OutlineItem[], parent: SectionNode | null = null): Spot[] {
  return items.flatMap((item) => [
    { item, list: items, parent },
    ...spots(item.children, item.node.kind === 'section' ? item.node : null),
  ])
}

/** The chosen rows, top first, leaving out any inside another chosen one. */
export function outermost(tree: readonly OutlineItem[], ids: ReadonlySet<string>): OutlineItem[] {
  return tree.flatMap((i) => (ids.has(i.node.id) ? [i] : outermost(i.children, ids)))
}

const holds = (item: OutlineItem, id: string): boolean => item.node.id === id || item.children.some((c) => holds(c, id))

/** The outline after a drop, or null if nothing would change. */
export function planMove(tree: readonly OutlineItem[], dragIds: readonly string[], target: OutlineTarget): OutlineChange | null {
  const work = clone(tree)
  const dragged = outermost(work, new Set(dragIds))
  // Nothing can be dropped on itself or inside itself.
  if (!dragged.length || (target.id !== null && dragged.some((d) => holds(d, target.id!)))) return null

  const before = flatten(work)
  const from = new Map(spots(work).map((s) => [s.item.node.id, s.parent?.id ?? null]))
  for (const spot of spots(work).filter((s) => dragged.includes(s.item))) spot.list.splice(spot.list.indexOf(spot.item), 1)

  if (target.id === null) {
    work.push(...dragged)
  } else {
    const at = spots(work).find((s) => s.item.node.id === target.id)
    if (!at) return null
    if (target.place === 'into' && at.item.node.kind === 'section') at.item.children.unshift(...dragged)
    else at.list.splice(at.list.indexOf(at.item) + (target.place === 'before' ? 0 : 1), 0, ...dragged)
  }

  const nodes = flatten(work)
  const moved = spots(work)
    .filter((s) => dragged.includes(s.item) && (s.parent?.id ?? null) !== from.get(s.item.node.id))
    .map((s) => ({ id: s.item.node.id, to: s.parent?.id ?? null }))
  if (!moved.length && nodes.every((n, i) => n.id === before[i].id)) return null
  return { nodes, moved }
}

export interface GroupPlan {
  nodes: CanvasNode[]
  /** What goes in the new section, top first. */
  members: OutlineItem[]
  /** The section the new one is made in. */
  parent: SectionNode | null
}

/** Puts the chosen rows in a new section where the topmost of them is. */
export function planGroup(tree: readonly OutlineItem[], ids: readonly string[], section: SectionNode): GroupPlan | null {
  const work = clone(tree)
  const members = outermost(work, new Set(ids))
  if (!members.length) return null
  const at = spots(work).find((s) => s.item === members[0])!
  const index = at.list.indexOf(at.item)
  for (const spot of spots(work).filter((s) => members.includes(s.item))) spot.list.splice(spot.list.indexOf(spot.item), 1)
  at.list.splice(index, 0, { node: section, children: members })
  return { nodes: flatten(work), members, parent: at.parent }
}
