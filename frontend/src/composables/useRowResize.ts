// Dragging the right edge of a card in a view to resize it.

import { ref } from 'vue'
import { resizeInRow } from '../lib/tileRows'

export function useRowResize(commit: (widths: Record<string, number>) => void) {
  /** Widths while dragging, before they're saved. */
  const draft = ref<Record<string, number>>({})

  function start(e: PointerEvent, ids: string[], spans: number[], index: number, columns: number) {
    const row = (e.currentTarget as HTMLElement).closest<HTMLElement>('[data-row]')
    if (!row) return
    e.preventDefault()
    e.stopPropagation()
    const column = row.getBoundingClientRect().width / columns
    const from = e.clientX
    const move = (ev: PointerEvent) => {
      const next = resizeInRow(spans, index, spans[index] + (ev.clientX - from) / column)
      draft.value = Object.fromEntries(ids.map((id, i) => [id, next[i]]))
    }
    const end = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', end)
      if (Object.keys(draft.value).length) commit(draft.value)
      draft.value = {}
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', end)
  }

  /** The same with the arrow keys, one column at a time. */
  function nudge(ids: string[], spans: number[], index: number, by: number) {
    const next = resizeInRow(spans, index, spans[index] + by)
    commit(Object.fromEntries(ids.map((id, i) => [id, next[i]])))
  }

  return { draft, start, nudge }
}
