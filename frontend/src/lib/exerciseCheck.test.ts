import { describe, expect, it } from 'vitest'
import { matchesValue } from './exerciseCheck'

describe('matchesValue', () => {
  it('compares a number typed as text within the tolerance', () => {
    expect(matchesValue(12345.0004, '12345.00')).toBe(true)
    expect(matchesValue(12, '13')).toBe(false)
    expect(matchesValue(10.4, 10, 0.5)).toBe(true)
  })
  it('does not count NULL as 0', () => {
    expect(matchesValue(null, 0)).toBe(false)
    expect(matchesValue(null, '0')).toBe(false)
    expect(matchesValue(0, '0')).toBe(true)
  })
  it('compares text as text', () => {
    expect(matchesValue('abc', 'abc')).toBe(true)
    expect(matchesValue('abc', 'abd')).toBe(false)
  })
})
