// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'

vi.mock('../../lib/env', () => ({ IS_DESKTOP: false }))
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview: vi.fn() }) }))

const { default: ExploreView } = await import('./ExploreView.vue')
const { useExplore } = await import('../../composables/useExplore')

describe('ExploreView', () => {
  it('renders a saved files pane in dashboard mode on web without crashing', async () => {
    setActivePinia(createPinia())
    localStorage.setItem('explore:v1:web-files', JSON.stringify({
      tabs: [{ id: 't1', name: 'Dash', tree: { kind: 'pane', id: 'f1', view: 'files' }, dashboard: true }],
      active: 't1',
      states: {},
    }))
    const w = mount(ExploreView, {
      props: { workspaceKey: 'web-files' },
      global: { stubs: { QueryPane: true, SchemaPane: true, ChartPane: true, NodePane: true, FilesPane: true } },
    })
    await nextTick()
    expect(w.find('header .title').text()).toBe('Query files')
    w.unmount()
  })

  it('does not cancel a single pane when Ctrl+B x is pressed', async () => {
    setActivePinia(createPinia())
    localStorage.setItem('explore:v1:single-pane', JSON.stringify({
      tabs: [{ id: 't1', name: 'One', tree: { kind: 'pane', id: 'q1', view: 'query' }, dashboard: false }],
      active: 't1',
      states: {},
    }))
    const w = mount(ExploreView, {
      props: { workspaceKey: 'single-pane' },
      global: { stubs: { QueryPane: true, SchemaPane: true, ChartPane: true, NodePane: true, FilesPane: true } },
    })
    const explore = useExplore()
    explore.every['q1'] = 30
    window.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyB', key: 'b', ctrlKey: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyX', key: 'x' }))
    await nextTick()
    expect(explore.every['q1']).toBe(30)
    w.unmount()
  })
})
