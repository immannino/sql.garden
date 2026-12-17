// Content-fit sizing for canvas nodes.
//
// Node geometry is data-driven (getNodeCanvasBounds), because culling,
// placeholders, edges and snapping all read it without touching the DOM. So
// "right-sizing" means writing real w/h into the node, never letting a card
// grow on screen by itself.
//
// Rules:
//   - A node is auto-sized until someone sizes it explicitly: no w/h stored,
//     or autoSize === true. A manual resize (or MCP resize_node) clears it.
//   - Automatic growth only fills free space (clampToFreeSpace) and never
//     shrinks: nothing else on the canvas moves, and a re-run doesn't jump.
//   - "Fit to content" is explicit: exact size, and neighbours are pushed
//     out of the way (pushNeighbors).

import type { CanvasNode, QueryNode, TableNode, DataNode, ChartNode } from '../stores/schema'
import { getNodeCanvasBounds, type Rect } from './canvasGeometry'

/** Space kept between a growing node and its neighbours. */
export const FIT_GAP = 32

// Query card limits (canvas px). Body height = node.h (editor / results area).
export const QUERY_MIN_W = 360
export const QUERY_MAX_W = 960
export const QUERY_MIN_H = 84
export const QUERY_MAX_VISIBLE_ROWS = 12
const SQL_MAX_LINES = 16

// Measured from QueryCard / SqlEditor styles.
const SQL_CHAR_W = 7.2        // 12px mono
const SQL_LINE_H = 18.6       // 12px × 1.55
const SQL_PAD_W = 56          // gutter + padding
const SQL_PAD_H = 12
const CELL_CHAR_W = 6.3       // 10.5px mono
const HEAD_CHAR_W = 5.9       // 9.5px semibold
const CELL_PAD_W = 16         // 8px each side
const CELL_MAX_W = 160 + CELL_PAD_W  // td max-width 160px
const TYPE_BADGE_W = 30
const ROW_H = 19
const HEAD_H = 24
const EXPORT_BAR_H = 26
const CAP_NOTICE_H = 22
const RESULTS_PAD_H = 6

export function isAutoSized(node: CanvasNode): boolean {
  if (node.kind === 'section' || node.viewMode === 'collapsed') return false
  return node.autoSize === true || (node.w === undefined && node.h === undefined)
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/** Vertical chrome around node.h in canvas bounds (bounds.h = node.h + chrome). */
export function chromeHeight(node: CanvasNode): number {
  return getNodeCanvasBounds({ ...node, h: 0 } as CanvasNode).h
}

function boundsWith(node: CanvasNode, w: number, h: number): Rect {
  return getNodeCanvasBounds({ ...node, w, h } as CanvasNode)
}

const overlaps1D = (a0: number, a1: number, b0: number, b1: number) => a0 < b1 && b0 < a1

// ── Content estimates ────────────────────────────────────────────────────────

/** Size for a query card from its SQL: wide enough for the longest line, tall enough for the lines. */
export function fitQuerySql(node: Pick<QueryNode, 'sql'>): { w: number; h: number } {
  const lines = (node.sql ?? '').replace(/\s+$/, '').split('\n')
  const longest = Math.max(0, ...lines.map((l) => l.replace(/\t/g, '  ').length))
  return {
    w: clamp(Math.ceil(longest * SQL_CHAR_W + SQL_PAD_W), QUERY_MIN_W, 720),
    h: clamp(Math.ceil(Math.min(lines.length, SQL_MAX_LINES) * SQL_LINE_H + SQL_PAD_H), QUERY_MIN_H, 400),
  }
}

export interface ResultShape {
  columns: string[]
  rows: Record<string, unknown>[]
  totalRows?: number
  truncated?: boolean
}

/** Size for a query card from its result grid: one column per result column, up to 12 rows. */
export function fitQueryResults(r: ResultShape, opts: { capped?: boolean } = {}): { w: number; h: number } {
  const sample = r.rows.slice(0, 200)
  let width = 2
  for (const col of r.columns) {
    let maxChars = 0
    for (const row of sample) {
      const v = row[col]
      const len = v == null ? 4 : String(v).length
      if (len > maxChars) maxChars = len
    }
    const head = col.length * HEAD_CHAR_W + TYPE_BADGE_W + CELL_PAD_W
    const cell = maxChars * CELL_CHAR_W + CELL_PAD_W
    width += clamp(Math.max(head, cell), 48, Math.max(CELL_MAX_W, head))
  }
  const visible = Math.min(r.rows.length, QUERY_MAX_VISIBLE_ROWS)
  const height = EXPORT_BAR_H + HEAD_H + visible * ROW_H + (opts.capped ? CAP_NOTICE_H : 0) + RESULTS_PAD_H
  return {
    w: clamp(Math.ceil(width), QUERY_MIN_W, QUERY_MAX_W),
    h: clamp(Math.ceil(height), QUERY_MIN_H, 400),
  }
}

/** Width for a table/data card from its column names and types. */
export function fitColumnsWidth(node: Pick<TableNode | DataNode, 'columns' | 'name'>, base: number): number {
  const longest = Math.max(
    node.name.length * 7.5 + 40,
    ...node.columns.map((c) => c.name.length * 6.8 + (c.type?.length ?? 0) * 6 + 56),
  )
  return clamp(Math.ceil(longest), base, 440)
}

/** Default size per chart type (body h, as ChartCard uses it). */
export function fitChartType(chartType: ChartNode['chartType']): { w: number; h: number } {
  switch (chartType) {
    case 'number':
    case 'boolean':
    case 'conditional': return { w: 260, h: 110 }
    case 'table':       return { w: 520, h: 260 }
    case 'mermaid':     return { w: 460, h: 280 }
    case 'sankey':
    case 'heatmap':
    case 'scatter-matrix': return { w: 520, h: 320 }
    default:            return { w: 440, h: 240 }
  }
}

/**
 * Estimated rendered height of a markdown note (body px) at width `w`. Used
 * before the card is mounted (e.g. at low zoom, where only placeholders
 * render); MarkdownCard replaces it with a real measurement once on screen.
 */
export function estimateMarkdownHeight(content: string, w = 300): number {
  const charsPerLine = Math.max(20, Math.floor((w - 24) / 6.6))   // 12px text, 12px side padding
  let h = 20                                                       // vertical padding
  let inCode = false
  for (const raw of (content ?? '').split('\n')) {
    const line = raw.trimEnd()
    if (line.startsWith('```')) { inCode = !inCode; h += inCode ? 16 : 0; continue }
    if (inCode) { h += 16; continue }
    if (!line.trim()) { h += 8; continue }
    const heading = /^(#{1,6})\s/.exec(line)
    if (heading) { h += heading[1].length === 1 ? 28 : 24; continue }
    const text = line.replace(/^\s*([-*+]|\d+\.)\s+/, '    ').replace(/[*_`]/g, '')
    h += Math.ceil(text.length / charsPerLine) * 19.2
  }
  return clamp(Math.ceil(h), 60, 640)
}

/** Initial content-fit size for a freshly created node, or null to keep the card default. */
export function fitOnCreate(node: CanvasNode): { w?: number; h?: number } | null {
  switch (node.kind) {
    case 'query': return (node.sql ?? '').trim() ? fitQuerySql(node) : null
    case 'table': return { w: fitColumnsWidth(node, 240) }
    case 'data':  return { w: fitColumnsWidth(node, 220) }
    case 'chart': return fitChartType(node.chartType)
    case 'markdown': return (node.content ?? '').trim() ? { h: estimateMarkdownHeight(node.content, node.w ?? 300) } : null
    default:      return null
  }
}

// ── Space-aware placement ────────────────────────────────────────────────────

/**
 * Option B: grow toward `want` but stop short of any neighbour to the right
 * or below. Never shrinks below the current size. Returns node w/h (not bounds).
 */
export function clampToFreeSpace(node: CanvasNode, want: { w: number; h: number }, others: CanvasNode[]): { w: number; h: number } {
  const cur = getNodeCanvasBounds(node)
  const chrome = chromeHeight(node)
  const curBodyH = cur.h - chrome
  const right = cur.x + cur.w
  const bottom = cur.y + cur.h

  // A node may grow past the edge of a section it's in (the section grows too),
  // but not into any other section.
  const cx = cur.x + cur.w / 2, cy = cur.y + cur.h / 2
  const blocks = (o: CanvasNode) =>
    o.id !== node.id && (o.kind !== 'section' || !(cx >= o.x && cx <= o.x + o.w && cy >= o.y && cy <= o.y + o.h))

  let maxRight = Infinity
  for (const o of others) {
    if (!blocks(o)) continue
    const b = getNodeCanvasBounds(o)
    if (b.x >= right - 1 && overlaps1D(b.y, b.y + b.h, cur.y, bottom)) maxRight = Math.min(maxRight, b.x - FIT_GAP)
  }
  const w = Math.max(cur.w, Math.min(want.w, maxRight - cur.x))

  let maxBottom = Infinity
  for (const o of others) {
    if (!blocks(o)) continue
    const b = getNodeCanvasBounds(o)
    if (b.y >= bottom - 1 && overlaps1D(b.x, b.x + b.w, cur.x, cur.x + w)) maxBottom = Math.min(maxBottom, b.y - FIT_GAP)
  }
  const wantBoundsH = boundsWith(node, w, want.h).h
  const boundsH = Math.max(cur.h, Math.min(wantBoundsH, maxBottom - cur.y))
  return { w, h: Math.max(curBodyH, boundsH - chrome) }
}

/**
 * Explicit fit: the node takes `size` exactly and everything directly to its
 * right / below moves as a block to make room (relative layout preserved).
 * `scope` limits which nodes may move (e.g. only nodes from the same load).
 */
export function pushNeighbors(
  node: CanvasNode,
  size: { w: number; h: number },
  others: CanvasNode[],
  scope?: ReadonlySet<string>,
): Map<string, { x: number; y: number }> {
  const before = getNodeCanvasBounds(node)
  const after = boundsWith(node, size.w, size.h)
  const movable = others.filter((o) => o.id !== node.id && o.kind !== 'section' && (!scope || scope.has(o.id)))
  const pos = new Map(movable.map((o) => [o.id, { x: o.x, y: o.y }]))
  const boundsOf = (o: CanvasNode) => {
    const p = pos.get(o.id)!
    return getNodeCanvasBounds({ ...o, x: p.x, y: p.y } as CanvasNode)
  }

  const hits = (a: Rect, b: Rect) =>
    a.x < b.x + b.w + FIT_GAP && b.x < a.x + a.w + FIT_GAP && a.y < b.y + b.h + FIT_GAP && b.y < a.y + a.h + FIT_GAP

  // Shift `seed` by (dx, dy), then keep shifting any not-yet-moved node in the
  // same direction that the moved ones would now run into (cascade).
  const cascade = (seed: CanvasNode[], dx: number, dy: number, eligible: (b: Rect) => boolean) => {
    const moved = new Set<string>()
    let frontier = seed
    while (frontier.length) {
      for (const o of frontier) { const p = pos.get(o.id)!; p.x += dx; p.y += dy; moved.add(o.id) }
      const movedRects = movable.filter((o) => moved.has(o.id)).map(boundsOf)
      frontier = movable.filter((o) => {
        if (moved.has(o.id)) return false
        const b = boundsOf(o)
        return eligible(b) && movedRects.some((m) => hits(m, b))
      })
    }
  }

  // Nodes to the right that share the node's new vertical band.
  const oldRight = before.x + before.w
  const newRight = after.x + after.w
  const rightGroup = movable.filter((o) => {
    const b = boundsOf(o)
    return b.x >= oldRight - 1 && overlaps1D(b.y, b.y + b.h, after.y, after.y + after.h)
  })
  if (rightGroup.length) {
    const dx = newRight + FIT_GAP - Math.min(...rightGroup.map((o) => boundsOf(o).x))
    if (dx > 0) cascade(rightGroup, dx, 0, (b) => b.x >= oldRight - 1)
  }

  // Nodes below that share the node's new horizontal span.
  const oldBottom = before.y + before.h
  const newBottom = after.y + after.h
  const belowGroup = movable.filter((o) => {
    const b = boundsOf(o)
    return b.y >= oldBottom - 1 && overlaps1D(b.x, b.x + b.w, after.x, newRight)
  })
  if (belowGroup.length) {
    const dy = newBottom + FIT_GAP - Math.min(...belowGroup.map((o) => boundsOf(o).y))
    if (dy > 0) cascade(belowGroup, 0, dy, (b) => b.y >= oldBottom - 1)
  }

  const moves = new Map<string, { x: number; y: number }>()
  for (const o of movable) {
    const p = pos.get(o.id)!
    if (p.x !== o.x || p.y !== o.y) moves.set(o.id, p)
  }
  return moves
}

/**
 * Intrinsic height of a scroll container's content, in layout px (unaffected
 * by canvas zoom transforms). scrollHeight can't be used: it never reports
 * less than the box itself, so content could never shrink the card.
 */
export function measureContentHeight(el: HTMLElement): number {
  const first = el.firstElementChild as HTMLElement | null
  const last = el.lastElementChild as HTMLElement | null
  const cs = getComputedStyle(el)
  const pad = parseFloat(cs.paddingTop) + parseFloat(cs.paddingBottom)
  if (!first || !last) return pad
  const mt = parseFloat(getComputedStyle(first).marginTop) || 0
  const mb = parseFloat(getComputedStyle(last).marginBottom) || 0
  return last.offsetTop + last.offsetHeight - first.offsetTop + mt + mb + pad
}

/**
 * Separate overlapping nodes within `scope` (a fresh load): in reading order,
 * any later node that overlaps an earlier one moves down below it. Used after
 * a load so hand-placed sample layouts can't overlap once sizes are fitted.
 */
export function resolveOverlaps(nodes: CanvasNode[], scope: ReadonlySet<string>): Map<string, { x: number; y: number }> {
  const items = nodes
    .filter((n) => scope.has(n.id) && n.kind !== 'section')
    .map((n) => ({ n, y: n.y }))
  const rect = (it: { n: CanvasNode; y: number }) => getNodeCanvasBounds({ ...it.n, y: it.y } as CanvasNode)
  for (let pass = 0; pass < 50; pass++) {
    items.sort((a, b) => a.y - b.y || a.n.x - b.n.x)
    let changed = false
    for (let i = 0; i < items.length; i++) {
      const a = rect(items[i])
      for (let j = i + 1; j < items.length; j++) {
        const b = rect(items[j])
        const overlap = a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h
        if (overlap) { items[j].y = a.y + a.h + FIT_GAP / 2; changed = true }
      }
    }
    if (!changed) break
  }
  const moves = new Map<string, { x: number; y: number }>()
  for (const it of items) if (it.y !== it.n.y) moves.set(it.n.id, { x: it.n.x, y: it.y })
  return moves
}

// Table chart (ChartCard .data-table): 11px mono cells, 10px uppercase headers.
const TC_CELL_CHAR_W = 6.6
const TC_HEAD_CHAR_W = 7.1      // 10px bold uppercase + 0.05em letter-spacing
const TC_PAD_W = 20             // 10px each side
const TC_CELL_MAX_W = 240 + TC_PAD_W
const TC_ROW_H = 22
const TC_HEAD_H = 24
const TC_MIN_W = 340
const TC_MAX_W = 960

/**
 * Size for a table-type chart from the cells it actually displays (labels and
 * formatting applied by the caller). Up to 12 rows; body h as ChartCard uses it.
 */
export function fitTableChart(
  columns: string[],
  rows: Record<string, unknown>[],
  label: (col: string) => string,
  format: (value: unknown, col: string) => string,
): { w: number; h: number } {
  const sample = rows.slice(0, 200)
  let width = 4
  for (const col of columns) {
    let maxChars = 0
    for (const row of sample) {
      const len = format(row[col], col).length
      if (len > maxChars) maxChars = len
    }
    const head = label(col).length * TC_HEAD_CHAR_W + TC_PAD_W
    const cell = maxChars * TC_CELL_CHAR_W + TC_PAD_W
    width += Math.min(Math.max(head, TC_CELL_MAX_W), Math.max(head, cell, 40))
  }
  const visible = Math.min(rows.length, QUERY_MAX_VISIBLE_ROWS)
  return {
    w: clamp(Math.ceil(width), TC_MIN_W, TC_MAX_W),
    h: clamp(Math.ceil(TC_HEAD_H + visible * TC_ROW_H + 6), 110, 400),
  }
}
