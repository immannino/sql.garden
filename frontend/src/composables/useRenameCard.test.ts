// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const exec = vi.fn()
const renameTable = vi.fn()
vi.mock('./useDuckDB', () => ({ useDuckDB: () => ({ exec }) }))
vi.mock('./useTableOps', () => ({ useTableOps: () => ({ renameTable }) }))
vi.mock('./useServerTables', () => ({ dropServerTable: vi.fn() }))
vi.mock('../../bindings/sql.garden/app', () => ({ DeleteTableData: vi.fn(), SaveTableData: vi.fn() }))

const { useRenameCard } = await import('./useRenameCard')
const { useSchemaStore } = await import('../stores/schema')

describe('renameCard', () => {
  beforeEach(() => { setActivePinia(createPinia()); exec.mockClear(); renameTable.mockClear() })

  it('keeps a chart linked to the query it was renamed under', async () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1' })
    s.addChartNode({ id: 'c', name: 'c', x: 0, y: 0, sourceId: 'q', sql: '', chartType: 'barY', xColumn: '', yColumn: '' })
    expect(await useRenameCard().renameCard(s.nodes[0], 'errors')).toBe('')
    expect(s.nodes[0].id).toBe('errors')
    expect((s.nodes[1] as any).sourceId).toBe('errors')
    s.undo()
    expect((s.nodes[1] as any).sourceId).toBe('q')
  })

  it('refuses a name another card has', async () => {
    const s = useSchemaStore()
    s.addMarkdownNode({ id: 'a', name: 'a', x: 0, y: 0, content: '' })
    s.addMarkdownNode({ id: 'b', name: 'b', x: 0, y: 0, content: '' })
    expect(await useRenameCard().renameCard(s.nodes[0], 'b')).toContain('already')
    expect(s.nodes[0].name).toBe('a')
  })

  it("renames a view and a table where they're stored", async () => {
    const s = useSchemaStore()
    s.addQueryNode({ id: 'v', name: 'v', x: 0, y: 0, sql: 'SELECT 1', isView: true })
    s.addTable({ id: 't', name: 'orders', x: 0, y: 0, columns: [] })
    await useRenameCard().renameCard(s.nodes[0], 'w')
    expect(exec.mock.calls.map((c) => c[0])).toEqual(['CREATE OR REPLACE VIEW "w" AS SELECT 1', 'DROP VIEW IF EXISTS "v"'])
    await useRenameCard().renameCard(s.nodes[1], 'sales')
    expect(renameTable).toHaveBeenCalledWith('t', 'orders', 'sales')
  })
})
