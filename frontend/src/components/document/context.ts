// What Document view shares with its (recursive) list of blocks.

import type { InjectionKey, Ref } from 'vue'
import type { OutlineTarget } from '../../lib/outline'
import type { CanvasView } from '../../stores/schema'

export type InsertKind = 'markdown' | 'query' | 'chart' | 'section'

export interface DocumentContext {
  highlightedId: Ref<string | null>
  skippedWriteIds: Ref<Set<string>>
  /** DuckDB is up, so queries and charts can be added. */
  ready: Ref<boolean>
  /** The card or section being dragged. */
  dragId: Ref<string | null>
  dropAt: Ref<OutlineTarget | null>
  /** The named view on screen; unset in the canvas's own document. */
  view: Ref<CanvasView | undefined>
  /** Takes a card out of the named view; it stays on the canvas. */
  removeFromView: (id: string) => void
  insert: (kind: InsertKind, target: OutlineTarget) => void
  addChart: (sourceId: string) => void
}

export const documentContext: InjectionKey<DocumentContext> = Symbol('document')
