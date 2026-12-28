import { describe, expect, it } from 'vitest'
import { addDrop, addRename, cardsNaming, defaultCastExpr, renameCasts, renameInSql, renameStatements, reshapeStatements } from './columns'

describe('column renames', () => {
  it('rewrites names in a cast, but not strings or functions', () => {
    expect(renameInSql(`replace("Amount", 'amount', '') || amount || replace`, 'amount', 'total'))
      .toBe(`replace("total", 'amount', '') || "total" || replace`)
    expect(renameCasts({ a: { type: 'DOUBLE', expr: '"a"::DOUBLE' } }, 'a', 'b')).toEqual({ b: { type: 'DOUBLE', expr: '"b"::DOUBLE' } })
  })

  it('keeps each column’s name in the source', () => {
    expect(addRename(undefined, 'a', 'b')).toEqual({ a: 'b' })
    expect(addRename({ a: 'b' }, 'b', 'c')).toEqual({ a: 'c' })
    expect(addRename({ a: 'b' }, 'b', 'a')).toBeUndefined()
  })

  it('renames by way of spare names, so columns can swap', () => {
    expect(renameStatements('t', { a: 'b', b: 'a' })).toEqual([
      'ALTER TABLE "t" RENAME COLUMN "a" TO "__renaming_0"',
      'ALTER TABLE "t" RENAME COLUMN "b" TO "__renaming_1"',
      'ALTER TABLE "t" RENAME COLUMN "__renaming_0" TO "b"',
      'ALTER TABLE "t" RENAME COLUMN "__renaming_1" TO "a"',
    ])
  })

  it('never strips a minus sign when reading text as a number', () => {
    expect(defaultCastExpr('a', 'VARCHAR', 'DOUBLE')).not.toContain('^0-9')
    expect(defaultCastExpr('a', 'INTEGER', 'DOUBLE')).toBe('')
  })

  it('repeats drops by the source’s names', () => {
    const shape = addDrop({ columnRenames: { a: 'b' } }, 'b')
    expect(shape).toEqual({ columnRenames: undefined, droppedColumns: ['a'] })
    expect(reshapeStatements('t', shape)).toEqual(['ALTER TABLE "t" DROP COLUMN "a"'])
  })

  it('finds the cards whose SQL names the table and column', () => {
    const node = (name: string, sql: string, connection?: object) => ({ kind: 'query', name, sql, connection })
    const canvases = [{ id: 'c', name: 'c', nodes: [
      node('uses', 'select amount from sales'), node('other table', 'select amount from costs'),
      node('in a string', "select 'amount' from sales"), node('server', 'select amount from sales', { catalog: 'pg' }),
    ] }]
    expect(cardsNaming(canvases as never, 'sales', 'amount')).toEqual(['uses'])
  })
})
