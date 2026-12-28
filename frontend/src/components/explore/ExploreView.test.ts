// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'

const queryPreview = vi.fn(async (sql: string) => ({
  columns: ['sql'],
  columnTypes: ['VARCHAR'],
  rows: [{ sql }],
  rowCount: 1,
  durationMs: 1,
  truncated: false,
}))

vi.mock('../../lib/env', () => ({ IS_DESKTOP: false }))
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview, isReady: { value: true } }) }))

const { default: ExploreView } = await import('./ExploreView.vue')
const { useExplore } = await import('../../composables/useExplore')
const { loadParams, paramValues, setParamValues, tabParams } = await import('../../composables/useParams')
const { useSchemaStore } = await import('../../stores/schema')
const { useQueryResults } = await import('../../composables/useQueryResults')

const STUBS = { QueryPane: true, SchemaPane: true, ChartPane: true, NodePane: true, FilesPane: true }

describe('ExploreView', () => {
  beforeEach(() => {
    localStorage.clear()
    queryPreview.mockClear()
    setActivePinia(createPinia())
    const { results } = useQueryResults()
    for (const k of Object.keys(results)) delete results[k]
  })

  it('renders a saved files pane in dashboard mode on web without crashing', async () => {
    localStorage.setItem('explore:v1:web-files', JSON.stringify({
      tabs: [{ id: 't1', name: 'Dash', tree: { kind: 'pane', id: 'f1', view: 'files' }, dashboard: true }],
      active: 't1',
      states: {},
    }))
    const w = mount(ExploreView, {
      props: { workspaceKey: 'web-files' },
      global: { stubs: STUBS },
    })
    await nextTick()
    expect(w.find('header .title').text()).toBe('Query files')
    w.unmount()
  })

  it('does not cancel a single pane when Ctrl+B x is pressed', async () => {
    localStorage.setItem('explore:v1:single-pane', JSON.stringify({
      tabs: [{ id: 't1', name: 'One', tree: { kind: 'pane', id: 'q1', view: 'query' }, dashboard: false }],
      active: 't1',
      states: {},
    }))
    const w = mount(ExploreView, {
      props: { workspaceKey: 'single-pane' },
      global: { stubs: STUBS },
    })
    const explore = useExplore()
    explore.every['q1'] = 30
    window.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyB', key: 'b', ctrlKey: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyX', key: 'x' }))
    await nextTick()
    expect(explore.every['q1']).toBe(30)
    w.unmount()
  })

  it('shows a shared filter bar in dashboard mode, reruns only affected panes on Apply, and resets cleanly', async () => {
    loadParams('dash-filters')
    setParamValues(tabParams('t1'), { region: 'APAC' })
    localStorage.setItem('explore:v1:dash-filters', JSON.stringify({
      tabs: [
        {
          id: 't1',
          name: 'Dash',
          dashboard: true,
          tree: {
            kind: 'split',
            id: 's1',
            dir: 'row',
            ratio: 0.5,
            a: {
              kind: 'split',
              id: 's2',
              dir: 'column',
              ratio: 0.5,
              a: { kind: 'pane', id: 'q1', view: 'query' },
              b: { kind: 'pane', id: 'q2', view: 'query' },
            },
            b: {
              kind: 'split',
              id: 's3',
              dir: 'column',
              ratio: 0.5,
              a: { kind: 'pane', id: 'q3', view: 'query' },
              b: { kind: 'pane', id: 'q4', view: 'query' },
            },
          },
        },
        { id: 't2', name: 'Other', dashboard: false, tree: { kind: 'pane', id: 'q5', view: 'query' } },
      ],
      active: 't1',
      states: {
        q1: { sql: '-- param: region = US\nSELECT * FROM a WHERE region = @region' },
        q2: { sql: '-- param: region = US\n-- param: limit int = 5\nSELECT * FROM b WHERE region = @region LIMIT @limit' },
        q3: { sql: '-- param: status = open\nSELECT * FROM c WHERE status = @status' },
        q4: { sql: 'SELECT 1' },
        q5: { sql: '-- param: region = US\nSELECT @region' },
      },
    }))

    const w = mount(ExploreView, {
      props: { workspaceKey: 'dash-filters' },
      global: { stubs: STUBS },
    })
    await flushPromises()

    // Never runs on open (even with saved filter values)
    expect(queryPreview).not.toHaveBeenCalled()
    expect(w.find('.filter-bar').exists()).toBe(true)
    expect(w.findAll('.filter-name').map((n) => n.text())).toEqual(['region', 'limit', 'status'])

    // Switching tabs never runs anything
    const explore = useExplore()
    explore.selectTab('t2')
    await flushPromises()
    expect(queryPreview).not.toHaveBeenCalled()
    explore.selectTab('t1')
    await flushPromises()
    expect(queryPreview).not.toHaveBeenCalled()

    // Typing a value with quotes never runs until Apply
    const regionInput = w.find('input[aria-label="region"]')
    await regionInput.setValue("O'Brien")
    expect(queryPreview).not.toHaveBeenCalled()

    // Apply reruns ONLY panes using region (q1 and q2), binding safely through bindParams
    await w.findAll('.filter-bar button').find((b) => b.text() === 'Apply')!.trigger('click')
    await flushPromises()
    expect(queryPreview.mock.calls.map((c) => c[0])).toEqual([
      "-- param: region = US\nSELECT * FROM a WHERE region = 'O''Brien'",
      "-- param: region = US\n-- param: limit int = 5\nSELECT * FROM b WHERE region = 'O''Brien' LIMIT 5",
    ])

    // Changing only status reruns ONLY q3 (not q1, q2, or q4)
    queryPreview.mockClear()
    await w.find('input[aria-label="status"]').setValue('closed')
    await w.findAll('.filter-bar button').find((b) => b.text() === 'Apply')!.trigger('click')
    await flushPromises()
    expect(queryPreview.mock.calls.map((c) => c[0])).toEqual([
      "-- param: status = open\nSELECT * FROM c WHERE status = 'closed'",
    ])

    // Reset clears filters and reruns affected panes back to their SQL defaults
    queryPreview.mockClear()
    await w.findAll('.filter-bar button').find((b) => b.text() === 'Reset')!.trigger('click')
    await flushPromises()
    expect(paramValues(tabParams('t1'))).toEqual({})
    expect(queryPreview.mock.calls.map((c) => c[0])).toEqual([
      "-- param: region = US\nSELECT * FROM a WHERE region = 'US'",
      "-- param: region = US\n-- param: limit int = 5\nSELECT * FROM b WHERE region = 'US' LIMIT 5",
      "-- param: status = open\nSELECT * FROM c WHERE status = 'open'",
    ])

    w.unmount()
  })

  it('never runs write queries or unrun query files on Apply, and scopes NodePane results away from canvas', async () => {
    loadParams('safety-filters')
    const store = useSchemaStore()
    store.nodes = [
      { kind: 'query', id: 'card-sales', name: 'sales', x: 0, y: 0, sql: '-- param: region = US\nSELECT * FROM sales WHERE region = @region', color: '#000' },
      { kind: 'query', id: 'queries/prod.sql', file: 'queries/prod.sql', name: 'prod', x: 0, y: 0, sql: 'SELECT * FROM prod WHERE region = @region', color: '#000' },
    ] as any
    const { results: canvasResults, setResult } = useQueryResults()
    setResult('card-sales', { columns: ['r'], rows: [{ r: 'US' }], error: null, isRunning: false })

    localStorage.setItem('explore:v1:safety-filters', JSON.stringify({
      tabs: [{
        id: 't1',
        name: 'Safe',
        dashboard: false,
        tree: {
          kind: 'split',
          id: 's1',
          dir: 'row',
          ratio: 0.5,
          a: {
            kind: 'split',
            id: 's2',
            dir: 'column',
            ratio: 0.5,
            a: { kind: 'pane', id: 'q-write', view: 'query' },
            b: { kind: 'pane', id: 'q-file', view: 'query' },
          },
          b: {
            kind: 'split',
            id: 's3',
            dir: 'column',
            ratio: 0.5,
            a: { kind: 'pane', id: 'n-sales', view: 'node' },
            b: { kind: 'pane', id: 'n-file', view: 'node' },
          },
        },
      }],
      active: 't1',
      states: {
        'q-write': { sql: 'DELETE FROM orders WHERE region = @region' },
        'q-file': { sql: 'SELECT * FROM audit WHERE region = @region', file: 'queries/audit.sql', base: 'SELECT * FROM audit WHERE region = @region' },
        'n-sales': { nodeId: 'card-sales' },
        'n-file': { nodeId: 'queries/prod.sql' },
      },
    }))

    const w = mount(ExploreView, {
      props: { workspaceKey: 'safety-filters' },
      global: { stubs: STUBS },
    })
    await flushPromises()

    await w.find('input[aria-label="region"]').setValue('EU')
    await w.findAll('.filter-bar button').find((b) => b.text() === 'Apply')!.trigger('click')
    await flushPromises()

    // Only n-sales ran; write query and both unrun query files were skipped
    expect(queryPreview).toHaveBeenCalledTimes(1)
    expect(queryPreview.mock.calls[0][0]).toBe("-- param: region = US\nSELECT * FROM sales WHERE region = 'EU'")

    // Canvas shared result was NOT overwritten; filtered result is pane-scoped
    expect(canvasResults['card-sales'].rows).toEqual([{ r: 'US' }])
    const explore = useExplore()
    expect(explore.nodeResults['n-sales']?.rows).toEqual([
      { sql: "-- param: region = US\nSELECT * FROM sales WHERE region = 'EU'" },
    ])

    // Reset clears the pane-scoped override so the canvas result shows again without extra queries
    queryPreview.mockClear()
    await w.findAll('.filter-bar button').find((b) => b.text() === 'Reset')!.trigger('click')
    await flushPromises()
    expect(explore.nodeResults['n-sales']).toBeUndefined()
    expect(canvasResults['card-sales'].rows).toEqual([{ r: 'US' }])
    expect(queryPreview).not.toHaveBeenCalled()

    w.unmount()
  })
})
