// The card at the top of what Document view is showing, so the Layers list can
// follow along.

import { ref } from 'vue'

const currentCardId = ref<string | null>(null)

export function useDocumentPosition() {
  return { currentCardId }
}
