// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const queryPreview = vi.fn(async (_sql: string) => ({ columns: ['n'], columnTypes: ['INTEGER'], rows: [{ n: 1 }], rowCount: 1, truncated: false }))
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview, isReady: { value: true } }) }))
vi.mock('../../composables/useAppReady', () => ({ useAppReady: () => ({ isAppReady: { value: true } }) }))
vi.mock('../../composables/useSchemaCompletions', () => ({ useSchemaCompletions: () => ({ sqlSchema: { value: {} } }) }))
vi.mock('../../../bindings/sql.garden/app', () => ({ QueryPreview: vi.fn(), QueryPreviewIn: vi.fn() }))
vi.mock('../ChartCard.vue', () => ({ default: { render: () => null } }))
vi.mock('../SqlEditor.vue', () => ({ default: { render: () => null } }))

const { default: NodePane } = await import('./NodePane.vue')
const { paneState } = await import('../../composables/useExplore')
const { useSchemaStore } = await import('../../stores/schema')
const { useQueryResults } = await import('../../composables/useQueryResults')

describe('NodePane', () => {
  it('refreshes a chart by running the query it reads, with no canvas card mounted', async () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.nodes = [
      { kind: 'query', id: 'q', name: 'sales', x: 0, y: 0, sql: 'SELECT 1 AS n', color: '#000' },
      { kind: 'chart', id: 'c', name: 'by_month', x: 0, y: 0, sourceId: 'q', sql: '', chartType: 'barY', xColumn: 'n', yColumn: 'n', color: '#000' },
    ] as any
    paneState('p').nodeId = 'c'
    const w = mount(NodePane, { props: { id: 'p', readonly: true } })
    await w.findAll('button').find((b) => b.text() === 'Refresh')!.trigger('click')
    await flushPromises()
    expect(queryPreview).toHaveBeenCalledWith('SELECT 1 AS n', undefined, undefined)
    expect(useQueryResults().results.q.rows).toEqual([{ n: 1 }])
  })

  it('leaves a query file to be run, then runs it on its own connection', async () => {
    setActivePinia(createPinia())
    queryPreview.mockClear()
    const connection = { catalog: 'prod', schema: '' }
    useSchemaStore().nodes = [
      { kind: 'query', id: 'queries/kill.sql', file: 'queries/kill.sql', name: 'kill', x: 0, y: 0, sql: 'DELETE FROM jobs', connection, color: '#000' },
    ] as any
    paneState('f').nodeId = 'queries/kill.sql'
    const w = mount(NodePane, { props: { id: 'f', readonly: true } })
    await flushPromises()
    expect(queryPreview).not.toHaveBeenCalled()
    await w.findAll('button').find((b) => b.text() === 'Refresh')!.trigger('click')
    await flushPromises()
    expect(queryPreview).toHaveBeenCalledWith('DELETE FROM jobs', undefined, connection)
  })
})
