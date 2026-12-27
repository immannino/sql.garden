// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ParamInputs from './ParamInputs.vue'

describe('ParamInputs', () => {
  it('ignores Object.prototype keys like toString and constructor', () => {
    const w = mount(ParamInputs, {
      props: {
        sql: '-- param: toString text\n-- param: constructor text\nSELECT @toString, @constructor',
        cardId: 'card_proto_test',
      },
    })
    const inputs = w.findAll('input')
    expect(inputs).toHaveLength(2)
    expect((inputs[0].element as HTMLInputElement).value).toBe('')
    expect((inputs[1].element as HTMLInputElement).value).toBe('')
    expect(inputs[0].classes()).toContain('needed')
    expect(inputs[1].classes()).toContain('needed')
    w.unmount()
  })
})
