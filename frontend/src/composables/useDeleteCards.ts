// Deleting cards from the keyboard and menus. One card on the canvas goes at
// once (undo brings it back); more, a table, or anything from the document or
// its list asks first.

import { ref } from 'vue'
import { useSchemaStore } from '../stores/schema'
import { useSelection } from './useSelection'
import { useTableOps } from './useTableOps'

export interface PendingDelete {
  ids: string[]
  title: string
  detail: string
}

export function useDeleteCards() {
  const schemaStore = useSchemaStore()
  const { selectedIds } = useSelection()
  const { dropTable } = useTableOps()
  const pending = ref<PendingDelete | null>(null)

  function remove(ids: string[]) {
    const tables = schemaStore.nodes.filter((n) => ids.includes(n.id) && n.kind === 'table')
    schemaStore.removeNodes(ids)
    for (const t of tables) dropTable(t.id, t.name)
    selectedIds.value = new Set()
  }

  /** `ask`: confirm even one card. */
  function request(ids: Iterable<string>, ask = false) {
    if (pending.value) return
    const chosen = new Set(ids)
    const cards = schemaStore.nodes.filter((n) => chosen.has(n.id))
    if (!cards.length) return
    const tables = cards.filter((n) => n.kind === 'table').length
    const found = cards.map((n) => n.id)
    if (!ask && cards.length === 1 && !tables) return remove(found)
    pending.value = {
      ids: found,
      title: cards.length === 1 ? `Delete ${cards[0].name}?` : `Delete ${cards.length} items?`,
      detail: tables
        ? `Undo brings cards back, but not the data of ${tables === 1 ? 'an imported table' : 'imported tables'}.`
        : 'You can undo this.',
    }
  }

  function confirm() {
    const p = pending.value
    pending.value = null
    if (p) remove(p.ids)
  }

  const cancel = () => { pending.value = null }

  return { pending, request, confirm, cancel }
}
