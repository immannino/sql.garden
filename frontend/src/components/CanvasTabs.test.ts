// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import CanvasTabs from './CanvasTabs.vue'

const canvases = [{ id: 'a', name: 'A', nodes: [] }, { id: 'b', name: 'B', nodes: [] }] as any
const menuItem = (text: string) => [...document.querySelectorAll<HTMLButtonElement>('.ctx-item')].find((b) => b.textContent!.includes(text))

describe('CanvasTabs context menu', () => {
  it('acts on the tab it was opened on, and closes on a click elsewhere', async () => {
    const w = mount(CanvasTabs, { attachTo: document.body, props: { canvases, activeId: 'a' } as any })
    const open = () => w.findAll('*').find((e) => e.text() === 'B' && e.classes().some((c) => c.startsWith('tab')))!.trigger('contextmenu')

    await open()
    menuItem('Close tab')!.click()
    expect(w.emitted('remove')).toEqual([['b']])

    await open()
    menuItem('Export')!.click()
    expect(w.emitted('export')).toEqual([['b']])

    await open()
    document.body.click()
    await nextTick()
    expect(menuItem('Close tab')).toBeUndefined()
    w.unmount()
  })
})
