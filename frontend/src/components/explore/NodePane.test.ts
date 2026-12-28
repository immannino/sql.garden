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
const { default: ChartDrilldown } = await import('./ChartDrilldown.vue')
const { collectTabFilters } = await import('../../lib/exploreFilters')
const { paneState, useExplore } = await import('../../composables/useExplore')
const { loadParams, setParamValues, tabParams } = await import('../../composables/useParams')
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

  it('keeps filtered results scoped to the pane without overwriting canvas results', async () => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('node-pane-filter')
    queryPreview.mockClear()
    const explore = useExplore()
    explore.load('node-pane-filter')
    const tabId = explore.activeId.value
    const { results, setResult } = useQueryResults()
    setResult('q-region', { columns: ['n'], rows: [{ n: 'canvas' }], error: null, isRunning: false })
    useSchemaStore().nodes = [
      { kind: 'query', id: 'q-region', name: 'by_region', x: 0, y: 0, sql: '-- param: region = US\nSELECT @region AS n', color: '#000' },
    ] as any
    paneState('p-filter').nodeId = 'q-region'
    setParamValues(tabParams(tabId), { region: 'EU' })

    const w = mount(NodePane, { props: { id: 'p-filter', readonly: true } })
    await flushPromises()
    // Opening never runs the tab-filtered SQL
    expect(queryPreview).not.toHaveBeenCalled()

    await w.findAll('button').find((b) => b.text() === 'Refresh')!.trigger('click')
    await flushPromises()
    expect(queryPreview).toHaveBeenCalledWith("-- param: region = US\nSELECT 'EU' AS n", undefined, undefined)
    expect(results['q-region'].rows).toEqual([{ n: 'canvas' }])
    expect(explore.nodeResults['p-filter']?.rows).toEqual([{ n: 1 }])
    w.unmount()
  })

  it('forwards Filter tab from a canvas chart card drill-down popover', async () => {
    setActivePinia(createPinia())
    document.body.innerHTML = ''
    useSchemaStore().nodes = [
      { kind: 'query', id: 'q-chart', name: 'sales', x: 0, y: 0, sql: 'SELECT region, total FROM sales', color: '#000' },
      { kind: 'chart', id: 'c-chart', name: 'by_region', x: 0, y: 0, sourceId: 'q-chart', sql: '', chartType: 'barY', xColumn: 'region', yColumn: 'total', color: '#000' },
    ] as any
    paneState('p-chart').nodeId = 'c-chart'
    const tabFilters = collectTabFilters([{ paneId: 'q2', sql: '-- param: region text\nSELECT @region' }])

    const w = mount(NodePane, { props: { id: 'p-chart', readonly: true, tabFilters } })
    const drill = w.findComponent(ChartDrilldown)
    ;(drill.vm as unknown as { open: (ev: unknown) => void }).open({
      criteria: [{ column: 'region', value: 'EMEA' }],
      row: { region: 'EMEA', total: 5 },
      clientX: 40,
      clientY: 40,
      anchorEl: null,
    })
    await flushPromises()

    const filterBtn = [...document.body.querySelectorAll<HTMLButtonElement>('.drill-popover-btn')]
      .find((b) => b.textContent?.trim() === 'Filter tab')
    expect(filterBtn).toBeDefined()
    filterBtn!.click()
    await flushPromises()
    expect(w.emitted('filter-tab')).toEqual([[{ region: 'EMEA' }]])
    w.unmount()
  })
})
