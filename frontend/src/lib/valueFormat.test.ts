import { describe, expect, it } from 'vitest'
import { formatCell, formatStat } from './valueFormat'

describe('formatStat', () => {
  it('keeps decimals when nothing is set', () => {
    expect(formatStat(1234.567891, undefined)).toBe((1234.567891).toLocaleString(undefined, { maximumFractionDigits: 6 }))
    expect(formatStat(null, undefined)).toBe('—')
  })

  it('formats money, with the sign before the symbol', () => {
    expect(formatStat(1234.5, { formatType: 'currency' })).toBe('$' + (1234.5).toLocaleString(undefined, { minimumFractionDigits: 2 }))
    expect(formatStat(-5, { formatType: 'currency', decimals: 0, currencySymbol: '€' })).toBe('-€5')
    expect(formatStat(-0.001, { formatType: 'currency', decimals: 0 })).toBe('$0')
  })

  it('shortens large numbers', () => {
    const compact = (v: number) => v.toLocaleString(undefined, { notation: 'compact', maximumFractionDigits: 1 })
    expect(formatStat(1_234_567, { compact: true })).toBe(compact(1_234_567))
    expect(formatStat(1_234_567, { formatType: 'currency', compact: true })).toBe('$' + compact(1_234_567))
  })

  it('shows a ratio as a percent', () => {
    expect(formatStat(0.421, { formatType: 'percent', decimals: 0 })).toBe('42%')
  })
})

describe('formatCell', () => {
  it('leaves text alone', () => {
    expect(formatCell('abc', { formatType: 'number' })).toBe('abc')
  })
})
