// Explore tabs made of canvas cards: a template ships them as rows of node ids.
import { layout, pane, split, type Tree } from './paneTree'

export interface ExploreLayout { name: string; dashboard?: boolean; rows: string[][] }

/** Equal parts along one direction, as nested splits. */
function chain(parts: Tree[], dir: 'row' | 'column', newId: (prefix: string) => string): Tree {
  if (parts.length === 1) return parts[0]
  return { kind: 'split', id: newId('split'), dir, ratio: 1 / parts.length, a: parts[0], b: chain(parts.slice(1), dir, newId) }
}

/** The tree for rows of cards, and which card each pane shows. */
export function fromRows(rows: string[][], newId: (prefix: string) => string): { tree: Tree; cards: Record<string, string> } | undefined {
  const cards: Record<string, string> = {}
  const built = rows.filter((row) => row.length).map((row) => chain(row.map((nodeId) => {
    const id = newId('card')
    cards[id] = nodeId
    return pane(id, 'node')
  }), 'row', newId))
  return built.length ? { tree: chain(built, 'column', newId), cards } : undefined
}

/** Adds a pane by splitting the largest one along its longer side. */
export function addPane(tree: Tree, id: string, newId: (prefix: string) => string): Tree {
  // Screens are wider than tall, so a share of the width counts for more.
  const widest = layout(tree).panes.reduce((a, b) => (b.w * b.h > a.w * a.h ? b : a))
  return split(tree, widest.id, widest.w * 1.6 >= widest.h ? 'row' : 'column', pane(id, 'node'), newId('split'))
}
