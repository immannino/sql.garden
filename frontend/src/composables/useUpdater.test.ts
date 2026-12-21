import { describe, it, expect, vi, beforeEach } from 'vitest'

const InstallUpdate = vi.fn()
const CheckForUpdate = vi.fn()
vi.mock('../../bindings/sql.garden/app', () => ({ InstallUpdate, CheckForUpdate }))

const { useUpdater } = await import('./useUpdater')

describe('useUpdater', () => {
  beforeEach(() => { InstallUpdate.mockReset(); CheckForUpdate.mockReset() })

  it('saves the canvas before installing', async () => {
    const order: string[] = []
    const u = useUpdater()
    u.onInstall(async () => { order.push('save') }, () => order.push('resume'))
    InstallUpdate.mockImplementation(async () => { order.push('install') })
    await u.install()
    expect(order).toEqual(['save', 'install'])
    expect(u.installError.value).toBe('')
  })

  it('resumes autosave and shows why when the install fails', async () => {
    const resume = vi.fn()
    const u = useUpdater()
    u.onInstall(async () => {}, resume)
    InstallUpdate.mockRejectedValue(new Error("the update's code signature isn't valid; not installing it"))
    await u.install()
    expect(resume).toHaveBeenCalledOnce()
    expect(u.installError.value).toContain('not installing it')
    expect(u.installing.value).toBe(false)
  })

  it('reports a failed check', async () => {
    CheckForUpdate.mockRejectedValue(new Error('offline'))
    const u = useUpdater()
    expect(await u.check()).toBeNull()
    expect(u.checkFailed.value).toBe(true)
  })
})
