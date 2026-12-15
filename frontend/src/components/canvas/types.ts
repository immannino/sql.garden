import type { Ref, ShallowRef } from 'vue'
import type { Rect } from '../../lib/canvasGeometry'

/** Live drag offset (canvas units) applied to `ids` until mouse-up commits it. */
export interface DragOffset { ids: ReadonlySet<string>; dx: number; dy: number }

/**
 * Viewport state shared with canvas children. Passed as a plain (non-reactive)
 * container of refs so that only the child that *reads* a ref re-renders when
 * it changes — Canvas.vue itself never re-renders on pan/zoom/drag/marquee.
 */
export interface CanvasView {
  pan: Ref<{ x: number; y: number }>
  zoom: Ref<number>
  marquee: Readonly<Ref<Rect | null>>
  dragOffset: ShallowRef<DragOffset | null>
}
