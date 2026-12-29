// Where a view's menu is open: below its ⋯ button, or at a right-click.

import { ref } from 'vue'

export function useViewMenu() {
  const menu = ref<{ id: string; x: number; y: number } | null>(null)
  function openMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    e.stopPropagation()
    const from = e.type === 'contextmenu' ? null : (e.currentTarget as HTMLElement).getBoundingClientRect()
    menu.value = { id, x: Math.min(from ? from.left : e.clientX, window.innerWidth - 150), y: from ? from.bottom + 4 : e.clientY }
  }
  return { menu, openMenu, closeMenu: () => { menu.value = null } }
}
