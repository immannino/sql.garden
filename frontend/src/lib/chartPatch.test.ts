import { describe, expect, it } from 'vitest'
import { chartPatch } from './chartPatch'

describe('chartPatch', () => {
  it('changes only what the action carries', () => {
    expect(chartPatch({ type: 'update_chart', nodeId: 'c', name: '', chartType: 'pie', xColumn: '', conditions: [], connection: null }))
      .toEqual({ chartType: 'pie' })
  })

  it('stops following a query card when given SQL', () => {
    expect(chartPatch({ sql: 'SELECT 1' })).toEqual({ sql: 'SELECT 1', sourceId: null })
  })
})
