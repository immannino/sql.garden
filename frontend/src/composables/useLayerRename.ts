// Which row in Layers is being renamed; the context menu starts it too.

import { ref } from 'vue'

const renamingId = ref<string | null>(null)

export function useLayerRename() {
  return { renamingId }
}
