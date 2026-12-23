// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { useDuckDB } from './useDuckDB'

describe('a card with a connection, in the browser', () => {
  it('refuses to run rather than using a local table', async () => {
    await expect(useDuckDB().queryPreview('SELECT 1', 10, { catalog: 'prod', schema: 'public' })).rejects.toThrow('desktop app')
  })
})
