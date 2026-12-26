import { describe, expect, it } from 'vitest'
import { inferSqlType } from './pasteTypes'

const col = (...vals: unknown[]) => inferSqlType('c', vals.map((c) => ({ c })))

describe('inferSqlType', () => {
  it('ignores blank values, spaces included', () => {
    expect(col('1', '   ', '2')).toBe('BIGINT')
    expect(col('  ', '\t')).toBe('VARCHAR')
    expect(col('1.5', 'x')).toBe('VARCHAR')
  })
})
