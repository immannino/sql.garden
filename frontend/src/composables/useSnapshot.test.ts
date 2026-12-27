import { beforeEach, describe, expect, it, vi } from 'vitest'

const exec = vi.fn(async (_sql: string) => {})
const queryPreview = vi.fn(async (..._a: unknown[]) => ({}))
const fill = vi.fn(async (..._a: unknown[]) => {})
const drop = vi.fn(async (_name: string) => {})
vi.mock('./useDuckDB', () => ({ useDuckDB: () => ({ exec, queryPreview }) }))
vi.mock('./useServerTables', () => ({ ensureServerTables: vi.fn(), fillServerTable: fill, dropServerTable: drop }))

const { snapshotTable } = await import('./useSnapshot')

describe('snapshotTable', () => {
  beforeEach(() => vi.clearAllMocks())

  it('runs local SQL locally, also with a trailing comment', async () => {
    await snapshotTable('t', 'SELECT 1; ')
    await snapshotTable('t', 'SELECT 1 -- one')
    expect(exec.mock.calls.map((c) => c[0])).toEqual(['CREATE OR REPLACE TABLE "t" AS (SELECT 1\n)', 'CREATE OR REPLACE TABLE "t" AS (SELECT 1 -- one\n)'])
  })

  it('keeps the table on the canvas for a connected schema', async () => {
    const on = { catalog: 'prod', schema: 'public' }
    await snapshotTable('t', 'SELECT * FROM orders', on)
    expect(queryPreview).toHaveBeenCalledWith('CREATE OR REPLACE TABLE memory.main."t" AS (SELECT * FROM orders\n)', 1, on)
    expect(exec).not.toHaveBeenCalled()
  })

  it('copies a server result through a temporary table, dropped even on failure', async () => {
    exec.mockRejectedValueOnce(new Error('no'))
    await expect(snapshotTable('t', 'SELECT 1;', { catalog: 'prod', schema: '' })).rejects.toThrow('no')
    const temp = (fill.mock.calls[0][0] as { name: string; sql: string })
    expect(temp.sql).toBe('SELECT 1')
    expect(drop).toHaveBeenCalledWith(temp.name)
  })

  it('uses distinct temp names for concurrent snapshots and preserves try errors when cleanup fails', async () => {
    const on = { catalog: 'prod', schema: '' }
    await Promise.all([
      snapshotTable('a', 'SELECT 1', on),
      snapshotTable('b', 'SELECT 2', on),
    ])
    const names = fill.mock.calls.map((c) => (c[0] as { name: string }).name)
    expect(names[0]).not.toBe(names[1])

    exec.mockRejectedValueOnce(new Error('copy failed'))
    drop.mockRejectedValueOnce(new Error('drop failed'))
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    try {
      await expect(snapshotTable('c', 'SELECT 3', on)).rejects.toThrow('copy failed')
    } finally {
      warn.mockRestore()
    }
  })
})
