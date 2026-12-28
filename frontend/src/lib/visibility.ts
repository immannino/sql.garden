// Cards and sections can be hidden from the canvas and from the document,
// separately. A hidden section hides what's in it.

import type { CanvasNode } from '../stores/schema'
import { descendants, sectionMembership } from './sectionGrow'

export interface Visibility {
  hideOnCanvas?: boolean
  hideInDocument?: boolean
}

export type ViewName = 'canvas' | 'document'

export const hideKey = (view: ViewName): keyof Visibility => (view === 'canvas' ? 'hideOnCanvas' : 'hideInDocument')

/** The flags that are set, for saving; nothing for a card that shows everywhere. */
export function visibility(node: Visibility): Visibility {
  const out: Visibility = {}
  if (node.hideOnCanvas === true) out.hideOnCanvas = true
  if (node.hideInDocument === true) out.hideInDocument = true
  return out
}

/** What a view leaves out: the hidden cards and sections, and all they hold. */
export function hiddenIds(nodes: readonly CanvasNode[], view: ViewName): Set<string> {
  const key = hideKey(view)
  const flagged = nodes.filter((n) => n[key])
  const out = new Set(flagged.map((n) => n.id))
  if (flagged.some((n) => n.kind === 'section')) {
    const membership = sectionMembership([...nodes])
    for (const n of flagged) for (const id of descendants(membership, n.id)) out.add(id)
  }
  return out
}
