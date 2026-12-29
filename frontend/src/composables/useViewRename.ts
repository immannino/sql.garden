// Which view's name is being typed: a new view starts that way.

import { ref } from 'vue'

const renamingViewId = ref<string | null>(null)

export function useViewRename() {
  return { renamingViewId }
}
