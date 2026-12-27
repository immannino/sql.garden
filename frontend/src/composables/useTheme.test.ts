// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'

vi.mock('../../bindings/sql.garden/app', () => ({
  GetAppSettings: vi.fn(async () => ({ theme: 'system' })),
  SaveAppSettings: vi.fn(async () => {}),
}))

const { useTheme } = await import('./useTheme')

describe('useTheme', () => {
  it('removes previous matchMedia listener on repeated loadTheme calls', async () => {
    const removed: unknown[] = []
    const added: unknown[] = []
    const mm = vi.spyOn(window, 'matchMedia').mockImplementation(() => ({
      matches: true,
      addEventListener: (_e: string, cb: unknown) => { added.push(cb) },
      removeEventListener: (_e: string, cb: unknown) => { removed.push(cb) },
    } as unknown as MediaQueryList))
    try {
      const { loadTheme } = useTheme()
      await loadTheme()
      await loadTheme()
      expect(added).toHaveLength(2)
      expect(removed).toHaveLength(1)
    } finally {
      mm.mockRestore()
    }
  })
})
