import { describe, expect, it } from 'vitest'
import { DUCKDB_FUNCTIONS } from './duckdbFunctions'

describe('DUCKDB_FUNCTIONS', () => {
  it('contains no duplicate function names', () => {
    expect(new Set(DUCKDB_FUNCTIONS).size).toBe(DUCKDB_FUNCTIONS.length)
  })
})
