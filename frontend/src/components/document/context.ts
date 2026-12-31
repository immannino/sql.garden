// What Document view shares with its (recursive) list of blocks.

import type { InjectionKey, Ref } from 'vue'
import type { OutlineTarget } from '../../lib/outline'
import type { DropLine } from '../../lib/dropLine'
import type { Side } from '../../lib/tileRows'
import type { CanvasView } from '../../stores/schema'

export type InsertKind = 'markdown' | 'query' | 'chart' | 'section'

export interface DocumentContext {
  highlightedId: Ref<string | null>
  skippedWriteIds: Ref<Set<string>>
  /** DuckDB is up, so queries and charts can be added. */
  ready: Ref<boolean>
  /** Off while the document is just being read. */
  editing: Ref<boolean>
  /** The card or section being dragged. */
  dragId: Ref<string | null>
  dropAt: Ref<OutlineTarget | null>
  /** The named view on screen; unset in the canvas's own document. */
  view: Ref<CanvasView | undefined>
  /** In a named view, the card the drag would land beside, above or below. */
  dropSide: Ref<{ id: string; side: Side; line: DropLine } | null>
  /** What the line is placed in. */
  column: Ref<HTMLElement | null>
  /** Widths of blocks while one is being resized. */
  draftWidths: Ref<Record<string, number>>
  startResize: (e: PointerEvent, ids: string[], spans: number[], index: number, columns: number) => void
  nudgeResize: (ids: string[], spans: number[], index: number, by: number) => void
  /** Takes a card out of the named view; it stays on the canvas. */
  removeFromView: (id: string) => void
  insert: (kind: InsertKind, target: OutlineTarget) => void
  addChart: (sourceId: string) => void
  /** Opens the Practice view at one exercise. */
  practice: (id: string) => void
}

export const documentContext: InjectionKey<DocumentContext> = Symbol('document')
