// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, vi } from 'vitest'
import { nextTick } from 'vue'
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

  it('does not make marks clickable unless drillable is enabled (Explore only)', async () => {
    const w = mount(ChartCard, { props: { node: chart({ chartType: 'barY' }) } })
    await nextTick()
    expect(w.findAll('[data-drill-mark]')).toHaveLength(0)
    w.unmount()
  })

  it('emits markClick for barY, barX, pie, donut, cell, and dot when drillable, and skips other types', async () => {
    const rows = [
      { k: '2025-01-31', v: 10, g: 'north' },
      { k: '2025-02-28', v: 20, g: 'south' },
    ]
    const data = { columns: ['k', 'v', 'g'], rows, error: null, isRunning: false }

    const cases: Array<{ chartType: ChartNode['chartType']; xColumn: string; yColumn: string; expected: Array<{ column: string; value: unknown }> }> = [
      { chartType: 'barY', xColumn: 'k', yColumn: 'v', expected: [{ column: 'k', value: '2025-01-31' }] },
      { chartType: 'barX', xColumn: 'v', yColumn: 'g', expected: [{ column: 'g', value: 'north' }] },
      { chartType: 'pie', xColumn: 'g', yColumn: 'v', expected: [{ column: 'g', value: 'north' }] },
      { chartType: 'donut', xColumn: 'g', yColumn: 'v', expected: [{ column: 'g', value: 'north' }] },
      { chartType: 'cell', xColumn: 'k', yColumn: 'g', expected: [{ column: 'k', value: '2025-01-31' }, { column: 'g', value: 'north' }] },
      // dot converts date-like strings to Dates for Plot, but drill-down keeps the original raw string.
      { chartType: 'dot', xColumn: 'k', yColumn: 'v', expected: [{ column: 'k', value: '2025-01-31' }, { column: 'v', value: 10 }] },
    ]

    for (const c of cases) {
      const w = mount(ChartCard, {
        props: { node: chart({ chartType: c.chartType, xColumn: c.xColumn, yColumn: c.yColumn }), data, preview: true, drillable: true },
      })
      await nextTick()
      const marks = w.findAll('[data-drill-mark]')
      expect(marks.length, c.chartType).toBe(2)
      marks[0].element.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 12, clientY: 34 }))
      const emitted = w.emitted('markClick')
      expect(emitted, c.chartType).toHaveLength(1)
      expect((emitted![0][0] as any).criteria, c.chartType).toEqual(c.expected)
      w.unmount()
    }

    for (const unsupported of ['lineY', 'areaY', 'histogram'] as const) {
      const w = mount(ChartCard, {
        props: { node: chart({ chartType: unsupported, xColumn: 'k', yColumn: 'v' }), data, preview: true, drillable: true },
      })
      await nextTick()
      expect(w.findAll('[data-drill-mark]'), unsupported).toHaveLength(0)
      w.unmount()
    }
  })
})
