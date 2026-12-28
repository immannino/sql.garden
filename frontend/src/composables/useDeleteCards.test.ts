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

  it('deletes a single card at once, unless asked to check', () => {
    const store = seed()
    const d = useDeleteCards()
    d.request(['a'])
    expect(d.pending.value).toBeNull()
    expect(store.nodes.map((n) => n.id)).toEqual(['b', 't'])
    d.request(['b'], true)
    expect(d.pending.value?.title).toBe('Delete b?')
    d.cancel()
    expect(store.nodes).toHaveLength(2)
  })

  it('asks before deleting several, or a table, and says what undo cannot bring back', () => {
    const store = seed()
    const d = useDeleteCards()
    d.request(['a', 't'])
    expect(d.pending.value?.detail).toContain('not the data')
    expect(store.nodes).toHaveLength(3)
    d.confirm()
    expect(store.nodes.map((n) => n.id)).toEqual(['b'])
    expect(dropTable).toHaveBeenCalledWith('t', 'orders')
  })
})
