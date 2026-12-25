// @vitest-environment happy-dom
import { describe, it, expect, vi, afterEach } from 'vitest'
import { startDirtyCheckAutosave } from './autosave'

afterEach(() => { vi.useRealTimers() })

describe('startDirtyCheckAutosave', () => {
  it('does not save the initial (just-loaded) state', () => {
    vi.useFakeTimers()
    const save = vi.fn()
    const s = startDirtyCheckAutosave(() => 'a', save, 1000)
    vi.advanceTimersByTime(5000)
    expect(save).not.toHaveBeenCalled()
    s.stop()
  })

  it('saves once per change, at most once per interval', () => {
    vi.useFakeTimers()
    let state = 'a'
    const save = vi.fn()
    const s = startDirtyCheckAutosave(() => state, save, 1000)
    state = 'b'; state = 'c'
    vi.advanceTimersByTime(999)
    expect(save).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(save).toHaveBeenCalledTimes(1)
    expect(save).toHaveBeenLastCalledWith('c')
    vi.advanceTimersByTime(3000)
    expect(save).toHaveBeenCalledTimes(1)
    s.stop()
  })

  it('flushes pending changes on pagehide and stops cleanly', () => {
    vi.useFakeTimers()
    let state = 'a'
    const save = vi.fn()
    const s = startDirtyCheckAutosave(() => state, save, 1000)
    state = 'b'
    window.dispatchEvent(new Event('pagehide'))
    expect(save).toHaveBeenCalledWith('b')
    s.stop()
    state = 'c'
    vi.advanceTimersByTime(5000)
    window.dispatchEvent(new Event('pagehide'))
    expect(save).toHaveBeenCalledTimes(1)
  })
})
