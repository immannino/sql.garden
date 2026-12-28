// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { QueryNode } from '../stores/schema'

const exec = vi.hoisted(() => vi.fn(async (_sql: string) => {}))
const query = vi.hoisted(() => vi.fn(async () => ({ columns: ['n'], rows: [{ n: 1 }], rowCount: 1, durationMs: 1 })))
const queryPreview = vi.hoisted(() => vi.fn(async () => ({ columns: ['n'], rows: [{ n: 1 }], rowCount: 1, durationMs: 1, truncated: true })))
const exportData = vi.hoisted(() => vi.fn(async () => {}))

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ exec, query, queryPreview, getTableInfo: vi.fn() }) }))
vi.mock('../lib/exportData', () => ({ exportData }))
vi.mock('./SqlEditor.vue', () => ({ default: { props: ['modelValue'], emits: ['update:modelValue', 'run'], template: '<div />' } }))

const { default: QueryCard } = await import('./QueryCard.vue')
const { useSchemaStore } = await import('../stores/schema')
const { useQueryResults } = await import('../composables/useQueryResults')
const { loadParams, paramValues, setParamValue } = await import('../composables/useParams')
const { clearResultsTableState } = await import('../lib/resultsTable')

describe('QueryCard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    localStorage.clear()
    loadParams('qcard-test')
    clearResultsTableState()
  })

  it('migrates params on rename and updates DuckDB view on restoreHistory', async () => {
    const store = useSchemaStore()
    store.addQueryNode({
      id: 'q_old',
      name: 'q_old',
      x: 0,
      y: 0,
      sql: '-- param: x int = 1\nSELECT @x',
      isView: true,
      sqlHistory: [{ ts: Date.now(), sql: 'SELECT 99' }],
    })
    setParamValue('q_old', 'x', '7')
    const node = store.nodes[0] as QueryNode
    const w = mount(QueryCard, { props: { node }, global: { stubs: { teleport: true } } })

    // Restore history should update the DuckDB view
    await w.findAll('.card-tab').find((b) => b.text().includes('History'))!.trigger('click')
    await w.find('.history-restore').trigger('click')
    await flushPromises()
    expect(exec).toHaveBeenCalledWith('CREATE OR REPLACE VIEW "q_old" AS SELECT 99')

    // Rename should create new view before dropping old and migrate params
    exec.mockClear()
    await w.find('.card-name').trigger('dblclick')
    const input = w.find('.card-name-input')
    await input.setValue('q_new')
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(paramValues('q_new')).toEqual({ x: '7' })
    expect(paramValues('q_old')).toEqual({})
    expect(exec.mock.calls.map((c) => c[0])).toEqual([
      'CREATE OR REPLACE VIEW "q_new" AS SELECT 99',
      'DROP VIEW IF EXISTS "q_old"',
    ])
    w.unmount()
  })

  it('binds query variables and awaits exportData when exporting truncated results', async () => {
    const store = useSchemaStore()
    store.addQueryNode({
      id: 'q_exp',
      name: 'q_exp',
      x: 0,
      y: 0,
      sql: '-- param: n int\nSELECT @n AS v',
      isView: false,
    })
    setParamValue('q_exp', 'n', '5')
    useQueryResults().setResult('q_exp', { columns: ['v'], rows: [{ v: 5 }], totalRows: 5000, truncated: true, error: null, isRunning: false })
    const node = store.nodes[0] as QueryNode
    const w = mount(QueryCard, { props: { node }, global: { stubs: { teleport: true } } })
    await w.findAll('.card-tab').find((b) => b.text().includes('Results'))!.trigger('click')
    await w.findAll('.export-fmt-btn').find((b) => b.text() === 'CSV')!.trigger('click')
    await flushPromises()
    expect(query).toHaveBeenCalledWith('-- param: n int\nSELECT 5 AS v')
    expect(exportData).toHaveBeenCalledWith('csv', ['n'], [{ n: 1 }], 'q_exp')
    w.unmount()
  })

  it('shares results sort/hidden view state between inline Results tab and fullscreen, while exports include all columns', async () => {
    const store = useSchemaStore()
    store.addQueryNode({
      id: 'q_grid',
      name: 'q_grid',
      x: 0,
      y: 0,
      sql: 'SELECT a, b FROM t',
      isView: false,
    })
    useQueryResults().setResult('q_grid', {
      columns: ['a', 'b'],
      columnTypes: ['INTEGER', 'VARCHAR'],
      rows: [{ a: 10, b: 'ten' }, { a: 2, b: 'two' }],
      totalRows: 2,
      truncated: false,
      error: null,
      isRunning: false,
    })
    const node = store.nodes[0] as QueryNode
    const w = mount(QueryCard, { props: { node }, global: { stubs: { teleport: true } } })

    // Inline Results tab: sort ascending by `a` and hide column `b`
    await w.findAll('.card-tab').find((b) => b.text().includes('Results'))!.trigger('click')
    await w.find('.card-results button.rt-sort-btn').trigger('click')
    expect(w.findAll('.card-results tbody tr').map((tr) => tr.find('td').text())).toEqual(['2', '10'])

    await w.find('.card-results button.rt-eye-btn').trigger('click')
    const checkboxes = w.findAll('.rt-columns-menu input[type="checkbox"]')
    await checkboxes[1].setValue(false)
    expect(w.findAll('.card-results thead .col-name').map((c) => c.text())).toEqual(['a'])

    // Open fullscreen: same sorted order & hidden column are active
    await w.find('.expand-btn').trigger('click')
    expect(w.findAll('.qf-overlay thead .col-name').map((c) => c.text())).toEqual(['a'])
    expect(w.findAll('.qf-overlay tbody tr').map((tr) => tr.find('td').text())).toEqual(['2', '10'])

    // Export still exports ALL columns (both a and b)
    await w.findAll('.qf-overlay .export-fmt-btn').find((b) => b.text() === 'CSV')!.trigger('click')
    await flushPromises()
    expect(exportData).toHaveBeenCalledWith('csv', ['a', 'b'], [{ a: 10, b: 'ten' }, { a: 2, b: 'two' }], 'q_grid')

    w.unmount()
  })

  it('toggles Pivot view without altering node SQL and copies DuckDB PIVOT SQL', async () => {
    const writeText = vi.fn(async (_t: string) => {})
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })

    const store = useSchemaStore()
    store.addQueryNode({
      id: 'q_piv',
      name: 'q_piv',
      x: 0,
      y: 0,
      sql: 'SELECT region, amt FROM sales',
      isView: false,
    })
    useQueryResults().setResult('q_piv', {
      columns: ['region', 'amt'],
      columnTypes: ['VARCHAR', 'DOUBLE'],
      rows: [{ region: 'East', amt: 10 }, { region: 'East', amt: 15 }],
      totalRows: 5000,
      truncated: true,
      error: null,
      isRunning: false,
    })
    const node = store.nodes[0] as QueryNode
    const w = mount(QueryCard, { props: { node }, global: { stubs: { teleport: true } } })

    await w.findAll('.card-tab').find((b) => b.text().includes('Results'))!.trigger('click')
    await w.find('.card-results button.rt-pivot-btn').trigger('click')
    expect(w.find('.card-results .rt-trunc-notice').text()).toContain('Pivoting the first 2 rows of 5,000')
    expect(w.findAll('.card-results tbody tr')[0].findAll('td').map((td) => td.text())).toEqual(['East', '25'])

    await w.find('.card-results button.rt-pivot-sql-btn').trigger('click')
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('SELECT region, amt FROM sales'))
    // Never rewrites the user's SQL
    expect(node.sql).toBe('SELECT region, amt FROM sales')

    w.unmount()
  })

  it('runs a reading query when it appears, but not one that writes', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'r', name: 'r', x: 0, y: 0, sql: 'SELECT 1' })
    store.addQueryNode({ id: 'w', name: 'w', x: 0, y: 0, sql: 'INSERT INTO t VALUES (1)' })
    const { useAppReady } = await import('../composables/useAppReady')
    useAppReady().markAppReady()
    for (const node of store.nodes as QueryNode[]) mount(QueryCard, { props: { node }, global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(queryPreview.mock.calls.map((c) => (c as unknown[])[0])).toEqual(['SELECT 1'])
  })
})
