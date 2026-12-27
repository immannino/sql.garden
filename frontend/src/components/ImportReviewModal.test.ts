// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ImportReviewModal from './ImportReviewModal.vue'

describe('ImportReviewModal', () => {
  it('closes on Escape and blocks global shortcuts even when focus leaves the modal', () => {
    const w = mount(ImportReviewModal, { props: { source: 'test.json', nodes: [] } })
    const outside = document.createElement('div')
    outside.tabIndex = 0
    document.body.appendChild(outside)
    outside.focus()

    let leaked = false
    const onWin = () => { leaked = true }
    window.addEventListener('keydown', onWin)
    try {
      outside.dispatchEvent(new KeyboardEvent('keydown', { key: 'q', bubbles: true }))
      expect(leaked).toBe(false)

      outside.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      expect(w.emitted('cancel')).toHaveLength(1)
    } finally {
      window.removeEventListener('keydown', onWin)
      w.unmount()
      outside.remove()
    }
  })
})
