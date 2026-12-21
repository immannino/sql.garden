import { describe, it, expect } from 'vitest'
import { withDateColumn, bandAxisFit } from './chartData'

describe('withDateColumn', () => {
  it('turns ISO-style month, date and timestamp text into Dates', () => {
    const rows = [{ m: '2025-01', v: 1 }, { m: '2025-02', v: 2 }, { m: null, v: 3 }]
    const out = withDateColumn(rows, 'm')
    expect(out[0].m).toEqual(new Date('2025-01-01'))
    expect(out[1].m).toEqual(new Date('2025-02-01'))
    expect(out[2].m).toBeNull()
    expect(rows[0].m).toBe('2025-01') // input untouched
    expect(withDateColumn([{ d: '2025-01-31T10:00:00Z' }], 'd')[0].d).toEqual(new Date('2025-01-31T10:00:00Z'))
    expect(withDateColumn([{ d: '2025-01-31 10:00' }], 'd')[0].d).toBeInstanceOf(Date)
  })

  it('leaves other columns alone', () => {
    const cases: Record<string, unknown>[][] = [[{ x: '2025-01' }, { x: 'Q2' }], [{ x: 2025 }], [{ x: '20250101' }], [{ x: null }]]
    for (const rows of cases) {
      expect(withDateColumn(rows, 'x')).toBe(rows)
    }
    const rows = [{ x: '2025-01' }]
    expect(withDateColumn(rows, '')).toBe(rows)
  })
})

describe('bandAxisFit', () => {
  it('keeps labels flat when they fit', () => {
    expect(bandAxisFit(['a', 'b', 'c'], 300)).toEqual({ marginBottom: 36 })
  })

  it('angles crowded labels and cuts long ones', () => {
    const fit = bandAxisFit(['Dining', 'Groceries', 'Subscriptions', 'Transport', 'A very long category name'], 200)
    expect(fit.tickRotate).toBe(-35)
    expect(fit.marginBottom).toBeGreaterThan(36)
    expect(fit.tickFormat?.('A very long category name')).toBe('A very long c…')
    expect(fit.tickFormat?.('Dining')).toBe('Dining')
  })
})
