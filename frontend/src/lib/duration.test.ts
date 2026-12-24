import { describe, expect, it } from 'vitest'
import { formatDuration } from './duration'

describe('formatDuration', () => {
  it('uses the unit that reads best', () => {
    expect([0.4, 14.6, 999, 2340, 12_345, 125_000].map(formatDuration))
      .toEqual(['<1ms', '15ms', '999ms', '2.34s', '12.3s', '2m 5s'])
  })
})
