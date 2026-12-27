// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

let release = () => {}
const imported: string[] = []
const duck = vi.hoisted(() => ({}))
vi.mock('../composables/useDuckDB', () => ({
  useDuckDB: () => ({
    ...duck,
    importFromPath: async (path: string, table: string) => {
      imported.push(table)
      if (path === '/a/data.csv') await new Promise<void>((done) => { release = done })
    },
    getTableInfo: async () => [],
    query: async () => ({ rows: [{ n: 0 }] }),
  }),
}))
vi.mock('../composables/usePersistence', () => ({ usePersistence: () => ({ saveTable: async () => {} }) }))

const { default: ImportModal } = await import('./ImportModal.vue')

describe('ImportModal', () => {
  it('names files of one batch apart, and imports files added while it runs', async () => {
    setActivePinia(createPinia())
    const w = mount(ImportModal, { global: { stubs: { teleport: true } } })
    const { enqueuePaths } = w.vm as unknown as { enqueuePaths: (p: string[]) => Promise<void> }
    await enqueuePaths(['/a/data.csv', '/b/data.json'])
    await enqueuePaths(['/c/late.csv'])
    release()
    await flushPromises()
    expect(imported).toEqual(['data', 'data_1', 'late'])
    w.unmount()
  })

  it('focuses the paste textarea after switching to the Paste tab', async () => {
    setActivePinia(createPinia())
    const el = document.createElement('div')
    document.body.appendChild(el)
    const w = mount(ImportModal, { attachTo: el, global: { stubs: { teleport: true } } })
    try {
      const pasteTab = w.findAll('button').find((b) => b.text().includes('Paste'))!
      await pasteTab.trigger('click')
      await flushPromises()
      const textarea = w.find('textarea').element
      expect(document.activeElement).toBe(textarea)
    } finally {
      w.unmount()
      el.remove()
    }
  })
})
