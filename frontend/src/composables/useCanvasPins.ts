import { reactive } from 'vue'

// Module-level: ids of nodes whose card must stay mounted regardless of
// viewport culling / level-of-detail (e.g. a QueryCard in fullscreen, whose
// overlay lives in a Teleport outside the canvas).
const pinned = reactive(new Set<string>())

export function useCanvasPins() {
  return {
    pinned,
    pin(id: string) { pinned.add(id) },
    unpin(id: string) { pinned.delete(id) },
  }
}
