// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

describe('usePrefs', () => {
  it('survives localStorage errors on load and write', async () => {
    vi.resetModules()
    const getSpy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied') })
    const setSpy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('full') })
    try {
      const { usePrefs, RESULTS_SPLIT_DEFAULT } = await import('./usePrefs')
      const { showGrid, resultsSplit, showExplore } = usePrefs()
      expect(showGrid.value).toBe(true)
      expect(showExplore.value).toBe(true)
      expect(resultsSplit.value).toEqual(RESULTS_SPLIT_DEFAULT)
      showGrid.value = false
      await nextTick()
    } finally {
      getSpy.mockRestore()
      setSpy.mockRestore()
    }
  })
})
