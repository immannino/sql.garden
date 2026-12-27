// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import { nextTick } from 'vue'
import ChartPreviewModal from './ChartPreviewModal.vue'
import { useSchemaStore, type ChartNode } from '../stores/schema'
import { useChartPanel } from '../composables/useChartPanel'
import { useChartResults } from '../composables/useChartResults'

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview: vi.fn() }) }))

// The preview draws with the real ChartCard; a stub that shows the type is enough here.
const stubs = {
  teleport: true,
  SqlEditor: true,
  ChartCard: { props: ['node', 'preview'], template: '<div class="card-stub" :data-type="node.chartType" :data-id="node.id" />' },
}

function chart(): ChartNode {
  return { kind: 'chart', id: 'c1', name: 'Sales', x: 10, y: 20, sourceId: null, sql: 'SELECT 1 AS k, 2 AS v', chartType: 'barY', xColumn: 'k', yColumn: 'v', color: '#000', w: 340, h: 180 }
}

let store: ReturnType<typeof useSchemaStore>
const panel = useChartPanel()
const results = useChartResults()

beforeEach(() => {
  setActivePinia(createPinia())
  store = useSchemaStore()
  store.addChartNode(chart())
  store.resetHistory()
  results.setChartResult('c1', { columns: ['k', 'v'], rows: [{ k: 1, v: 2 }], error: null, isRunning: false })
  panel.closePanel()
  panel.openPreview('c1')
})

const mounted: Array<ReturnType<typeof mount>> = []
function mountModal() {
  const w = mount(ChartPreviewModal, { global: { stubs } })
  mounted.push(w)
  return w
}

afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

const stored = () => store.nodes.find((n) => n.id === 'c1') as ChartNode
async function pick(w: ReturnType<typeof mount>, label: string) {
  await w.findAll('.ct-pill').find((b) => b.attributes('title') === label)!.trigger('click')
}

describe('ChartPreviewModal', () => {
  it('previews a draft and leaves the chart alone until Apply', async () => {
    const w = mountModal()
    expect(w.find('.card-stub').attributes('data-id')).toBe('c1__preview')
    expect(results.chartResults['c1__preview']?.rows).toHaveLength(1)

    await pick(w, 'Line')
    expect(w.find('.card-stub').attributes('data-type')).toBe('lineY')
    expect(stored().chartType).toBe('barY')
    expect(w.find('.cpm-dirty').exists()).toBe(true)

    await w.findAll('.cpm-btn').find((b) => b.text() === 'Apply')!.trigger('click')
    expect(stored().chartType).toBe('lineY')
    expect(stored().x).toBe(10) // position and size aren't settings
    expect(panel.previewChartId.value).toBeNull()
    expect(results.chartResults['c1__preview']).toBeUndefined()

    store.undo()
    expect(stored().chartType).toBe('barY')
  })

  it('asks before Cancel throws changes away', async () => {
    const w = mountModal()
    await pick(w, 'Pie')
    await w.findAll('.cpm-btn').find((b) => b.text() === 'Cancel')!.trigger('click')
    expect(w.find('.cpm-confirm').exists()).toBe(true)
    expect(panel.previewChartId.value).toBe('c1')

    await w.findAll('.cpm-confirm .cpm-btn').find((b) => b.text() === 'Discard')!.trigger('click')
    expect(panel.previewChartId.value).toBeNull()
    expect(stored().chartType).toBe('barY')
    expect(store.canUndo).toBe(false)
  })

  it('closes on Esc without asking when nothing changed', async () => {
    mountModal()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(panel.previewChartId.value).toBeNull()
  })

  it('reopens the sidebar it replaced', async () => {
    panel.openPanel('c1')
    const w = mountModal()
    expect(panel.panelChartId.value).toBeNull()
    await w.findAll('.cpm-btn').find((b) => b.text() === 'Cancel')!.trigger('click')
    expect(panel.panelChartId.value).toBe('c1')
  })

  it('clears draft chart results if unmounted without calling finish', () => {
    const w = mountModal()
    expect(results.chartResults['c1__preview']).toBeDefined()
    w.unmount()
    expect(results.chartResults['c1__preview']).toBeUndefined()
  })
})
