// Sections grow to keep their contents inside when those contents get bigger.
//
// A node belongs to a section when its centre lies inside the section
// (the rule Canvas uses for dragging and App uses for Fit/Mosaic). Membership
// is captured *before* a size change: a growing node can push its siblings
// past the section edge, and they should still count as members.
//
// Sections only grow (right and down). A section that grows into another
// section pushes it, and that section's members, out of the way.

import type { CanvasNode, SectionNode } from '../stores/schema'
import { getNodeCanvasBounds, type Rect } from './canvasGeometry'

export const SECTION_PAD = 20
/** Room left above a section's contents, for its title. */
export const SECTION_HEADER = 48
export const SECTION_GAP = 32

type Pos = { x: number; y: number }

const contains = (s: Rect, x: number, y: number) => x >= s.x && x <= s.x + s.w && y >= s.y && y <= s.y + s.h

/**
 * sectionId → ids of what's directly in it: the cards and smaller sections
 * whose centre lies inside it (the innermost section wins).
 */
export function sectionMembership(nodes: CanvasNode[]): Map<string, string[]> {
  const sections = nodes.filter((n): n is SectionNode => n.kind === 'section')
  const out = new Map<string, string[]>()
  if (!sections.length) return out
  for (const n of nodes) {
    const b = getNodeCanvasBounds(n)
    // A section only goes in a bigger one, so none can end up inside itself.
    const bigger = (s: SectionNode) => n.kind !== 'section' || s.w * s.h > n.w * n.h
    const cx = b.x + b.w / 2
    const cy = b.y + b.h / 2
    let best: SectionNode | null = null
    for (const s of sections) {
      if (s.id !== n.id && bigger(s) && contains(s, cx, cy) && (!best || s.w * s.h < best.w * best.h)) best = s
    }
    if (best) {
      const list = out.get(best.id) ?? []
      list.push(n.id)
      out.set(best.id, list)
    }
  }
  return out
}

/** Everything in a section, however deeply nested. */
export function descendants(membership: ReadonlyMap<string, string[]>, id: string): string[] {
  return (membership.get(id) ?? []).flatMap((m) => [m, ...descendants(membership, m)])
}

export interface SectionGrowth {
  sizes: Map<string, { w: number; h: number }>
  positions: Map<string, Pos>
}

/**
 * Given the current nodes and the membership captured before a change,
 * return section size changes (and moves of sections pushed out of the way,
 * with their members) so every section again contains its members. With
 * `pushCards`, cards in the way are moved too, so a bigger box takes none in.
 */
export function growSections(nodes: CanvasNode[], membership: Map<string, string[]>, pushCards = false): SectionGrowth {
  const sizes = new Map<string, { w: number; h: number }>()
  const positions = new Map<string, Pos>()
  if (!membership.size) return { sizes, positions }

  const byId = new Map(nodes.map((n) => [n.id, n]))
  const sections = nodes.filter((n): n is SectionNode => n.kind === 'section')
  const rect = new Map<string, Rect>(sections.map((s) => [s.id, { x: s.x, y: s.y, w: s.w, h: s.h }]))
  if (pushCards) for (const n of nodes) if (n.kind !== 'section') rect.set(n.id, getNodeCanvasBounds(n))
  const parent = new Map<string, string>()
  for (const [s, ids] of membership) for (const id of ids) parent.set(id, s)
  const depth = (id: string): number => (parent.has(id) ? 1 + depth(parent.get(id)!) : 0)

  const memberBounds = (id: string) => {
    // A section inside this one may already have grown or moved.
    const r = rect.get(id)
    if (r) return r
    const n = byId.get(id)!
    const p = positions.get(id)
    return getNodeCanvasBounds(p ? ({ ...n, ...p } as CanvasNode) : n)
  }

  const hits = (a: Rect, b: Rect) =>
    a.x < b.x + b.w + SECTION_GAP && b.x < a.x + a.w + SECTION_GAP && a.y < b.y + b.h + SECTION_GAP && b.y < a.y + a.h + SECTION_GAP
  const overlaps1D = (a0: number, a1: number, b0: number, b1: number) => a0 < b1 && b0 < a1

  const shiftSection = (id: string, dx: number, dy: number) => {
    const r = rect.get(id)!
    r.x += dx; r.y += dy
    positions.set(id, { x: r.x, y: r.y })
    for (const m of membership.get(id) ?? []) {
      const n = byId.get(m)
      if (!n) continue
      if (rect.has(m)) { shiftSection(m, dx, dy); continue }
      const p = positions.get(m) ?? { x: n.x, y: n.y }
      positions.set(m, { x: p.x + dx, y: p.y + dy })
    }
  }

  // Push sections that the grown one now runs into, cascading in one direction.
  const push = (grown: string, before: Rect) => {
    const after = rect.get(grown)!
    // Only its neighbours: not what's inside it, or what it's inside.
    const others = [...rect.keys()]
      .filter((id) => id !== grown && parent.get(id) === parent.get(grown))
      .map((id) => ({ id }))
    // A card counts as beyond an edge when its centre is, as membership does.
    const lead = (r: Rect, id: string) => (byId.get(id)!.kind === 'section' ? { x: r.x, y: r.y } : { x: r.x + r.w / 2, y: r.y + r.h / 2 })
    const cascade = (seed: string[], dx: number, dy: number, eligible: (r: Rect, id: string) => boolean) => {
      const moved = new Set<string>()
      let frontier = seed
      while (frontier.length) {
        for (const id of frontier) { shiftSection(id, dx, dy); moved.add(id) }
        const movedRects = [...moved].map((id) => rect.get(id)!)
        frontier = others
          .filter((s) => !moved.has(s.id) && eligible(rect.get(s.id)!, s.id) && movedRects.some((m) => hits(m, rect.get(s.id)!)))
          .map((s) => s.id)
      }
    }
    const oldRight = before.x + before.w
    const right = others.filter((s) => {
      const r = rect.get(s.id)!
      return lead(r, s.id).x >= oldRight - 1 && overlaps1D(r.y, r.y + r.h, after.y, after.y + after.h) && hits(after, r)
    })
    if (right.length) {
      const dx = after.x + after.w + SECTION_GAP - Math.min(...right.map((s) => rect.get(s.id)!.x))
      if (dx > 0) cascade(right.map((s) => s.id), dx, 0, (r, id) => lead(r, id).x >= oldRight - 1)
    }
    const oldBottom = before.y + before.h
    const below = others.filter((s) => {
      const r = rect.get(s.id)!
      return lead(r, s.id).y >= oldBottom - 1 && overlaps1D(r.x, r.x + r.w, after.x, after.x + after.w) && hits(after, r)
    })
    if (below.length) {
      const dy = after.y + after.h + SECTION_GAP - Math.min(...below.map((s) => rect.get(s.id)!.y))
      if (dy > 0) cascade(below.map((s) => s.id), 0, dy, (r, id) => lead(r, id).y >= oldBottom - 1)
    }
  }

  // Inner sections first, then in reading order so pushes settle predictably.
  const order = sections
    .filter((s) => membership.get(s.id)?.length)
    .sort((a, b) => depth(b.id) - depth(a.id) || a.y - b.y || a.x - b.x)
  for (const s of order) {
    const r = rect.get(s.id)!
    const members = (membership.get(s.id) ?? []).filter((id) => byId.has(id))
    if (!members.length) continue
    let right = -Infinity, bottom = -Infinity
    for (const m of members) {
      const b = memberBounds(m)
      right = Math.max(right, b.x + b.w)
      bottom = Math.max(bottom, b.y + b.h)
    }
    const w = Math.max(r.w, Math.round(right + SECTION_PAD - r.x))
    const h = Math.max(r.h, Math.round(bottom + SECTION_PAD - r.y))
    if (w === r.w && h === r.h) continue
    const before = { ...r }
    r.w = w; r.h = h
    sizes.set(s.id, { w, h })
    push(s.id, before)
  }
  return { sizes, positions }
}
