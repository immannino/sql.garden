// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import { createPinia, setActivePinia } from 'pinia'

const queryPreview = vi.fn()
vi.mock('../../composables/useDuckDB', () => ({ useDuckDB: () => ({ queryPreview }) }))

const { default: ChartPane } = await import('./ChartPane.vue')
const { paneState, useExplore } = await import('../../composables/useExplore')
const { collectTabFilters } = await import('../../lib/exploreFilters')
import type { TabFilter } from '../../lib/exploreFilters'

const { results } = useExplore()
const settle = async () => { for (let i = 0; i < 4; i++) { await new Promise(r => setTimeout(r)); await nextTick() } }

const mounted: App[] = []
async function mount(id: string, tabFilters?: TabFilter[]) {
  const pinia = createPinia()
  setActivePinia(pinia)
  const created: unknown[] = []
  const filtered: Record<string, string>[] = []
  const el = document.body.appendChild(document.createElement('div'))
  const app = createApp({
    render: () => h(ChartPane, {
      id,
      sources: [{ id: 'q', label: 'Query 1' }],
      tabFilters,
      onCreate: (c: unknown) => created.push(c),
      onFilterTab: (v: Record<string, string>) => filtered.push(v),
    }),
  })
  app.use(pinia).mount(el)
  mounted.push(app)
  await settle()
  const button = (label: string) => [...el.querySelectorAll('button')].find(b => b.textContent?.trim() === label)!
  return { el, created, filtered, button }
}

describe('ChartPane', () => {
  afterEach(() => {
    while (mounted.length) mounted.pop()!.unmount()
  })

  beforeEach(() => {
    document.body.innerHTML = ''
    queryPreview.mockReset()
    delete paneState('q').target
    delete paneState('q').sql
    delete paneState('p').chart
    delete paneState('p').chartType
    delete paneState('p').source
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

  it('opens a drill-down popover on mark click and shows matching rows on click', async () => {
    const origRO = globalThis.ResizeObserver
    globalThis.ResizeObserver = class {
      cb: ResizeObserverCallback
      constructor(cb: ResizeObserverCallback) { this.cb = cb }
      observe(target: Element) {
        this.cb([{ contentRect: { width: 420, height: 260 }, target } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      unobserve() {}
      disconnect() {}
    }
    try {
      paneState('q').sql = "SELECT month, total FROM sales;"
      results.q = {
        columns: ['month', 'total'],
        rows: [{ month: "O'Brien", total: 10 }, { month: 'Feb', total: 20 }],
        rowCount: 2,
      } as never
      queryPreview.mockResolvedValueOnce({
        columns: ['month', 'total'],
        columnTypes: ['VARCHAR', 'INTEGER'],
        rows: [{ month: "O'Brien", total: 10 }],
        rowCount: 1,
        durationMs: 2,
      })

      const { el } = await mount('p')
      const marks = el.querySelectorAll('[data-drill-mark]')
      expect(marks.length).toBe(2)

      // Clicking a mark opens the popover without running any query yet.
      marks[0].dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 80, clientY: 90 }))
      await settle()
      expect(queryPreview).not.toHaveBeenCalled()
      const popover = document.body.querySelector('.drill-popover')!
      expect(popover).not.toBeNull()
      expect(popover.textContent).toContain("month = O'Brien")

      // Clicking "Show rows" runs the wrapped read-only SELECT and renders ResultsTable.
      const showBtn = popover.querySelector<HTMLButtonElement>('.drill-popover-btn')!
      expect(showBtn.disabled).toBe(false)
      showBtn.click()
      await settle()

      expect(queryPreview).toHaveBeenCalledTimes(1)
      expect(queryPreview).toHaveBeenCalledWith(
        `SELECT * FROM (\nSELECT month, total FROM sales\n) AS _sqg_drill\nWHERE "month" = 'O''Brien'`,
        5000,
        undefined,
      )
      expect(document.body.querySelector('.drill-popover')).toBeNull()
      const drawer = el.querySelector('.drill-drawer')!
      expect(drawer).not.toBeNull()
      expect(drawer.textContent).toContain("Rows: month = O'Brien")
      expect(drawer.textContent).toContain('1 row')
      expect(drawer.querySelector('.rt-table')?.textContent).toContain("O'Brien")

      // Closing the drawer dismisses it.
      drawer.querySelector<HTMLButtonElement>('.drill-close-btn')!.click()
      await settle()
      expect(el.querySelector('.drill-drawer')).toBeNull()
    } finally {
      globalThis.ResizeObserver = origRO
    }
  })

  it('uses Postgres quoting and server connection on Show rows, and blocks write queries', async () => {
    const origRO = globalThis.ResizeObserver
    globalThis.ResizeObserver = class {
      cb: ResizeObserverCallback
      constructor(cb: ResizeObserverCallback) { this.cb = cb }
      observe(target: Element) {
        this.cb([{ contentRect: { width: 420, height: 260 }, target } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      unobserve() {}
      disconnect() {}
    }
    try {
      const serverConn = { catalog: 'prod', schema: '' }
      paneState('q').sql = 'SELECT path, n FROM logs'
      paneState('q').target = serverConn
      results.q = {
        columns: ['path', 'n'],
        rows: [{ path: 'a\\b', n: 5 }],
        rowCount: 1,
      } as never
      queryPreview.mockResolvedValueOnce({ columns: ['path', 'n'], rows: [{ path: 'a\\b', n: 5 }], rowCount: 1, durationMs: 1 })

      const { el } = await mount('p')
      const mark = el.querySelector<SVGElement>('[data-drill-mark]')!
      // Keyboard Enter activates the mark.
      mark.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      await settle()
      const showBtn = document.body.querySelector<HTMLButtonElement>('.drill-popover-btn')!
      showBtn.click()
      await settle()

      expect(queryPreview).toHaveBeenCalledWith(
        `SELECT * FROM (\nSELECT path, n FROM logs\n) AS _sqg_drill\nWHERE "path" = E'a\\\\b'`,
        5000,
        serverConn,
      )

      // Escape closes the popover, and write queries disable "Show rows".
      queryPreview.mockClear()
      paneState('q').sql = 'DELETE FROM logs RETURNING path, n'
      mark.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      const disabledBtn = document.body.querySelector<HTMLButtonElement>('.drill-popover-btn')!
      expect(disabledBtn.disabled).toBe(true)
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await settle()
      expect(document.body.querySelector('.drill-popover')).toBeNull()
      expect(queryPreview).not.toHaveBeenCalled()

      // A source query with query variables binds them before wrapping.
      paneState('q').target = undefined
      paneState('q').sql = '-- param: min_n int = 3\nSELECT path, n FROM logs WHERE n >= @min_n'
      queryPreview.mockResolvedValueOnce({ columns: ['path', 'n'], rows: [{ path: 'a\\b', n: 5 }], rowCount: 1, durationMs: 1 })
      mark.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      document.body.querySelector<HTMLButtonElement>('.drill-popover-btn')!.click()
      await settle()
      expect(queryPreview).toHaveBeenCalledWith(
        `SELECT * FROM (\n-- param: min_n int = 3\nSELECT path, n FROM logs WHERE n >= 3\n) AS _sqg_drill\nWHERE "path" = 'a\\b'`,
        5000,
        undefined,
      )
    } finally {
      globalThis.ResizeObserver = origRO
    }
  })

  it('shows "Filter tab" beside "Show rows" only when a tab filter matches and accepts the clicked value', async () => {
    const origRO = globalThis.ResizeObserver
    globalThis.ResizeObserver = class {
      cb: ResizeObserverCallback
      constructor(cb: ResizeObserverCallback) { this.cb = cb }
      observe(target: Element) {
        this.cb([{ contentRect: { width: 420, height: 260 }, target } as ResizeObserverEntry], this as unknown as ResizeObserver)
      }
      unobserve() {}
      disconnect() {}
    }
    try {
      const popoverBtns = () => [...document.body.querySelectorAll<HTMLButtonElement>('.drill-popover-btn')]

      // 1. No matching variable name -> only "Show rows"
      paneState('q').sql = 'SELECT month, total FROM sales'
      results.q = {
        columns: ['month', 'total'],
        rows: [{ month: 'Jan', total: 10 }, { month: null, total: 5 }],
        rowCount: 2,
      } as never
      const unmatchedFilters = collectTabFilters([{ paneId: 'q2', sql: 'SELECT * FROM t WHERE region = @region' }])
      const m1 = await mount('p1', unmatchedFilters)
      m1.el.querySelector<SVGElement>('[data-drill-mark]')!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      expect(popoverBtns().map((b) => b.textContent?.trim())).toEqual(['Show rows'])
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await settle()

      // 2. Matching variable name with valid value -> shows "Filter tab" and emits value on click
      const matchingFilters = collectTabFilters([{ paneId: 'q2', sql: '-- param: month text\nSELECT * FROM t WHERE month = @month' }])
      const m2 = await mount('p2', matchingFilters)
      const marks2 = m2.el.querySelectorAll<SVGElement>('[data-drill-mark]')
      marks2[0].dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      expect(popoverBtns().map((b) => b.textContent?.trim())).toEqual(['Show rows', 'Filter tab'])
      popoverBtns()[1].click()
      await settle()
      expect(m2.filtered).toEqual([{ month: 'Jan' }])
      expect(document.body.querySelector('.drill-popover')).toBeNull()
      expect(queryPreview).not.toHaveBeenCalled()

      // 3. Matching variable name with NULL value -> no "Filter tab"
      marks2[1].dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      expect(popoverBtns().map((b) => b.textContent?.trim())).toEqual(['Show rows'])
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await settle()

      // 4. Matching variable name whose type rejects the clicked value -> no "Filter tab"
      const intFilters = collectTabFilters([{ paneId: 'q2', sql: '-- param: month int\nSELECT * FROM t WHERE month = @month' }])
      const m3 = await mount('p3', intFilters)
      m3.el.querySelector<SVGElement>('[data-drill-mark]')!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await settle()
      expect(popoverBtns().map((b) => b.textContent?.trim())).toEqual(['Show rows'])
    } finally {
      globalThis.ResizeObserver = origRO
    }
  })
})
