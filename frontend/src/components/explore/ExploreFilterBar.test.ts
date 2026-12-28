// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ExploreFilterBar from './ExploreFilterBar.vue'
import { collectTabFilters } from '../../lib/exploreFilters'
import { loadParams, paramValues, setParamValues, tabParams } from '../../composables/useParams'

describe('ExploreFilterBar', () => {
  beforeEach(() => {
    localStorage.clear()
    loadParams('filter-bar-test')
  })

  it('hides itself when the tab has no named variables', () => {
    const w = mount(ExploreFilterBar, {
      props: {
        tabId: 't1',
        workspaceKey: 'filter-bar-test',
        filters: collectTabFilters([{ paneId: 'q1', sql: 'SELECT 1, $1' }]),
      },
    })
    expect(w.find('.filter-bar').exists()).toBe(false)
    w.unmount()
  })

  it('renders one input per shared variable across all four types and does not emit on typing', async () => {
    const filters = collectTabFilters([
      {
        paneId: 'q1',
        sql: [
          '-- param: region = US',
          '-- param: limit int = 10',
          '-- param: rate number = 0.5',
          '-- param: active bool = true',
          'SELECT @region, @limit, @rate, @active',
        ].join('\n'),
      },
      { paneId: 'q2', sql: '-- param: region = US\nSELECT @region' },
    ])
    const w = mount(ExploreFilterBar, {
      props: { tabId: 't1', workspaceKey: 'filter-bar-test', filters },
    })

    // One input per variable name (region deduplicated across q1 and q2)
    expect(w.findAll('.filter-field')).toHaveLength(4)
    expect(w.findAll('.filter-name').map((n) => n.text())).toEqual(['region', 'limit', 'rate', 'active'])

    const region = w.find('input[aria-label="region"]')
    const limit = w.find('input[aria-label="limit"]')
    const rate = w.find('input[aria-label="rate"]')
    const active = w.find('select[aria-label="active"]')

    expect(region.attributes('placeholder')).toBe('US')
    expect(limit.attributes('inputmode')).toBe('numeric')
    expect(rate.attributes('inputmode')).toBe('decimal')
    expect(active.findAll('option').map((o) => o.attributes('value'))).toEqual(['', 'true', 'false'])

    // Typing never emits apply or writes to tab params
    await region.setValue('EU')
    await limit.setValue('25')
    await rate.setValue('1.25')
    await active.setValue('false')
    expect(w.emitted('apply')).toBeUndefined()
    expect(paramValues(tabParams('t1'))).toEqual({})

    // Clicking Apply commits values and emits affected panes
    await w.findAll('button').find((b) => b.text() === 'Apply')!.trigger('click')
    expect(paramValues(tabParams('t1'))).toEqual({ region: 'EU', limit: '25', rate: '1.25', active: 'false' })
    expect(w.emitted('apply')).toEqual([[['q1', 'q2']]])

    w.unmount()
  })

  it('shows invalid values, blocks Apply, and clears errors on edit', async () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: '-- param: limit int = 10\n-- param: rate number\nSELECT @limit, @rate' },
    ])
    const w = mount(ExploreFilterBar, {
      props: { tabId: 't1', workspaceKey: 'filter-bar-test', filters },
    })

    const limit = w.find('input[aria-label="limit"]')
    const rate = w.find('input[aria-label="rate"]')
    await limit.setValue('3.5')
    await rate.setValue('abc')
    await w.findAll('button').find((b) => b.text() === 'Apply')!.trigger('click')

    // Validation error shown, inputs marked invalid, nothing committed or emitted
    expect(w.emitted('apply')).toBeUndefined()
    expect(paramValues(tabParams('t1'))).toEqual({})
    expect(limit.attributes('aria-invalid')).toBe('true')
    expect(limit.classes()).toContain('invalid')
    expect(rate.attributes('aria-invalid')).toBe('true')
    const alert = w.find('[role="alert"]')
    expect(alert.exists()).toBe(true)
    expect(alert.text()).toContain('whole number')
    expect(alert.text()).toContain('number')

    // Fixing inputs clears error and pressing Enter applies
    await limit.setValue('42')
    expect(limit.attributes('aria-invalid')).toBe('false')
    await rate.setValue('2.5')
    await rate.trigger('keydown.enter')
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(paramValues(tabParams('t1'))).toEqual({ limit: '42', rate: '2.5' })
    expect(w.emitted('apply')).toEqual([[['q1']]])

    w.unmount()
  })

  it('resets draft, errors, and applied values, and emits only previously active panes', async () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: '-- param: region = US\nSELECT @region' },
      { paneId: 'q2', sql: '-- param: status = open\nSELECT @status' },
    ])
    const w = mount(ExploreFilterBar, {
      props: { tabId: 't1', workspaceKey: 'filter-bar-test', filters },
    })

    // Typing only (not applied) -> Reset clears input and emits nothing
    const region = w.find('input[aria-label="region"]')
    await region.setValue('EU')
    await w.findAll('button').find((b) => b.text() === 'Reset')!.trigger('click')
    expect((region.element as HTMLInputElement).value).toBe('')
    expect(w.emitted('reset')).toBeUndefined()

    // Apply region only -> Reset clears applied value and emits only q1
    await region.setValue('EU')
    await w.findAll('button').find((b) => b.text() === 'Apply')!.trigger('click')
    expect(paramValues(tabParams('t1'))).toEqual({ region: 'EU' })

    await w.findAll('button').find((b) => b.text() === 'Reset')!.trigger('click')
    expect((region.element as HTMLInputElement).value).toBe('')
    expect(paramValues(tabParams('t1'))).toEqual({})
    expect(w.emitted('reset')).toEqual([[['q1']]])

    w.unmount()
  })

  it('syncs draft values on tab switch without emitting apply', async () => {
    setParamValues(tabParams('t1'), { region: 'EU' })
    setParamValues(tabParams('t2'), { region: 'APAC' })
    const filters = collectTabFilters([{ paneId: 'q1', sql: 'SELECT @region' }])

    const w = mount(ExploreFilterBar, {
      props: { tabId: 't1', workspaceKey: 'filter-bar-test', filters },
    })
    expect((w.find('input[aria-label="region"]').element as HTMLInputElement).value).toBe('EU')
    expect(w.emitted('apply')).toBeUndefined()

    await w.setProps({ tabId: 't2' })
    await nextTick()
    expect((w.find('input[aria-label="region"]').element as HTMLInputElement).value).toBe('APAC')
    expect(w.emitted('apply')).toBeUndefined()

    w.unmount()
  })

  it('applies values programmatically through the same validation and apply path', async () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: '-- param: region = US\nSELECT @region' },
      { paneId: 'q2', sql: '-- param: limit int = 10\nSELECT @limit' },
    ])
    const w = mount(ExploreFilterBar, {
      props: { tabId: 't1', workspaceKey: 'filter-bar-test', filters },
    })

    // Unknown variable name is ignored
    ;(w.vm as unknown as { applyValues: (v: Record<string, string>) => void }).applyValues({ unknown: 'x' })
    await nextTick()
    expect(w.emitted('apply')).toBeUndefined()

    // Valid value sets draft, commits tab params, and emits only affected panes
    ;(w.vm as unknown as { applyValues: (v: Record<string, string>) => void }).applyValues({ region: 'EU' })
    await nextTick()
    expect((w.find('input[aria-label="region"]').element as HTMLInputElement).value).toBe('EU')
    expect(paramValues(tabParams('t1'))).toEqual({ region: 'EU' })
    expect(w.emitted('apply')).toEqual([[['q1']]])

    // An existing invalid draft in another filter blocks apply, same as typing + pressing Apply
    await w.find('input[aria-label="limit"]').setValue('nope')
    ;(w.vm as unknown as { applyValues: (v: Record<string, string>) => void }).applyValues({ region: 'APAC' })
    await nextTick()
    expect((w.find('input[aria-label="region"]').element as HTMLInputElement).value).toBe('APAC')
    expect(paramValues(tabParams('t1'))).toEqual({ region: 'EU' })
    expect(w.emitted('apply')).toHaveLength(1)
    expect(w.find('[role="alert"]').text()).toContain('whole number')

    w.unmount()
  })
})
