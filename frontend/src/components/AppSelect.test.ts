// @vitest-environment happy-dom
import { describe, expect, it, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import AppSelect from './AppSelect.vue'

afterEach(() => { document.body.innerHTML = '' })

const host = () => mount(defineComponent({
  components: { AppSelect },
  setup() {
    const n = ref(5)
    const picked = ref('')
    const cols = ref(['alpha', 'beta', 'gamma', 'delta', 'epsilon', 'zeta', 'eta', 'theta'])
    return { n, picked, cols }
  },
  template: `<div>
    <AppSelect class="num" v-model.number="n"><option :value="0">Off</option><option :value="5">5s</option></AppSelect>
    <AppSelect class="col" :value="picked" @change="picked = $event.target.value">
      <option value="">— none —</option><option v-for="c in cols" :key="c" :value="c">{{ c }}</option>
    </AppSelect>
  </div>`,
}), { attachTo: document.body })

const items = () => [...document.querySelectorAll('.app-select-pop li')] as HTMLElement[]

describe('AppSelect', () => {
  it('shows the chosen label and keeps a number a number', async () => {
    const w = host()
    expect(w.find('.num').text()).toBe('5s')
    await w.find('.num').trigger('click')
    expect(items().map((li) => li.textContent)).toEqual(['Off', '5s'])
    items()[0].click()
    await nextTick()
    expect((w.vm as any).n).toBe(0)
    expect(document.querySelector('.app-select-pop')).toBeNull()
  })

  it('narrows a long list by typing and picks with Enter, emitting like a select', async () => {
    const w = host()
    await w.find('.col').trigger('click')
    const search = document.querySelector<HTMLInputElement>('.app-select-search')!
    search.value = 'th'
    search.dispatchEvent(new Event('input'))
    await nextTick()
    expect(items().map((li) => li.textContent)).toEqual(['theta'])
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await nextTick()
    expect((w.vm as any).picked).toBe('theta')
    expect(w.find('.col').text()).toBe('theta')
  })

  it('closes on Escape without changing anything, and keeps keys to itself', async () => {
    const w = host()
    let leaked = 0
    const listen = () => { leaked++ }
    window.addEventListener('keydown', listen)
    await w.find('.num').trigger('click')
    document.querySelector('.app-select-pop')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    window.removeEventListener('keydown', listen)
    expect(leaked).toBe(0)
    expect((w.vm as any).n).toBe(5)
    expect(document.querySelector('.app-select-pop')).toBeNull()
  })
})
