// Applies content-fit sizing (lib/autoSize) to the live canvas.
//
//   fitNewNode     — one node just created (MCP, toolbar): fit, but only into free space.
//   settleBatch    — many nodes just loaded together (samples, learn tracks): fit each
//                    and push the others from the same load so nothing overlaps.
//   query results  — when an auto-sized query finishes, grow to fit the result grid
//                    (free space only; nodes from a fresh load may push each other once).
//   fitMeasured    — a card reports its rendered content height (markdown).
//   fitToContent   — explicit "Fit to content": exact size, pushes neighbours, undoable.

import { sectionMembership, growSections } from '../lib/sectionGrow'
import { useSchemaStore, type CanvasNode } from '../stores/schema'
import { onQueryResult, useQueryResults, type NodeQueryResult } from './useQueryResults'
import {
  isAutoSized, fitOnCreate, fitQuerySql, fitQueryResults, clampToFreeSpace, pushNeighbors, chromeHeight,
  measureContentHeight, resolveOverlaps,
} from '../lib/autoSize'
import { getNodeCanvasBounds } from '../lib/canvasGeometry'

/** Matches QueryCard's TABLE_DISPLAY_CAP (rows rendered before the "showing N of M" notice). */
const TABLE_DISPLAY_CAP = 500
const EPS = 4

// Node ids from the most recent bulk load. For a short settling window they may
// push each other while their content (results, rendered notes) arrives; after
// that, the normal rule (grow into free space only, never move anything) applies.
const fresh = new Set<string>()
const SETTLE_MS = 10_000
let freshUntil = 0
const isFresh = (id: string) => Date.now() < freshUntil && fresh.has(id)

// Optional layout owner for the current load (sample section layouts): when set,
// fresh nodes don't push each other; the whole layout is recomputed instead.
let freshRelayout: (() => void) | null = null
let relayoutQueued = false
function scheduleRelayout() {
  if (!freshRelayout || relayoutQueued) return
  relayoutQueued = true
  queueMicrotask(() => { relayoutQueued = false; if (Date.now() < freshUntil) freshRelayout?.() })
}

// Cards that can measure their own content (e.g. table charts, which know their
// column labels and formatting) register here; "Fit to Content" asks them first.
const contentFitters = new Map<string, () => { w: number; h: number } | null>()

function bodySize(node: CanvasNode): { w: number; h: number } {
  const b = getNodeCanvasBounds(node)
  return { w: b.w, h: b.h - chromeHeight(node) }
}

function differs(a: { w: number; h: number }, b: { w: number; h: number }) {
  return Math.abs(a.w - b.w) > EPS || Math.abs(a.h - b.h) > EPS
}

export function useAutoSize() {
  const store = useSchemaStore()
  const find = (id: string) => store.nodes.find((n) => n.id === id)

  /**
   * Run a size change, then grow any section whose members no longer fit
   * (pushing sections it runs into). Membership is taken before the change.
   * Sample loads with a section layout own their sections, so they're skipped.
   */
  function keepInSections<T>(change: () => T): T {
    if (freshRelayout && Date.now() < freshUntil) return change()
    const membership = sectionMembership(store.nodes)
    const out = change()
    if (membership.size) {
      const { sizes, positions } = growSections(store.nodes, membership)
      if (positions.size) store.updatePositions(positions)
      for (const [id, { w, h }] of sizes) store.updateNodeSize(id, w, h)
    }
    return out
  }

  /** Apply `size` to a node; fresh-load nodes push their batch-mates, others stay in free space. */
  function grow(node: CanvasNode, want: { w: number; h: number }, mode: 'free' | 'fresh') {
    keepInSections(() => growNode(node, want, mode))
  }

  function growNode(node: CanvasNode, want: { w: number; h: number }, mode: 'free' | 'fresh') {
    const cur = bodySize(node)
    const target = { w: Math.max(cur.w, want.w), h: Math.max(cur.h, want.h) }
    if (!differs(target, cur)) return
    if (mode === 'fresh' && freshRelayout) {
      store.setAutoSize(node.id, target)
      scheduleRelayout()
    } else if (mode === 'fresh') {
      const moves = pushNeighbors(node, target, store.nodes, fresh)
      if (moves.size) store.updatePositions(moves)
      store.setAutoSize(node.id, target)
      separateFresh()
    } else {
      const fit = clampToFreeSpace(node, target, store.nodes)
      if (differs(fit, cur)) store.setAutoSize(node.id, fit)
    }
  }

  /** Fresh-load nodes may never overlap each other (sample layouts are hand-placed). */
  function separateFresh() {
    if (!fresh.size || Date.now() >= freshUntil) return
    const moves = resolveOverlaps(store.nodes, fresh)
    if (moves.size) store.updatePositions(moves)
  }

  /** Creation-time fit: a brand-new node may also shrink below its card default. */
  function applyCreationFit(id: string, mode: 'free' | 'fresh') {
    let node = find(id)
    if (!node || !isAutoSized(node)) return
    const fit = fitOnCreate(node)
    if (!fit) return
    const cur = bodySize(node)
    const target = { w: fit.w ?? cur.w, h: fit.h ?? cur.h }
    if (target.w < cur.w - EPS || target.h < cur.h - EPS) {
      store.setAutoSize(id, { w: Math.min(target.w, cur.w), h: Math.min(target.h, cur.h) })
      node = find(id)!
    }
    grow(node, target, mode)
  }

  function fitNewNode(id: string) {
    applyCreationFit(id, 'free')
  }

  /**
   * Lay out a freshly loaded set of nodes using their fitted sizes (reading order).
   * With `relayout`, sizes are fitted without pushing and `relayout` arranges
   * everything (now, and again whenever a node's size changes while settling).
   */
  function settleBatch(ids: string[], relayout?: () => void) {
    freshRelayout = relayout ?? null
    fresh.clear()
    for (const id of ids) fresh.add(id)
    freshUntil = Date.now() + SETTLE_MS
    const ordered = ids
      .map(find)
      .filter((n): n is CanvasNode => !!n && n.kind !== 'section')
      .sort((a, b) => a.y - b.y || a.x - b.x)
    for (const n of ordered) applyCreationFit(n.id, 'fresh')
    if (freshRelayout) freshRelayout()
    else separateFresh()
  }

  function onResult(id: string, r: NodeQueryResult) {
    const node = find(id)
    if (!node || node.kind !== 'query' || !isAutoSized(node) || !r.rows.length) return
    const capped = (r.totalRows ?? r.rows.length) > TABLE_DISPLAY_CAP
    // Within a load's settling window every node of that load stays movable,
    // so results arriving in any order still end up without overlaps.
    grow(node, fitQueryResults(r, { capped }), isFresh(id) ? 'fresh' : 'free')
  }

  /** A card measured its rendered content (markdown). Shrinks freely, grows into free space. */
  function fitMeasured(id: string, contentH: number) {
    const node = find(id)
    if (!node || !isAutoSized(node)) return
    const cur = bodySize(node)
    const h = Math.min(640, Math.max(60, Math.ceil(contentH)))
    if (Math.abs(h - cur.h) <= EPS) return
    if (h < cur.h) {
      store.setAutoSize(id, { h }) // shrinking never needs a section to grow
      if (isFresh(id)) scheduleRelayout()
    } else grow(node, { w: cur.w, h }, isFresh(id) ? 'fresh' : 'free')
  }

  /** A card computed the size its current data needs: grow into it (free space, or fresh-load push). */
  function fitToData(id: string, want: { w: number; h: number }) {
    const node = find(id)
    if (!node || !isAutoSized(node)) return
    grow(node, want, isFresh(id) ? 'fresh' : 'free')
  }

  /** Let a mounted card answer "Fit to Content" for its node. Returns an unregister function. */
  function registerContentFitter(id: string, fit: () => { w: number; h: number } | null): () => void {
    contentFitters.set(id, fit)
    return () => { if (contentFitters.get(id) === fit) contentFitters.delete(id) }
  }

  /** Explicit "Fit to content": exact size (may shrink), pushes neighbours, one undo step. */
  function fitToContent(id: string): boolean {
    const node = find(id)
    if (!node || node.kind === 'section' || node.viewMode === 'collapsed') return false
    let size: { w: number; h: number } | null = null
    const cur = bodySize(node)
    const own = contentFitters.get(id)?.() ?? null
    if (own) {
      size = own
    } else if (node.kind === 'query') {
      const sqlFit = fitQuerySql(node)
      const r = useQueryResults().results[id]
      if (r && !r.isRunning && !r.error && r.rows.length) {
        const resFit = fitQueryResults(r, { capped: (r.totalRows ?? r.rows.length) > TABLE_DISPLAY_CAP })
        size = { w: Math.max(sqlFit.w, resFit.w), h: Math.max(sqlFit.h, resFit.h) }
      } else {
        size = sqlFit
      }
    } else if (node.kind === 'markdown') {
      const el = document.querySelector<HTMLElement>(`[data-node-id="${CSS.escape(id)}"] .md-rendered`)
      if (el) size = { w: cur.w, h: Math.min(640, Math.max(60, Math.ceil(measureContentHeight(el)))) }
    } else {
      const fit = fitOnCreate(node)
      if (fit) size = { w: fit.w ?? cur.w, h: fit.h ?? cur.h }
    }
    if (!size) return false
    store.snapshot()
    const fitted = size
    keepInSections(() => {
      const moves = pushNeighbors(node, fitted, store.nodes)
      if (moves.size) store.updatePositions(moves)
      store.setAutoSize(id, fitted)
    })
    return true
  }

  return { fitNewNode, settleBatch, fitMeasured, fitToContent, onResult, fitToData, registerContentFitter, keepInSections }
}

/** Install the query-result listener once (App setup). Returns the unsubscribe function. */
export function installAutoSize(): () => void {
  const { onResult } = useAutoSize()
  return onQueryResult(onResult)
}
