// The Explore tab's tiled layout: a tree of splits with panes at the leaves.
// Kept free of Vue so the layout rules can be tested on their own.

export type PaneView = 'query' | 'chart' | 'schema' | 'node' | 'files'
export type SplitDir = 'row' | 'column'
export type Direction = 'left' | 'right' | 'up' | 'down'

export interface Pane { kind: 'pane'; id: string; view: PaneView }
export interface Split { kind: 'split'; id: string; dir: SplitDir; ratio: number; a: Tree; b: Tree }
export type Tree = Pane | Split

/** A rectangle as fractions of the whole area, 0–1. */
export interface Rect { x: number; y: number; w: number; h: number }
export interface PaneRect extends Rect { id: string; view: PaneView }
export interface Divider { id: string; dir: SplitDir; at: Rect; within: Rect }

const MIN_RATIO = 0.1

export const pane = (id: string, view: PaneView): Pane => ({ kind: 'pane', id, view })

/** Where every pane and divider goes, panes in reading order of the tree. */
export function layout(tree: Tree): { panes: PaneRect[]; dividers: Divider[] } {
  const panes: PaneRect[] = []
  const dividers: Divider[] = []
  const walk = (t: Tree, r: Rect) => {
    if (t.kind === 'pane') { panes.push({ id: t.id, view: t.view, ...r }); return }
    if (t.dir === 'row') {
      const w = r.w * t.ratio
      walk(t.a, { ...r, w })
      walk(t.b, { ...r, x: r.x + w, w: r.w - w })
      dividers.push({ id: t.id, dir: t.dir, at: { x: r.x + w, y: r.y, w: 0, h: r.h }, within: r })
    } else {
      const h = r.h * t.ratio
      walk(t.a, { ...r, h })
      walk(t.b, { ...r, y: r.y + h, h: r.h - h })
      dividers.push({ id: t.id, dir: t.dir, at: { x: r.x, y: r.y + h, w: r.w, h: 0 }, within: r })
    }
  }
  walk(tree, { x: 0, y: 0, w: 1, h: 1 })
  return { panes, dividers }
}

function map(tree: Tree, fn: (t: Tree) => Tree): Tree {
  const t = tree.kind === 'split' ? { ...tree, a: map(tree.a, fn), b: map(tree.b, fn) } : tree
  return fn(t)
}

/** Splits a pane; the new one goes to the right of it or below it. */
export function split(tree: Tree, paneId: string, dir: SplitDir, added: Pane, splitId: string): Tree {
  return map(tree, (t) =>
    t.kind === 'pane' && t.id === paneId ? { kind: 'split', id: splitId, dir, ratio: 0.5, a: t, b: added } : t)
}

/** Removes a pane, giving its space to its neighbour. The last pane stays. */
export function close(tree: Tree, paneId: string): Tree {
  return map(tree, (t) => {
    if (t.kind !== 'split') return t
    if (t.a.kind === 'pane' && t.a.id === paneId) return t.b
    if (t.b.kind === 'pane' && t.b.id === paneId) return t.a
    return t
  })
}

/** Where a pane sat: the split it shared, and which node was on the other side. */
export interface Spot { pane: Pane; split: string; sibling: string; dir: SplitDir; ratio: number; first: boolean }

export function spotOf(tree: Tree, paneId: string): Spot | null {
  if (tree.kind !== 'split') return null
  for (const [mine, other, first] of [[tree.a, tree.b, true], [tree.b, tree.a, false]] as const) {
    if (mine.kind === 'pane' && mine.id === paneId) {
      return { pane: mine, split: tree.id, sibling: other.id, dir: tree.dir, ratio: tree.ratio, first }
    }
  }
  return spotOf(tree.a, paneId) ?? spotOf(tree.b, paneId)
}

/** Puts a closed pane back where it was, or null when that place is gone. */
export function restore(tree: Tree, spot: Spot): Tree | null {
  let found = false
  const out = map(tree, (t) => {
    if (found || t.id !== spot.sibling) return t
    found = true
    const [a, b] = spot.first ? [spot.pane, t] : [t, spot.pane]
    return { kind: 'split', id: spot.split, dir: spot.dir, ratio: spot.ratio, a, b }
  })
  return found ? out : null
}

export function setView(tree: Tree, paneId: string, view: PaneView): Tree {
  return map(tree, (t) => (t.kind === 'pane' && t.id === paneId ? { ...t, view } : t))
}

/** Trades two panes' places; each keeps what it shows. */
export function swap(tree: Tree, one: string, other: string): Tree {
  const panes = layout(tree).panes
  const a = panes.find((p) => p.id === one)
  const b = panes.find((p) => p.id === other)
  if (!a || !b) return tree
  return map(tree, (t) => {
    if (t.kind !== 'pane') return t
    if (t.id === one) return pane(b.id, b.view)
    return t.id === other ? pane(a.id, a.view) : t
  })
}

export function setRatio(tree: Tree, splitId: string, ratio: number): Tree {
  const clamped = Math.min(1 - MIN_RATIO, Math.max(MIN_RATIO, ratio))
  return map(tree, (t) => (t.kind === 'split' && t.id === splitId ? { ...t, ratio: clamped } : t))
}

/** The pane next to this one in a direction: the nearest that shares an edge's span. */
export function neighbor(panes: PaneRect[], paneId: string, dir: Direction): string | null {
  const from = panes.find((p) => p.id === paneId)
  if (!from) return null
  const horizontal = dir === 'left' || dir === 'right'
  const forward = dir === 'right' || dir === 'down'
  const start = (p: Rect) => (horizontal ? p.x : p.y)
  const size = (p: Rect) => (horizontal ? p.w : p.h)
  const cross = (p: Rect): [number, number] => (horizontal ? [p.y, p.y + p.h] : [p.x, p.x + p.w])
  const EPS = 1e-6
  let best: { id: string; gap: number; overlap: number } | null = null
  for (const p of panes) {
    if (p.id === paneId) continue
    const gap = forward ? start(p) - (start(from) + size(from)) : start(from) - (start(p) + size(p))
    const overlap = Math.min(cross(from)[1], cross(p)[1]) - Math.max(cross(from)[0], cross(p)[0])
    if (gap < -EPS || overlap <= EPS) continue
    if (!best || gap < best.gap - EPS || (Math.abs(gap - best.gap) <= EPS && overlap > best.overlap)) {
      best = { id: p.id, gap, overlap }
    }
  }
  return best?.id ?? null
}

/** Whether a saved value is a usable tree (it comes from localStorage). */
export function isTree(t: unknown): t is Tree {
  if (!t || typeof t !== 'object') return false
  const n = t as Partial<Split> & Partial<Pane>
  if (typeof n.id !== 'string') return false
  if (n.kind === 'pane') return n.view === 'query' || n.view === 'chart' || n.view === 'schema' || n.view === 'node' || n.view === 'files'
  return n.kind === 'split' && (n.dir === 'row' || n.dir === 'column') && typeof n.ratio === 'number' && isTree(n.a) && isTree(n.b)
}
