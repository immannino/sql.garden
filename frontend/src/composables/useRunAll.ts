import { reactive } from 'vue'
import { isReadOnly } from '../lib/sqlText'
import type { CanvasNode } from '../stores/schema'

/**
 * Run All: rerun every query, inline chart and test on a canvas.
 *
 * Cards scrolled out of view are unmounted (viewport culling), so Run All
 * doesn't call into cards. It marks nodes stale; a mounted card reruns at
 * once, and a culled one reruns when it mounts again.
 */
const stale = reactive(new Set<string>())

/** Nodes Run All reruns. Ingest nodes write data, so they're left out. */
export function runnableIds(nodes: readonly CanvasNode[]): string[] {
  const kindOf = new Map(nodes.map((n) => [n.id, n.kind]))
  const ids: string[] = []
  for (const n of nodes) {
    if (n.kind === 'query' || n.kind === 'test') {
      if (n.sql.trim()) ids.push(n.id)
    } else if (n.kind === 'chart') {
      // Charts on a query rerun with it; charts on a data node re-read the table.
      if (n.sourceId ? kindOf.get(n.sourceId) === 'data' : n.sql.trim()) ids.push(n.id)
    }
  }
  return ids
}

/**
 * The nodes without those that write, for a Run All the app starts itself, as
 * after switching environments.
 */
export function readingNodes(nodes: readonly CanvasNode[]): CanvasNode[] {
  return nodes.filter((n) => (n.kind !== 'query' && n.kind !== 'test' && !(n.kind === 'chart' && !n.sourceId)) || isReadOnly(n.sql))
}

/** Marks the canvas's runnable nodes stale and returns how many. */
export function runAll(nodes: readonly CanvasNode[]): number {
  const ids = runnableIds(nodes)
  for (const id of ids) stale.add(id)
  return ids.length
}

/** Marks nodes to be run again, such as those reading a table that changed. */
export function markStale(ids: readonly string[]): void {
  for (const id of ids) stale.add(id)
}

export function isStale(id: string): boolean {
  return stale.has(id)
}

/** Clears a node's stale mark; true if it was stale (the card should run). */
export function takeStale(id: string): boolean {
  return stale.delete(id)
}
