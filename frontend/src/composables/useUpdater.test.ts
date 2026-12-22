import { describe, it, expect, vi, beforeEach } from 'vitest'

const InstallUpdate = vi.fn()
const CheckForUpdate = vi.fn()
vi.mock('../../bindings/sql.garden/app', () => ({ InstallUpdate, CheckForUpdate }))

let report: (e: { data: number }) => void = () => {}
const stop = vi.fn()
vi.mock('@wailsio/runtime', () => ({ Events: { On: (_: string, cb: typeof report) => { report = cb; return stop } } }))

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

  it('shows how far the download is, then stops listening', async () => {
    const u = useUpdater()
    u.onInstall(async () => {}, () => {})
    const seen: string[] = []
    InstallUpdate.mockImplementation(async () => {
      seen.push(u.status.value)
      for (const data of [42, 100]) { report({ data }); seen.push(u.status.value) }
    })
    await u.install()
    expect(seen).toEqual(['Downloading …', 'Downloading … 42%', 'Installing …'])
    expect(stop).toHaveBeenCalled()
  })

  it('reports a failed check', async () => {
    CheckForUpdate.mockRejectedValue(new Error('offline'))
    const u = useUpdater()
    expect(await u.check()).toBeNull()
    expect(u.checkFailed.value).toBe(true)
  })
})
