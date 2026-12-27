// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import TestCard from './TestCard.vue'
import { useContextMenu } from '../composables/useContextMenu'

vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ query: vi.fn(), queryPreview: vi.fn() }) }))

describe('TestCard', () => {
  it('ignores right-click for drag and opens node context menu', async () => {
    setActivePinia(createPinia())
    const { contextMenu, close } = useContextMenu()
    close()
    const w = mount(TestCard, {
      props: {
        node: {
          kind: 'test',
          id: 'tst_1',
          name: 'Test 1',
          x: 0,
          y: 0,
          color: '#6366f1',
          sql: 'SELECT 1',
          assertionMode: 'no_rows',
          interval: 0,
          history: [],
        },
      },
      global: { stubs: { teleport: true } },
    })
    await w.find('.test-card__header').trigger('mousedown', { button: 2 })
    expect(w.emitted('dragStart')).toBeUndefined()
    await w.find('.test-card').trigger('contextmenu', { clientX: 50, clientY: 60 })
    expect(contextMenu.value).toMatchObject({ type: 'node', id: 'tst_1' })
    w.unmount()
  })

  it('updates lastRunLabel over time', async () => {
    vi.useFakeTimers()
    try {
      vi.setSystemTime(new Date('2026-01-01T00:00:00Z'))
      setActivePinia(createPinia())
      const w = mount(TestCard, {
        props: {
          node: {
            kind: 'test',
            id: 'tst_2',
            name: 'Test 2',
            x: 0,
            y: 0,
            color: '#6366f1',
            sql: 'SELECT 1',
            assertionMode: 'no_rows',
            interval: 0,
            history: [{ ts: Date.now(), passed: true }],
          },
        },
        global: { stubs: { teleport: true } },
      })
      expect(w.text()).toContain('just now')
      vi.advanceTimersByTime(20_000)
      await nextTick()
      expect(w.text()).toContain('20s ago')
      w.unmount()
    } finally {
      vi.useRealTimers()
    }
  })
})
