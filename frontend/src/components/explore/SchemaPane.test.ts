// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'

const tables = ref([{ catalog: 'memory', schema: 'main', table: 'orders', columns: [{ name: 'id', type: 'INTEGER' }, { name: 'total', type: 'DOUBLE' }] }])
vi.mock('../../composables/useTables', () => ({ isLocal: () => true, sqlName: (t: { table: string }) => `"${t.table}"`, useTables: () => ({ tables, error: ref(''), refresh: vi.fn() }) }))

const { default: SchemaPane } = await import('./SchemaPane.vue')

const item = (label: string) => [...document.querySelectorAll<HTMLButtonElement>('[role=menuitem]')].find((b) => b.textContent === label)!

beforeEach(() => setActivePinia(createPinia()))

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
    w.unmount()
  })

  it('clamps row menu coordinates to >= 0 in a narrow pane', async () => {
    const w = mount(SchemaPane, { attachTo: document.body })
    const btn = w.find('[aria-haspopup=menu]').element as HTMLElement
    vi.spyOn(btn, 'getBoundingClientRect').mockReturnValue({ right: 50, bottom: 20, left: 30, top: 0, width: 20, height: 20, x: 30, y: 0, toJSON: () => {} })
    await w.find('[aria-haspopup=menu]').trigger('click')
    const menuEl = document.querySelector<HTMLElement>('[role=menu]')!
    expect(parseFloat(menuEl.style.left)).toBeGreaterThanOrEqual(0)
    expect(parseFloat(menuEl.style.top)).toBeGreaterThanOrEqual(0)
    w.unmount()
  })
})

describe('SchemaPane columns', () => {
  it('can be renamed, except in a dashboard', async () => {
    setActivePinia(createPinia())
    for (const readonly of [false, true]) {
      const w = mount(SchemaPane, { props: { readonly } })
      await w.find('.name').trigger('click')
      expect(w.find('.column-name').exists()).toBe(!readonly)
      w.unmount()
    }
  })
})
