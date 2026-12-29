import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useSchemaStore } from './schema'

const note = (id: string) => ({ id, name: id, x: 0, y: 0, content: '' })

beforeEach(() => setActivePinia(createPinia()))

describe('undo across canvases', () => {
  it('is one history: undo goes back to the canvas that changed', () => {
    const s = useSchemaStore()
    s.loadCanvases([{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }], 'b')
    s.addMarkdownNode(note('b1'))
    s.switchCanvas('a')
    s.addMarkdownNode(note('a1'))
    s.addNodeToCanvas('b', () => s.addMarkdownNode(note('b2')))
    expect(s.nextUndoCanvas()).toBe('b')
    s.undo()
    expect([s.activeCanvasId, s.nodes.map((n) => n.id)]).toEqual(['b', ['b1']])
    s.undo()
    expect([s.activeCanvasId, s.nodes.map((n) => n.id)]).toEqual(['a', []])
    s.redo()
    s.redo()
    expect(s.nodes.map((n) => n.id)).toEqual(['b1', 'b2'])
  })

  it('takes back closing, renaming and adding a canvas', () => {
    const s = useSchemaStore()
    s.loadCanvases([{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }], 'a')
    s.addMarkdownNode(note('a1'))
    s.renameCanvas('a', 'Errors')
    s.removeCanvas('a')
    s.addCanvas({ id: 'c', name: 'C' })
    s.undo()
    s.undo()
    expect(s.canvases.map((c) => c.name)).toEqual(['Errors', 'B'])
    expect(s.nodes.map((n) => n.id)).toEqual(['a1'])
    s.undo()
    expect(s.canvases[0].name).toBe('A')
    s.redo()
    s.redo()
    expect(s.canvases.map((c) => c.name)).toEqual(['B'])
  })

  it('takes a rename back, and leaves a view\'s name to its database', () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1' })
    s.renameNode('q', 'errors')
    s.undo()
    expect(s.nodes[0]).toMatchObject({ id: 'q', name: 'q' })
    s.redo()
    expect(s.nodes[0].id).toBe('errors')

    s.addQueryNode({ id: 'v', name: 'v', x: 0, y: 0, sql: 'SELECT 1', isView: true })
    s.renameNode('v', 'w')
    s.undo() // takes back adding it, not the rename
    expect(s.nodes.map((n) => n.id)).toEqual(['errors'])
  })

  it('keeps what was typed after the step being undone', () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1' })
    s.setNodeColor('q', '#000000')
    s.updateQuerySql('q', 'SELECT 2', true)
    s.undo()
    expect(s.nodes[0]).toMatchObject({ sql: 'SELECT 2' })
    expect(s.nodes[0].color).not.toBe('#000000')
  })

  it('still undoes a change to SQL that was not typed', () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1' })
    s.snapshot()
    s.updateQuerySql('q', 'SELECT 2')
    s.undo()
    expect(s.nodes[0]).toMatchObject({ sql: 'SELECT 1' })
  })

  it('copies a canvas, keeping the links between its cards', () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1', isView: true, file: 'queries/q.sql' })
    s.addChartNode({ id: 'c', name: 'c', x: 0, y: 0, sourceId: 'q', sql: '', chartType: 'barY', xColumn: '', yColumn: '' })
    const id = s.duplicateCanvas(s.activeCanvasId)!
    expect(s.activeCanvasId).toBe(id)
    expect(s.canvases.map((c) => c.name)).toEqual(['Main', 'Main copy'])
    const [query, chart] = s.nodes as any[]
    expect(query.id).not.toBe('q')
    expect(query).toMatchObject({ name: 'q', isView: false })
    expect(query.file).toBeUndefined()
    expect(chart.sourceId).toBe(query.id)
    s.undo()
    expect(s.canvases.map((c) => c.name)).toEqual(['Main'])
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

describe('named views', () => {
  it('are changed, undone and copied with their canvas', () => {
    const s = useSchemaStore()
    s.addMarkdownNode(note('a'))
    s.addMarkdownNode(note('b'))
    const v = s.createView('On-call', ['b', 'a'], { a: 'sql' })
    s.setViewCards(v, ['a'])
    s.setViewDisplay(v, 'a', 'result')
    s.undo()
    expect(s.views[0]).toMatchObject({ cards: ['a'], show: { a: 'sql' } })
    s.undo()
    expect(s.views[0].cards).toEqual(['b', 'a'])
    s.renameNode('a', 'intro')
    expect(s.views[0]).toMatchObject({ cards: ['b', 'intro'], show: { intro: 'sql' } })

    s.duplicateCanvas(s.activeCanvasId)
    const [first, second] = s.views[0].cards
    expect(s.nodes.map((n) => n.id)).toEqual([second, first])
    expect(s.views[0].show).toEqual({ [second]: 'sql' })

    s.removeView(v)
    expect(s.views).toEqual([])
    s.undo()
    expect(s.views).toHaveLength(1)
  })
})
