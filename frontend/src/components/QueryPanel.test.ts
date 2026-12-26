// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview: vi.fn(), query: vi.fn(async () => ({ rows: [], columns: [] })), isReady: { value: false } }) }))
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
  })
})
