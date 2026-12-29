// The named view on screen for the active canvas, if it's one.

import { computed } from 'vue'
import { useSchemaStore } from '../stores/schema'
import { canvasViewMode } from './useCanvasView'

export function useActiveView() {
  const schemaStore = useSchemaStore()
  return computed(() => schemaStore.views.find((v) => v.id === canvasViewMode(schemaStore.activeCanvasId)))
}
