// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'

const tables = ref([{ catalog: 'memory', schema: 'main', table: 'orders', columns: [{ name: 'id', type: 'INTEGER' }, { name: 'total', type: 'DOUBLE' }] }])
vi.mock('../../composables/useTables', () => ({ sqlName: (t: { table: string }) => `"${t.table}"`, useTables: () => ({ tables, error: ref(''), refresh: vi.fn() }) }))

const { default: SchemaPane } = await import('./SchemaPane.vue')

const item = (label: string) => [...document.querySelectorAll<HTMLButtonElement>('[role=menuitem]')].find((b) => b.textContent === label)!

describe('SchemaPane row menu', () => {
  it('counts rows and copies names', async () => {
    const writeText = vi.fn(async () => {})
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    const w = mount(SchemaPane, { attachTo: document.body })

    await w.find('[aria-haspopup=menu]').trigger('click')
    item('Count rows').click()
    expect(w.emitted('pick')).toEqual([['"orders"', 'SELECT count(*) FROM "orders";']])
    await w.vm.$nextTick()
    expect(document.querySelector('[role=menu]')).toBeNull()

    await w.find('.row').trigger('contextmenu')
    item('Copy column names').click()
    expect(writeText).toHaveBeenCalledWith('id, total')
    w.unmount()
  })

  it('has no menu in a dashboard', () => {
    const w = mount(SchemaPane, { props: { readonly: true } })
    expect(w.find('[aria-haspopup=menu]').exists()).toBe(false)
  })
})
