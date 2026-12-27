// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import AppMenuBar from './AppMenuBar.vue'

describe('AppMenuBar', () => {
  it('removes window capture listeners if unmounted while a menu is open', async () => {
    const addSpy = vi.spyOn(window, 'addEventListener')
    const removeSpy = vi.spyOn(window, 'removeEventListener')
    try {
      const w = mount(AppMenuBar)
      await w.find('.menu-title').trigger('click')
      await nextTick()
      const addedDown = addSpy.mock.calls.filter(([e, , cap]) => e === 'pointerdown' && cap === true)
      const addedKey = addSpy.mock.calls.filter(([e, , cap]) => e === 'keydown' && cap === true)
      expect(addedDown.length).toBe(1)
      expect(addedKey.length).toBe(1)

      w.unmount()
      const removedDown = removeSpy.mock.calls.filter(([e, fn, cap]) => e === 'pointerdown' && fn === addedDown[0][1] && cap === true)
      const removedKey = removeSpy.mock.calls.filter(([e, fn, cap]) => e === 'keydown' && fn === addedKey[0][1] && cap === true)
      expect(removedDown.length).toBe(1)
      expect(removedKey.length).toBe(1)
    } finally {
      addSpy.mockRestore()
      removeSpy.mockRestore()
    }
  })
})
