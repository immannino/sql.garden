// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'

const exec = vi.hoisted(() => vi.fn())
const getTableInfo = vi.hoisted(() => vi.fn())
const query = vi.hoisted(() => vi.fn())
const queryPreview = vi.hoisted(() => vi.fn())
const snapshotTable = vi.hoisted(() => vi.fn())

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ exec, getTableInfo, query, queryPreview }) }))
vi.mock('../composables/useSnapshot', () => ({ snapshotTable }))

const { default: DataPropertiesPanel } = await import('./DataPropertiesPanel.vue')
const { useSchemaStore } = await import('../stores/schema')
const { useDataPanel } = await import('../composables/useDataPanel')
const { useQueryResults } = await import('../composables/useQueryResults')

describe('DataPropertiesPanel', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    useDataPanel().closePanel()
  })

  it('refreshes queryResults on applyEdit, preserves casts on failed removeCast, and resets edit state on node switch', async () => {
    const store = useSchemaStore()
    store.addDataNode({
      id: 'd1',
      name: 'sales',
      x: 0,
      y: 0,
      columns: [{ name: 'amount', type: 'VARCHAR' }],
      rowCount: 1,
      sourceSql: 'SELECT 10 AS amount',
      columnCasts: { amount: { type: 'DOUBLE', expr: '' } },
    })
    store.addDataNode({
      id: 'd2',
      name: 'other',
      x: 100,
      y: 0,
      columns: [{ name: 'amount', type: 'VARCHAR' }],
      rowCount: 1,
    })

    useDataPanel().openPanel('d1')
    const w = mount(DataPropertiesPanel)

    // Open inline edit on d1, then switch to d2 -> edit state should reset
    await w.find('.col-row-header').trigger('click')
    expect(w.find('.col-edit-form').exists()).toBe(true)
    useDataPanel().openPanel('d2')
    await nextTick()
    expect(w.find('.col-edit-form').exists()).toBe(false)

    // Switch back to d1 and applyEdit -> queryResults should get fresh preview rows
    useDataPanel().openPanel('d1')
    await nextTick()
    await w.find('.col-row-header').trigger('click')
    exec.mockResolvedValueOnce(undefined)
    getTableInfo.mockResolvedValueOnce([{ name: 'amount', type: 'DOUBLE' }])
    queryPreview.mockResolvedValueOnce({ columns: ['amount'], columnTypes: ['DOUBLE'], rows: [{ amount: 10 }], rowCount: 1, truncated: false })
    await w.find('.apply-btn').trigger('click')
    await flushPromises()
    expect(useQueryResults().results['d1']?.rows).toEqual([{ amount: 10 }])

    // removeCast fails during snapshotTable -> columnCasts should NOT be dropped
    await w.find('.col-row-header').trigger('click')
    snapshotTable.mockRejectedValueOnce(new Error('source broken'))
    await w.find('.remove-btn').trigger('click')
    await flushPromises()
    expect((store.nodes.find((n) => n.id === 'd1') as any).columnCasts?.amount).toBeDefined()
    expect(w.find('.edit-error').text()).toContain('source broken')
    w.unmount()
  })
})
