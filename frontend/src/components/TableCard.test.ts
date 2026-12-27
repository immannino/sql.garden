// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import TableCard from './TableCard.vue'

vi.mock('../composables/useTableOps', () => ({ useTableOps: () => ({ dropTable: vi.fn(), renameTable: vi.fn() }) }))

describe('TableCard', () => {
  it('does not keep explicit height inline style when collapsed', () => {
    setActivePinia(createPinia())
    const w = mount(TableCard, {
      props: {
        table: {
          kind: 'table',
          id: 't1',
          name: 'users',
          x: 0,
          y: 0,
          w: 240,
          h: 320,
          viewMode: 'collapsed',
          columns: [{ name: 'id', type: 'INTEGER' }],
          color: '#3b82f6',
        },
      },
      global: { stubs: { teleport: true } },
    })
    expect((w.find('.table-card').element as HTMLElement).style.height).toBe('')
    expect(w.find('.table-card').classes()).not.toContain('has-h')
    w.unmount()
  })
})
