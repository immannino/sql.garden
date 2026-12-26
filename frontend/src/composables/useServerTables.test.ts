// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { readsTable } from './useServerTables'

describe('readsTable', () => {
  it('finds a table that is read', () => {
    for (const sql of ['SELECT * FROM recent', 'from RECENT select 1', 'select * from a join "recent" using (id)', 'SELECT * FROM a, recent', 'SELECT recent.id FROM recent']) {
      expect(readsTable(sql, 'recent'), sql).toBe(true)
    }
    expect(readsTable('select * from "recent orders"', 'recent orders')).toBe(true)
  })
  it('ignores other uses of the word', () => {
    for (const sql of ['SELECT recent FROM a', 'SELECT * FROM public.recent', 'SELECT * FROM recent_orders', "SELECT 'from recent'", '-- from recent\nSELECT 1', 'SELECT * FROM information_schema.recent']) {
      expect(readsTable(sql, 'recent'), sql).toBe(false)
    }
  })

  it('takes a comma as a table list only after FROM', () => {
    for (const sql of ['select * from a, recent', 'select * from a x, b as y, recent', "from read_csv('a.csv'), recent", 'select * from "a b", recent r where 1']) {
      expect(readsTable(sql, 'recent'), sql).toBe(true)
    }
    for (const sql of ['select name, recent from a', 'select * from a order by x, recent', 'select coalesce(x, recent) from a', 'select * from a where id in (1, recent)', 'select * from recent.other']) {
      expect(readsTable(sql, 'recent'), sql).toBe(false)
    }
  })
})
