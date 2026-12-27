// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { exportData } from './exportData'

describe('exportData', () => {
  it('escapes tabs and newlines in TSV column headers', async () => {
    let captured: Blob | null = null
    const createUrl = vi.spyOn(URL, 'createObjectURL').mockImplementation((b) => {
      captured = b as Blob
      return 'blob:test'
    })
    const revokeUrl = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    try {
      await exportData('tsv', ['a\tb', 'c\nd'], [{ 'a\tb': '1\t2', 'c\nd': '3\n4' }], 'test')
      expect(captured).not.toBeNull()
      expect(await captured!.text()).toBe('a b\tc d\n1 2\t3 4')
    } finally {
      createUrl.mockRestore()
      revokeUrl.mockRestore()
      click.mockRestore()
    }
  })
})
