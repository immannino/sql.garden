import { getNodeCanvasBounds } from './canvasGeometry'
import { reportOutline } from './report'
import { isReadOnly } from './sqlText'
import type { CanvasNode, ChartNode, QueryNode, SectionNode, TestNode } from '../stores/schema'

export interface DocumentSection {
  section: SectionNode | null
  nodes: CanvasNode[]
}

export type DocumentRunnableNode = QueryNode | ChartNode | TestNode

/**
 * Cards for Document view in reading order (sections with their members, and
 * loose nodes around them). With `manual`, in array order (canvas.yml
 * `order:`); otherwise by position, ties keeping array order.
 */
export function documentOutline(nodes: readonly CanvasNode[], manual = false): DocumentSection[] {
  return reportOutline(nodes, manual)
}

/**
 * Canvas position for a card appended to the end of a document log.
 *
 * Placed strictly below every existing node and section (beyond report.ts's
 * ROW_TOLERANCE of 60px), so both `reportOutline` reading order and the
 * `nodes` array order (`canvas.yml` `order:`) put the new card last.
 */
export function appendPosition(nodes: readonly CanvasNode[]): { x: number; y: number } {
  if (!nodes.length) return { x: 60, y: 60 }

  let maxBottom = -Infinity
  let maxY = -Infinity
  let minCardX = Infinity
  let minAnyX = Infinity

  for (const n of nodes) {
    const b = getNodeCanvasBounds(n)
    if (b.y + b.h > maxBottom) maxBottom = b.y + b.h
    if (b.y > maxY) maxY = b.y
    if (b.x < minAnyX) minAnyX = b.x
    if (n.kind !== 'section' && b.x < minCardX) minCardX = b.x
  }

  const x = Number.isFinite(minCardX) ? minCardX : (Number.isFinite(minAnyX) ? minAnyX : 60)
  const y = Math.max(maxBottom + 40, maxY + 80)
  return { x: Math.round(x), y: Math.round(y) }
}

/**
 * Nodes eligible for "Run all in order", flattened top to bottom in document
 * order. Query-linked charts update automatically when their source query runs,
 * so only queries, inline charts, data-linked charts, and tests are listed.
 * Ingest nodes write data and are excluded.
 */
export function documentRunnableNodes(nodes: readonly CanvasNode[], manual = false): DocumentRunnableNode[] {
  const byId = new Map(nodes.map((n) => [n.id, n]))
  const out: DocumentRunnableNode[] = []

  for (const block of documentOutline(nodes, manual)) {
    for (const n of block.nodes) {
      if (n.kind === 'query' || n.kind === 'test') {
        if (n.sql.trim()) out.push(n)
      } else if (n.kind === 'chart') {
        if (n.sourceId) {
          const src = byId.get(n.sourceId)
          if (src?.kind === 'data') out.push(n)
        } else if (n.sql.trim()) {
          out.push(n)
        }
      }
    }
  }
  return out
}

/** Whether a runnable document node only reads data and is safe for "Run all in order". */
export function isRunnableReadOnly(node: DocumentRunnableNode, nodes: readonly CanvasNode[]): boolean {
  if (node.kind === 'chart' && node.sourceId) {
    const src = nodes.find((n) => n.id === node.sourceId)
    return src?.kind === 'data'
  }
  return isReadOnly(node.sql)
}

/** Splits runnable nodes (in document order) into read-only ones to run and writes to skip. */
export function partitionReadOnly(nodes: readonly CanvasNode[], manual = false): {
  toRun: DocumentRunnableNode[]
  skipped: DocumentRunnableNode[]
} {
  const toRun: DocumentRunnableNode[] = []
  const skipped: DocumentRunnableNode[] = []
  for (const n of documentRunnableNodes(nodes, manual)) {
    if (isRunnableReadOnly(n, nodes)) toRun.push(n)
    else skipped.push(n)
  }
  return { toRun, skipped }
}
