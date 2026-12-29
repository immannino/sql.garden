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
    await nextTick()
    expect(w.emitted('remove')).toBeUndefined()
    document.querySelector<HTMLButtonElement>('.tab-confirm')!.click()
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

describe('closing a tab', () => {
  it('takes a second step, which Escape or a press elsewhere calls off', async () => {
    const w = mount(CanvasTabs, { attachTo: document.body, props: { canvases, activeId: 'a' } as any })
    const ask = () => w.findAll('.tab-close')[1].trigger('click')

    await ask()
    expect(w.emitted('remove')).toBeUndefined()
    // It has the focus, so Enter presses it.
    await nextTick()
    expect(document.activeElement?.className).toBe('tab-confirm')

    await w.find('.tab-confirm').trigger('keydown', { key: 'Escape' })
    expect(w.find('.tab-confirm').exists()).toBe(false)

    await ask()
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await nextTick()
    expect(w.find('.tab-confirm').exists()).toBe(false)

    await ask()
    await w.find('.tab-confirm').trigger('click')
    expect(w.emitted('remove')).toEqual([['b']])
    w.unmount()
  })
})

describe('Explore tab menu', () => {
  it('has what a canvas tab has', async () => {
    const w = mount(CanvasTabs, { attachTo: document.body, props: { canvases, activeId: 'a', explore: [{ id: 'x', name: 'X' }, { id: 'y', name: 'Y' }] } as any })
    for (const [item, event] of [['Duplicate', 'exploreDuplicate'], ['Export', 'exploreExport']]) {
      await w.findAll('.explore-tab')[1].trigger('contextmenu')
      menuItem(item)!.click()
      expect(w.emitted(event)).toEqual([['y']])
      await nextTick()
    }
    w.unmount()
  })
})
