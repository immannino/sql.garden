// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import IngestCard from './IngestCard.vue'
import { useSchemaStore } from '../stores/schema'

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ query: vi.fn() }) }))
vi.mock('./SqlEditor.vue', () => ({ default: { props: ['modelValue'], template: '<div />' } }))

describe('IngestCard', () => {
  it('binds node.h when expanded and handles AppSelect interval change without throwing', async () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.addIngestNode({
      id: 'ing_1',
      name: 'gen',
      x: 0,
      y: 0,
      h: 260,
      mode: 'generator',
      sql: 'SELECT 1',
      url: '',
      targetTable: '',
      conflictMode: 'append',
      interval: 0,
    })
    const node = store.nodes[0] as any
    const w = mount(IngestCard, { props: { node }, global: { stubs: { teleport: true } } })
    expect((w.find('.ingest-card').element as HTMLElement).style.height).toBe('260px')

    await w.find('button.app-select').trigger('click')
    const opt5s = w.findAll('.app-select-pop li').find((b) => b.text() === '5s')!
    await opt5s.trigger('click')
    expect((store.nodes[0] as any).interval).toBe(5)
    w.unmount()
  })
})
