// The box drawn around cards that are being grouped.

import type { CanvasNode, SectionNode } from '../stores/schema'
import { getNodeCanvasBounds, type Rect } from './canvasGeometry'
import { SECTION_HEADER, SECTION_PAD } from './sectionGrow'

export function boundsOf(nodes: readonly CanvasNode[]): Rect {
  const all = nodes.map((n) => getNodeCanvasBounds(n))
  const x = Math.min(...all.map((b) => b.x))
  const y = Math.min(...all.map((b) => b.y))
  return { x, y, w: Math.max(...all.map((b) => b.x + b.w)) - x, h: Math.max(...all.map((b) => b.y + b.h)) - y }
}

export const padded = (r: Rect): Rect => ({
  x: r.x - SECTION_PAD,
  y: r.y - SECTION_HEADER,
  w: r.w + SECTION_PAD * 2,
  h: r.h + SECTION_HEADER + SECTION_PAD,
})

const centreIn = (box: Rect, r: Rect) => {
  const x = r.x + r.w / 2
  const y = r.y + r.h / 2
  return x >= box.x && x <= box.x + box.w && y >= box.y && y <= box.y + box.h
}

/**
 * Whether a section drawn as `box` would hold what's being grouped and nothing
 * else, and would itself be in `parent` and no other section.
 */
export function fits(box: Rect, nodes: readonly CanvasNode[], grouped: ReadonlySet<string>, parent: SectionNode | null): boolean {
  const area = box.w * box.h
  const around: SectionNode[] = []
  for (const n of nodes) {
    if (grouped.has(n.id)) continue
    const b = getNodeCanvasBounds(n)
    if (n.kind === 'section' && b.w * b.h > area) {
      if (centreIn(b, box)) around.push(n)
    } else if (centreIn(box, b)) return false
  }
  const innermost = around.sort((a, b) => a.w * a.h - b.w * b.h)[0]
  return (innermost?.id ?? null) === (parent?.id ?? null)
}
