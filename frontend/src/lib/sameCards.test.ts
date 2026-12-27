import { describe, expect, it } from 'vitest'
import { sameCards } from './sameCards'

const q = { kind: 'query', id: 'a', sql: 'SELECT 1', w: 300, h: 200, connection: { catalog: 'db', schema: 'public' } }

describe('sameCards', () => {
  it('ignores order, empty fields and measured sizes', () => {
    const n = { kind: 'markdown', id: 'b', content: 'x' }
    expect(sameCards([q, n], [n, { connection: { schema: 'public', catalog: 'db' }, sql: 'SELECT 1', id: 'a', kind: 'query', isView: false, file: '', h: 240 }])).toBe(true)
  })

  it('sees real changes', () => {
    expect(sameCards([q], [{ ...q, sql: 'SELECT 2' }])).toBe(false)
    expect(sameCards([q], [])).toBe(false)
    expect(sameCards([{ ...q, autoSize: false }], [{ ...q, autoSize: false, h: 240 }])).toBe(false)
  })
})
