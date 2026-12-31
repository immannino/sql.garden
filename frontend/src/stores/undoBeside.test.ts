import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useSchemaStore } from './schema'

describe('what is undone along with cards', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('runs with the card step, both ways, every time', () => {
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'a', name: 'a', x: 0, y: 0, content: '' })
    store.resetHistory()
    const beside = { undo: vi.fn(), redo: vi.fn() }
    store.removeNode('a')
    store.alsoUndo(beside)
    store.undo()
    expect(store.nodes.map((n) => n.id)).toEqual(['a'])
    store.redo()
    expect(store.nodes).toHaveLength(0)
    store.undo()
    expect([beside.undo.mock.calls.length, beside.redo.mock.calls.length]).toEqual([2, 1])
  })
})
