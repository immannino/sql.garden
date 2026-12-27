// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import ChartCard from './ChartCard.vue'
import type { ChartNode } from '../stores/schema'
import { useChartResults } from '../composables/useChartResults'
import { useSchemaStore } from '../stores/schema'

const queryPreview = vi.hoisted(() => vi.fn(async (_sql: string) => ({ columns: [], rows: [], rowCount: 0, durationMs: 0 })))
vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview }) }))
const isAppReady = vi.hoisted(() => ({ value: false }))
vi.mock('../composables/useAppReady', () => ({ useAppReady: () => ({ isAppReady }) }))

const SQL = 'SELECT 1'
function chart(over: Partial<ChartNode>): ChartNode {
  return { kind: 'chart', id: 'c', name: 'C', x: 0, y: 0, sourceId: null, sql: SQL, chartType: 'barY', xColumn: 'k', yColumn: 'v', color: '#000', w: 340, h: 180, ...over }
}

beforeEach(() => {
  setActivePinia(createPinia())
  // A cached result for the same SQL, so the card doesn't query on mount.
  useChartResults().setChartResult('c', { columns: ['k', 'v'], rows: [{ k: 'a', v: 1 }, { k: 'b', v: 2 }], error: null, isRunning: false, sql: `\n${SQL}` })
})

const placeholder = (over: Partial<ChartNode>) => mount(ChartCard, { props: { node: chart(over) } }).find('.chart-placeholder').exists()

describe('ChartCard', () => {
  it('asks for columns only when the chart type needs them', () => {
    expect(placeholder({ chartType: 'histogram', yColumn: '' })).toBe(false)
    expect(placeholder({ chartType: 'histogram', xColumn: '' })).toBe(true)
    expect(placeholder({ chartType: 'boxplot', xColumn: '' })).toBe(false)
    expect(placeholder({ chartType: 'boxplot', yColumn: '' })).toBe(true)
    expect(placeholder({ chartType: 'barY', yColumn: '' })).toBe(true)
  })

  it('offers image and data formats in one Export menu', async () => {
    const w = mount(ChartCard, { props: { node: chart({}) } })
    await w.find('.export-img-wrap button').trigger('click')
    expect(w.findAll('.export-img-menu > *').map((e) => e.text())).toEqual(['Image', 'PNG', 'SVG', 'Data', 'CSV', 'TSV', 'JSON', 'Markdown'])
    expect(w.find('.chart-footer button').exists()).toBe(false)
  })

  it('has no header actions in the preview window', () => {
    const w = mount(ChartCard, { props: { node: chart({ colorColumn: 'k' }), preview: true } })
    expect(w.findAll('.card-header button')).toHaveLength(0)
    w.unmount()
  })

  it('reuses cached inline results when app is ready', () => {
    queryPreview.mockClear()
    isAppReady.value = true
    const w = mount(ChartCard, { props: { node: chart({}) } })
    isAppReady.value = false
    expect(queryPreview).not.toHaveBeenCalled()
    w.unmount()
  })

  it('does not run a query file it charts', () => {
    queryPreview.mockClear()
    useSchemaStore().nodes = [{ kind: 'query', id: 'queries/a.sql', file: 'queries/a.sql', name: 'a', x: 0, y: 0, sql: 'DELETE FROM jobs', color: '#000' }] as any
    isAppReady.value = true
    mount(ChartCard, { props: { node: chart({ sourceId: 'queries/a.sql', sql: '' }) } })
    isAppReady.value = false
    expect(queryPreview).not.toHaveBeenCalled()
  })
})
