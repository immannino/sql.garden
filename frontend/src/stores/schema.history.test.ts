import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useSchemaStore } from './schema'

const note = (id: string) => ({ id, name: id, x: 0, y: 0, content: '' })

beforeEach(() => setActivePinia(createPinia()))

describe('undo across canvases', () => {
  it('leaves this canvas\'s history alone when a card is added to another', () => {
    const s = useSchemaStore()
    s.loadCanvases([{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }], 'b')
    s.addMarkdownNode(note('b1'))
    s.switchCanvas('a')
    s.addMarkdownNode(note('a1'))
    s.addNodeToCanvas('b', () => s.addMarkdownNode(note('b2')))
    s.undo()
    expect(s.nodes).toEqual([])
    s.redo()
    expect(s.nodes.map((n) => n.id)).toEqual(['a1'])
    expect(s.canvases.find((c) => c.id === 'b')!.nodes.map((n) => n.id)).toEqual(['b1', 'b2'])
  })
})

describe('duplicate', () => {
  it('gives copies made together their own ids', () => {
    const s = useSchemaStore()
    s.addMarkdownNode(note('one'))
    s.addMarkdownNode(note('two'))
    const ids = ['one', 'two', 'one'].map((id) => s.duplicateNode(id))
    expect(new Set(ids).size).toBe(3)
  })
})

describe('removing several', () => {
  it('is one undo step, and nothing to remove is none', () => {
    const s = useSchemaStore()
    s.addMarkdownNode(note('one'))
    s.addMarkdownNode(note('two'))
    s.removeNodes(['one', 'two'])
    s.removeNode('one')
    s.undo()
    expect(s.nodes.map((n) => n.id)).toEqual(['one', 'two'])
  })
})
