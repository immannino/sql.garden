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
})
