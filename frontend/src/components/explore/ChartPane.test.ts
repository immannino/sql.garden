// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'

const queryPreview = vi.fn()
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview }) }))

const { default: ChartPane } = await import('./ChartPane.vue')
const { paneState, useExplore } = await import('../../composables/useExplore')

const { results } = useExplore()
const settle = async () => { for (let i = 0; i < 4; i++) { await new Promise(r => setTimeout(r)); await nextTick() } }

async function mount(id: string) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const created: unknown[] = []
  const el = document.body.appendChild(document.createElement('div'))
  createApp({ render: () => h(ChartPane, { id, sources: [{ id: 'q', label: 'Query 1' }], onCreate: (c: unknown) => created.push(c) }) }).use(pinia).mount(el)
  await settle()
  const button = (label: string) => [...el.querySelectorAll('button')].find(b => b.textContent?.trim() === label)!
  return { el, created, button }
}

describe('ChartPane', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    results.q = { columns: ['month', 'total'], rows: [{ month: 'Jan', total: 3 }], rowCount: 1 } as never
  })

  it('keeps what a pane saved before, and fills in the columns', async () => {
    Object.assign(paneState('old'), { chartType: 'lineY', y: 'total' })
    await mount('old')
    expect(paneState('old').chart).toMatchObject({ chartType: 'lineY', xColumn: 'month', yColumn: 'total' })
  })

  it('has every setting and takes them to the canvas', async () => {
    paneState('q').sql = 'SELECT 1'
    const { el, created, button } = await mount('p')
    button('Settings').click()
    await settle()
    expect(el.querySelectorAll('.ct-pill')).toHaveLength(19)
    expect(el.textContent).not.toContain('Data source')
    el.querySelector<HTMLButtonElement>('.ct-pill[title="Table"]')!.click()
    await settle()
    button('Add to canvas').click()
    expect(created).toEqual([expect.objectContaining({ sql: 'SELECT 1', display: { chartType: 'table', xColumn: 'month', yColumn: 'total' } })])
    expect(queryPreview).not.toHaveBeenCalled()
  })
})
