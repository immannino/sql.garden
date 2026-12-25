// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const app = vi.hoisted(() => ({ DeleteTableData: vi.fn(async () => {}), SaveTableData: vi.fn(async () => {}) }))
vi.mock('../../bindings/sql.garden/app', () => app)
vi.mock('../lib/env', async (orig) => ({ ...(await orig<object>()), IS_DESKTOP: true }))
vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ exec: vi.fn(async () => {}), queryPreview: vi.fn(), query: vi.fn() }) }))

const { default: DataCard } = await import('./DataCard.vue')
const { useSchemaStore } = await import('../stores/schema')

describe('DataCard rename', () => {
  it('drops the data saved under the old name', async () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.nodes = [{ kind: 'data', id: 'd', name: 'before', x: 0, y: 0, columns: [], rowCount: 0, color: '#000' }] as any
    const w = mount(DataCard, { props: { node: store.nodes[0] as any }, global: { stubs: { teleport: true } } })
    await w.find('.card-name').trigger('dblclick')
    await w.find('input').setValue('after')
    await w.find('input').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(app.DeleteTableData).toHaveBeenCalledWith('before')
    expect(app.SaveTableData).toHaveBeenCalledWith('after')
  })
})
