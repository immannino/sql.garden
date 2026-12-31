import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const dropTable = vi.fn()
vi.mock('./useTableOps', () => ({ useTableOps: () => ({ dropTable }) }))

const { useDeleteCards } = await import('./useDeleteCards')
const { useSchemaStore } = await import('../stores/schema')

describe('useDeleteCards', () => {
  beforeEach(() => { setActivePinia(createPinia()); dropTable.mockClear() })

  const seed = () => {
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'a', name: 'a', x: 0, y: 0, content: '' })
    store.addMarkdownNode({ id: 'b', name: 'b', x: 0, y: 200, content: '' })
    store.addTable({ id: 't', name: 'orders', x: 0, y: 400, columns: [] })
    return store
  }

  it('asks about one card too, and cancelling keeps it', () => {
    const store = seed()
    const d = useDeleteCards()
    d.request(['b'])
    expect(d.pending.value?.title).toBe('Delete b?')
    d.cancel()
    expect(store.nodes).toHaveLength(3)
    d.request(['b'])
    d.confirm()
    expect(store.nodes.map((n) => n.id)).toEqual(['a', 't'])
  })

  it('asks before deleting several, or a table, and says how far undo goes with a table', () => {
    const store = seed()
    const d = useDeleteCards()
    d.request(['a', 't'])
    expect(d.pending.value?.detail).toContain('over 100 MB')
    expect(store.nodes).toHaveLength(3)
    d.confirm()
    expect(store.nodes.map((n) => n.id)).toEqual(['b'])
    expect(dropTable).toHaveBeenCalledWith('t', 'orders')
  })
})
