// How cards are shown, saved with their layout: cards and sections can be
// hidden from the canvas and from the document, separately (a hidden section
// hides what's in it), and a query can show part of itself in the document.

import type { CanvasNode } from '../stores/schema'
import { descendants, sectionMembership } from './sectionGrow'

export interface Presentation {
  hideOnCanvas?: boolean
  hideInDocument?: boolean
  /** A query in the document: only its result, or only its SQL. Unset: both. */
  docDisplay?: DocDisplay
}

export type DocDisplay = 'result' | 'sql'

export type ViewName = 'canvas' | 'document'

export const hideKey = (view: ViewName): 'hideOnCanvas' | 'hideInDocument' =>
  view === 'canvas' ? 'hideOnCanvas' : 'hideInDocument'

/** The flags that are set, for saving; nothing for a card that shows everywhere. */
export function presentation(node: Presentation): Presentation {
  const out: Presentation = {}
  if (node.hideOnCanvas === true) out.hideOnCanvas = true
  if (node.hideInDocument === true) out.hideInDocument = true
  if (node.docDisplay === 'result' || node.docDisplay === 'sql') out.docDisplay = node.docDisplay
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
