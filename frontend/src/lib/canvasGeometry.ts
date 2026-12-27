import type { CanvasNode } from '../stores/schema'

export interface Rect { x: number; y: number; w: number; h: number }

export const HEADER_H = 34

function defaultWidth(node: Exclude<CanvasNode, { kind: 'section' }>): number {
  switch (node.kind) {
    case 'table':    return 240
    case 'data':     return 220
    case 'query':    return 360
    case 'chart':    return 340
    case 'markdown': return 300
    case 'ingest':   return 340
    case 'exercise': return 720
    case 'test':     return 400
  }
}

/** Canvas-space bounds of a node, matching how each card sizes itself. */
export function getNodeCanvasBounds(node: CanvasNode): Rect {
  if (node.kind === 'section') return { x: node.x, y: node.y, w: node.w, h: node.h }
  if (node.viewMode === 'collapsed') {
    return { x: node.x, y: node.y, w: node.w ?? defaultWidth(node), h: HEADER_H }
  }
  if (node.kind === 'chart' && node.viewMode === 'chart-only') {
    return { x: node.x, y: node.y, w: node.w ?? 340, h: HEADER_H + (node.h ?? 180) + 24 }
  }
  switch (node.kind) {
    case 'table':    return { x: node.x, y: node.y, w: node.w ?? 240, h: node.h ?? Math.max(60, 34 + node.columns.length * 28 + 8) }
    case 'data':     return { x: node.x, y: node.y, w: node.w ?? 220, h: node.h ?? Math.max(60, 34 + node.columns.length * 28 + 34) }
    case 'query':    return { x: node.x, y: node.y, w: node.w ?? 360, h: (node.h ?? 84) + 130 }
    case 'chart':    return { x: node.x, y: node.y, w: node.w ?? 340, h: (node.h ?? 180) + 200 }
    case 'markdown': return { x: node.x, y: node.y, w: node.w ?? 300, h: (node.h ?? 200) + 34 }
    case 'ingest':   return { x: node.x, y: node.y, w: node.w ?? 340, h: node.h ?? 200 }
    case 'exercise': return { x: node.x, y: node.y, w: node.w ?? 720, h: node.h ?? 480 }
    case 'test':     return { x: node.x, y: node.y, w: node.w ?? 400, h: node.h ?? 320 }
  }
}

export function rectsIntersect(a: Rect, b: Rect): boolean {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y
}

/** Grow a rect by a fraction of its own size on every side. */
export function inflate(r: Rect, fraction: number): Rect {
  const dx = r.w * fraction, dy = r.h * fraction
  return { x: r.x - dx, y: r.y - dy, w: r.w + 2 * dx, h: r.h + 2 * dy }
}

/**
 * Whether a node keeps background work alive in its card (auto-refresh /
 * scheduled runs). Such nodes must stay mounted even when off-screen.
 */
export function hasActiveTimer(node: CanvasNode): boolean {
  if (node.kind === 'query') return (node.refreshInterval ?? 0) > 0
  if (node.kind === 'ingest' || node.kind === 'test') return (node.interval ?? 0) > 0
  return false
}
