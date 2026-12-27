// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { useImportHistory } from './useImportHistory'

describe('useImportHistory', () => {
  it('does not throw when localStorage.setItem fails', () => {
    const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('quota') })
    try {
      const h = useImportHistory()
      expect(() => h.push({ fileName: 'a.csv', tableName: 'a', rowCount: 3 })).not.toThrow()
      expect(h.entries.value[0].tableName).toBe('a')
    } finally {
      spy.mockRestore()
    }
  })
})
