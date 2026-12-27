// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const query = vi.hoisted(() => vi.fn(async () => ({ rows: [{ n: 3 }], columns: ['n'] })))
vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview: vi.fn(), query, isReady: { value: false } }) }))
vi.mock('./SqlEditor.vue', () => ({ default: { props: ['modelValue'], template: '<pre class="sql">{{ modelValue }}</pre>' } }))
vi.mock('../composables/useTableOps', () => ({ useTableOps: () => ({ dropTable: vi.fn() }) }))

const { default: QueryPanel } = await import('./QueryPanel.vue')
const { useQueryBridge } = await import('../composables/useQueryBridge')

describe('QueryPanel', () => {
  it('shows a query sent before it was open', () => {
    setActivePinia(createPinia())
    useQueryBridge().sendQuery('SELECT * FROM "t" LIMIT 100;')
    const w = mount(QueryPanel)
    expect(w.find('.sql').text()).toBe('SELECT * FROM "t" LIMIT 100;')
    w.unmount()
  })

  it('escapes double quotes in table names for refreshStats and selectTable', async () => {
    setActivePinia(createPinia())
    query.mockClear()
    const { useSchemaStore } = await import('../stores/schema')
    useSchemaStore().addTable({ id: 't1', name: 'a"b', x: 0, y: 0, columns: [] })
    const w = mount(QueryPanel)
    await (w.vm as any).refreshStats()
    expect(query).toHaveBeenCalledWith('SELECT COUNT(*) AS n FROM "a""b"')

    await w.findAll('.tab-btn').find((b) => b.text().includes('Schema'))!.trigger('click')
    await w.find('.table-row').trigger('click')
    expect(w.find('.sql').text()).toBe('SELECT * FROM "a""b" LIMIT 100;')
    w.unmount()
  })
})
