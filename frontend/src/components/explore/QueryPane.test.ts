// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import { clearResultsTableState } from '../../lib/resultsTable'

vi.mock('../../lib/env', () => ({ IS_DESKTOP: false }))
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ isReady: { value: true }, queryPreview: vi.fn() }) }))
vi.mock('../../composables/useSchemaCompletions', () => ({ useSchemaCompletions: () => ({ sqlSchema: { value: {} }, onServer: { value: false } }) }))
vi.mock('../../composables/useTables', () => ({ useTables: () => ({ refresh: vi.fn() }) }))
vi.mock('../../composables/useQueryFiles', () => ({ useQueryFiles: () => ({ files: { value: [] }, loaded: { value: false }, folder: { value: '' }, refresh: vi.fn(), save: vi.fn(), create: vi.fn() }) }))
vi.mock('../SqlEditor.vue', () => ({ default: { props: ['modelValue'], emits: ['update:modelValue', 'run', 'selection'], template: '<div />' } }))

const { default: QueryPane } = await import('./QueryPane.vue')
const { paneState, useExplore } = await import('../../composables/useExplore')
const { clearParamValues, loadParams, setParamValue, setParamValues, paneParams, tabParams } = await import('../../composables/useParams')

describe('QueryPane', () => {
  const writeText = vi.fn(async (_t: string) => {})

  beforeEach(() => {
    setActivePinia(createPinia())
    clearResultsTableState()
    writeText.mockClear()
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
  })

  it('uses shared ResultsTable for sorting, filtering, copying, and truncation notice', async () => {
    const explore = useExplore()
    explore.results['pane-1'] = {
      columns: ['id', 'name'],
      columnTypes: ['INTEGER', 'VARCHAR'],
      rows: [
        { id: 10, name: 'Bob' },
        { id: 2, name: 'Alice' },
      ],
      rowCount: 6000,
      durationMs: 4,
      truncated: true,
    }

    const w = mount(QueryPane, { props: { id: 'pane-1' } })
    await nextTick()

    // Type badges rendered
    expect(w.findAll('thead .col-type-badge').map((b) => b.text())).toEqual(['INT', 'TEXT'])

    // Click id header to sort ascending by value (2 before 10) + truncation notice
    await w.find('button.rt-sort-btn').trigger('click')
    expect(w.findAll('tbody tr').map((tr) => tr.find('td').text())).toEqual(['2', '10'])
    expect(w.find('.rt-trunc-notice').text()).toContain('Sorting the first 2 rows')

    // Click cell to copy
    await w.find('tbody td').trigger('click')
    expect(writeText).toHaveBeenCalledWith('2')

    // Toggle Pivot on and verify truncation notice + DuckDB PIVOT SQL copy
    paneState('pane-1').sql = 'SELECT id, name FROM users'
    await w.find('button.rt-pivot-btn').trigger('click')
    await nextTick()
    expect(w.find('.rt-trunc-notice').text()).toContain('Pivoting the first 2 rows of 6,000')
    await w.find('button.rt-pivot-sql-btn').trigger('click')
    expect(writeText).toHaveBeenLastCalledWith(expect.stringContaining('SELECT id, name FROM users'))
    expect(paneState('pane-1').sql).toBe('SELECT id, name FROM users')

    w.unmount()
  })

  it('emits add-to-log with SQL and pane params when Add to log is clicked', async () => {
    const { paneState } = await import('../../composables/useExplore')
    paneState('pane-log').sql = 'SELECT 1 AS ok'

    const w = mount(QueryPane, { props: { id: 'pane-log' } })
    await nextTick()

    const btn = w.findAll('button').find((b) => b.text() === 'Add to log')
    expect(btn).toBeTruthy()
    await btn!.trigger('click')
    expect(w.emitted('add-to-log')).toEqual([['SELECT 1 AS ok', undefined, 'pane:pane-log']])

    w.unmount()
  })

  it('hides Add to log in readonly (Dashboard) mode', async () => {
    const { paneState } = await import('../../composables/useExplore')
    paneState('pane-ro').sql = 'SELECT 1'

    const w = mount(QueryPane, { props: { id: 'pane-ro', readonly: true } })
    await nextTick()

    expect(w.findAll('button').find((b) => b.text() === 'Add to log')).toBeUndefined()
    w.unmount()
  })

  it('shows active tab filter overrides in ParamInputs and unlocks when cleared', async () => {
    localStorage.clear()
    loadParams('qp-override')
    const explore = useExplore()
    explore.load('qp-override')
    const tabId = explore.activeId.value
    paneState('query-1').sql = '-- param: region = US\nSELECT @region'
    setParamValue(paneParams('query-1'), 'region', 'CA')
    setParamValues(tabParams(tabId), { region: 'EU' })

    const w = mount(QueryPane, { props: { id: 'query-1' } })
    await nextTick()

    const input = w.find('.params input')
    expect((input.element as HTMLInputElement).value).toBe('EU')
    expect((input.element as HTMLInputElement).disabled).toBe(true)

    clearParamValues(tabParams(tabId))
    await nextTick()
    expect((input.element as HTMLInputElement).value).toBe('CA')
    expect((input.element as HTMLInputElement).disabled).toBe(false)

    w.unmount()
  })
})
