import { describe, expect, it, vi } from 'vitest'

const queryPreview = vi.hoisted(() => vi.fn(async () => ({ rows: [] })))
vi.mock('./useDuckDB', () => ({ useDuckDB: () => ({ queryPreview }) }))
vi.mock('../lib/env', () => ({ IS_DESKTOP: false }))

const { useTables } = await import('./useTables')

describe('useTables', () => {
  it('reads again after a change made during a read', async () => {
    const { refresh, invalidate } = useTables()
    const first = refresh()
    refresh()
    await Promise.all([first, invalidate()])
    expect(queryPreview).toHaveBeenCalledTimes(2)
  })
})
