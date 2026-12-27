import { describe, expect, it } from 'vitest'
import { inferSqlType } from './pasteTypes'

const col = (...vals: unknown[]) => inferSqlType('c', vals.map((c) => ({ c })))

describe('inferSqlType', () => {
  it('ignores blank values, spaces included', () => {
    expect(col('1', '   ', '2')).toBe('BIGINT')
    expect(col('  ', '\t')).toBe('VARCHAR')
    expect(col('1.5', 'x')).toBe('VARCHAR')
  })

  it('treats Infinity and non-finite numbers as VARCHAR', () => {
    expect(col('Infinity')).toBe('VARCHAR')
    expect(col('-Infinity')).toBe('VARCHAR')
    expect(col('1', 'Infinity')).toBe('VARCHAR')
    expect(col('1e400')).toBe('VARCHAR')
  })
})
