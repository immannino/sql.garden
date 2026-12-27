// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import NodeColorPicker from './NodeColorPicker.vue'

describe('NodeColorPicker', () => {
  it('closes when clicking an element that stops mousedown propagation', async () => {
    const w = mount(NodeColorPicker, { props: { color: '#6366f1' }, global: { stubs: { teleport: true } } })
    await w.find('.ncp-trigger').trigger('click')
    expect(w.find('.ncp-popover').exists()).toBe(true)

    const card = document.createElement('div')
    card.addEventListener('mousedown', (e) => e.stopPropagation())
    document.body.appendChild(card)
    try {
      card.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
      await nextTick()
      expect(w.find('.ncp-popover').exists()).toBe(false)
    } finally {
      card.remove()
      w.unmount()
    }
  })
})
