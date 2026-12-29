// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { computed } from 'vue'

// A call that stays open until the test settles it, like a long query.
let settle: (r: unknown) => void = () => {}
const cancelled = vi.fn()
const QueryPreview = vi.fn(() => {
  let fail: (e: Error) => void = () => {}
  const p = new Promise((resolve, reject) => { settle = resolve; fail = reject }) as Promise<unknown> & { cancel: () => void }
  p.cancel = () => { cancelled(); fail(new Error('cancelled')) }
  return p
})
vi.mock('../../bindings/sql.garden/app', () => ({ QueryPreview, QueryPreviewIn: vi.fn() }))
vi.mock('../lib/env', () => ({ IS_DESKTOP: true }))
vi.mock('./useDuckDB', () => ({ useDuckDB: () => ({}) }))

const { useExplore, paneState } = await import('./useExplore')
const { loadParams, paramValues, setParamValues, tabParams } = await import('./useParams')
const flush = () => new Promise((r) => setTimeout(r, 0))
const result = { columns: ['n'], rows: [{ n: 1 }], rowCount: 1, durationMs: 1 }

describe('useExplore runs', () => {
  it('tells the panes when a first run starts and ends', async () => {
    const x = useExplore()
    const running = computed(() => x.runs.fresh?.running ?? false)
    expect(running.value).toBe(false)
    const done = x.run('fresh', 'SELECT 1')
    expect(running.value).toBe(true)
    await flush(); settle(result); await done
    expect(running.value).toBe(false)
  })

  it('cancels a running query and keeps the last result', async () => {
    const x = useExplore()
    const first = x.run('a', 'SELECT 1')
    await flush(); settle(result); await first
    const second = x.run('a', 'SELECT 2')
    await flush()
    x.cancel('a')
    await second
    expect(cancelled).toHaveBeenCalled()
    expect(x.runs.a).toMatchObject({ running: false, cancelled: true, error: '' })
    expect(x.results.a).toEqual(result)
  })

  it('runs saved reads for a dashboard, never saved writes', async () => {
    const x = useExplore()
    paneState('d1').sql = 'SELECT 9'
    paneState('d2').sql = 'DELETE FROM t'
    QueryPreview.mockClear()
    x.runSaved(['d1', 'd2'])
    await flush()
    expect(QueryPreview.mock.calls).toEqual([['SELECT 9', 5000]])
    settle(result)
  })

  it('re-runs a due read, and never a write', async () => {
    const x = useExplore()
    for (const [id, sql] of [['r', 'SELECT 1'], ['w', 'INSERT INTO t VALUES (1)']]) {
      const done = x.run(id, sql)
      await flush(); settle(result); await done
    }
    x.tabEvery.value = 5
    QueryPreview.mockClear()
    x.tick(['r', 'w'], Date.now() + 1000) // not due yet
    x.tick(['r', 'w'], Date.now() + 6000)
    await flush()
    expect(QueryPreview.mock.calls).toEqual([['SELECT 1', 5000]])
    settle(result)
  })

  it('does not erase a newer run cancel callback when an earlier reset run settles', async () => {
    const x = useExplore()
    const cancels: Array<ReturnType<typeof vi.fn>> = []
    const settlers: Array<(r: unknown) => void> = []
    QueryPreview.mockImplementation(() => {
      const c = vi.fn()
      cancels.push(c)
      let fail: (e: Error) => void = () => {}
      const p = new Promise((resolve, reject) => { settlers.push(resolve); fail = reject }) as Promise<unknown> & { cancel: () => void }
      p.cancel = () => { c(); fail(new Error('cancelled')) }
      return p
    })
    const first = x.run('race', 'SELECT 1')
    await flush()
    x.reset('race')
    const second = x.run('race', 'SELECT 2')
    await flush()
    await first
    x.cancel('race')
    await second
    expect(cancels[1]).toHaveBeenCalled()
  })
})

describe('useExplore tabs', () => {
  it('turns a layout saved before tabs into the first one', () => {
    const tree = { kind: 'pane', id: 'only', view: 'query' }
    localStorage.setItem('explore:v1:old', JSON.stringify({ tree, states: { only: { sql: 'SELECT 7' } }, dashboard: true }))
    const x = useExplore()
    x.load('old')
    expect(x.tabs.value).toHaveLength(1)
    expect(x.tree.value).toEqual(tree)
    expect(x.dashboard.value).toBe(true)
    expect(paneState('only').sql).toBe('SELECT 7')
  })

  it('gives each tab its own panes and mode, and drops them with the tab', () => {
    const x = useExplore()
    x.load('two')
    const first = x.activeId.value
    x.addTab()
    const second = x.activeId.value
    expect(x.tabs.value.map((t) => t.name)).toEqual(['Explore', 'Explore 2'])
    x.dashboard.value = true
    const query = (x.tree.value as any).b.a.id
    expect(query).not.toBe('query-1')
    paneState(query).sql = 'SELECT 2'
    x.selectTab(first)
    expect(x.dashboard.value).toBe(false)
    x.closeTab(second)
    expect(paneState(query).sql).toBeUndefined()
    x.closeTab(first)
    expect(x.tabs.value).toHaveLength(1)
  })

  it('cleans up previously closed panes when closing their tab', () => {
    const x = useExplore()
    x.load('closed-cleanup')
    x.addTab()
    const second = x.activeId.value
    paneState('closed-p').sql = 'SELECT 42'
    x.noteClosed({ pane: { kind: 'pane', id: 'closed-p', view: 'query' }, split: 'sp-1', dir: 'row', ratio: 0.5, first: true, sibling: 'other' })
    x.closeTab(second)
    expect(paneState('closed-p').sql).toBeUndefined()
  })

  it('cleans up tab filter values when closing a tab and applies overrides during run', async () => {
    localStorage.clear()
    loadParams('tab-filter-cleanup')
    const x = useExplore()
    x.load('tab-filter-cleanup')
    x.addTab()
    const second = x.activeId.value
    const queryId = (x.tree.value as any).b.a.id
    paneState(queryId).sql = '-- param: region = US\nSELECT @region'
    setParamValues(tabParams(second), { region: 'EU' })
    QueryPreview.mockClear()
    QueryPreview.mockImplementationOnce(() => {
      const p = Promise.resolve(result) as Promise<unknown> & { cancel: () => void }
      p.cancel = vi.fn()
      return p
    })
    await x.run(queryId, paneState(queryId).sql!)
    expect(QueryPreview).toHaveBeenCalledWith("-- param: region = US\nSELECT 'EU'", 5000)

    x.closeTab(second)
    expect(paramValues(tabParams(second))).toEqual({})
  })

  it('puts a closed tab back with what its panes held and its filters', () => {
    const x = useExplore()
    x.load('undo-close')
    x.addTab()
    const id = x.activeId.value
    const query = (x.tree.value as any).b.a.id
    paneState(query).sql = 'SELECT 7'
    setParamValues(tabParams(id), { region: 'EU' })

    const closed = x.closeTab(id)!
    expect(x.tabs.value).toHaveLength(1)
    closed.undo()
    expect([x.tabs.value.length, x.activeId.value]).toEqual([2, id])
    expect(paneState(query).sql).toBe('SELECT 7')
    expect(paramValues(tabParams(id))).toEqual({ region: 'EU' })
    closed.redo()
    expect(x.tabs.value).toHaveLength(1)
  })

  it('duplicates a tab so the copy shares nothing with it', () => {
    const x = useExplore()
    x.load('duplicate')
    x.addTab()
    const id = x.activeId.value
    const query = (x.tree.value as any).b.a.id
    paneState(query).sql = 'SELECT 7'
    const added = x.duplicateTab(id)!
    expect(x.tabs.value.map((t) => t.name)).toContain('Explore 2 copy')
    const copy = (x.tree.value as any).b.a.id
    expect(copy).not.toBe(query)
    expect(paneState(copy).sql).toBe('SELECT 7')
    added.undo()
    expect(x.tabs.value).toHaveLength(2)
    added.redo()
    expect(x.tabs.value).toHaveLength(3)
  })

  it('imports a tab against the new cards, without paths on this machine', () => {
    const x = useExplore()
    x.load('import')
    x.importTabs([{ id: 't', name: 'Shared', dashboard: true, tree: { kind: 'pane', id: 'p', view: 'query' },
      panes: { p: { nodeId: 'old', sql: 'SELECT 1', file: '/etc/passwd', source: 'x' } } }, { name: 'broken' }], { old: 'new' })
    expect(x.tabs.value.map((t) => t.name)).toEqual(['Explore', 'Shared'])
    expect(x.dashboard.value).toBe(true)
    expect(paneState((x.tree.value as any).id)).toEqual({ nodeId: 'new', sql: 'SELECT 1' })
  })
})
