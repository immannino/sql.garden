import { describe, expect, it, beforeEach } from 'vitest'
import { createTableKeeper, mentions, noteSql, storageNotice, MAX_TABLE_BYTES, type TableStore } from './webTables'

function setup(tables: Record<string, number> = {}) {
  const kept = new Map<string, Uint8Array>()
  const engine = new Map(Object.entries(tables))
  const exports: string[] = []
  const store: TableStore = {
    names: async () => [...kept.keys()],
    get: async (n) => kept.get(n),
    put: async (n, b) => { kept.set(n, b) },
    delete: async (n) => { kept.delete(n) },
    clear: async () => { kept.clear() },
  }
  const keeper = createTableKeeper(store, {
    export: async (n) => {
      exports.push(n)
      if (!engine.has(n)) throw new Error(`Catalog Error: Table with name ${n} does not exist!`)
      return { byteLength: engine.get(n)! } as Uint8Array
    },
    import: async (n, b) => { engine.set(n, b.byteLength) },
  })
  return { keeper, kept, engine, exports }
}

beforeEach(async () => {
  await setup().keeper.clear([]) // forget SQL noted by the last test
  storageNotice.value = null
})

describe('kept tables', () => {
  it('saves a table once, and again when SQL changes it', async () => {
    const t = setup({ sales: 1, other: 1 })
    await t.keeper.sync(['sales', 'other'])
    await t.keeper.sync(['sales', 'other'])
    noteSql('SELECT * FROM sales')
    noteSql("INSERT INTO other VALUES ('sales')")
    await t.keeper.sync(['sales', 'other'])
    expect(t.exports).toEqual(['sales', 'other', 'other'])
  })

  it('forgets a table that left every canvas, or was dropped by SQL', async () => {
    const t = setup({ a: 1, b: 1 })
    await t.keeper.sync(['a', 'b'])
    t.engine.delete('b')
    noteSql('DROP TABLE "b"')
    await t.keeper.sync(['b'])
    expect([...t.kept.keys()]).toEqual([])
    expect(storageNotice.value).toBeNull()
  })

  it('says so once when a table is too big', async () => {
    const t = setup({ big: MAX_TABLE_BYTES + 1 })
    await t.keeper.sync(['big'])
    await t.keeper.sync(['big'])
    expect(t.exports).toEqual(['big'])
    expect(storageNotice.value).toContain('"big"')
  })

  it('restores what was saved, and stays cleared', async () => {
    const t = setup({ a: 3 })
    await t.keeper.sync(['a'])
    t.engine.clear()
    expect(await t.keeper.restore('a')).toBe(true)
    expect(t.engine.get('a')).toBe(3)
    expect(await t.keeper.restore('nope')).toBe(false)
    await t.keeper.clear(['a'])
    await t.keeper.sync(['a'])
    expect(t.kept.size).toBe(0)
  })

  it('matches whole names', () => {
    expect(mentions('update sales set x = 1', 'sales')).toBe(true)
    expect(mentions('update "my table" set x = 1', 'My Table')).toBe(true)
    expect(mentions('update sales_2 set x = 1', 'sales')).toBe(false)
  })
})
