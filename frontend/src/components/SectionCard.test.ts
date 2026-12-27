// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SectionCard from './SectionCard.vue'

describe('SectionCard', () => {
  it('ignores non-left mouse buttons on resize handles', async () => {
    setActivePinia(createPinia())
    const w = mount(SectionCard, {
      props: { node: { kind: 'section', id: 's1', name: 'Group', x: 0, y: 0, w: 300, h: 200, color: '#6366f1' } },
      global: { stubs: { teleport: true } },
    })
    await w.find('.rh-se').trigger('mousedown', { button: 2 })
    expect(w.emitted('resizeStart')).toBeUndefined()
    await w.find('.rh-se').trigger('mousedown', { button: 0 })
    expect(w.emitted('resizeStart')).toHaveLength(1)
    w.unmount()
  })
})
