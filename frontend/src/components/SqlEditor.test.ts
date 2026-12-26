// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SqlEditor from './SqlEditor.vue'

describe('SqlEditor', () => {
  it('shows every change made from outside, not just the first', async () => {
    setActivePinia(createPinia())
    const w = mount(SqlEditor, { props: { modelValue: 'one' }, attachTo: document.body })
    for (const sql of ['two', 'three', 'four']) {
      await w.setProps({ modelValue: sql })
      expect(w.element.querySelector('.cm-content')!.textContent).toBe(sql)
    }
    w.unmount()
  })
})
