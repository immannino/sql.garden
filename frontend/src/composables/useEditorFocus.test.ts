import { afterEach, describe, expect, it, vi } from 'vitest'
import { focusEditorOf, takeEditorFocus } from './useEditorFocus'

describe('focusing a new card\'s editor', () => {
  afterEach(() => vi.useRealTimers())

  it('goes to the card asked for, once', () => {
    focusEditorOf('a')
    expect(takeEditorFocus('b')).toBe(false)
    expect(takeEditorFocus('a')).toBe(true)
    expect(takeEditorFocus('a')).toBe(false)
  })

  it('lapses if the card mounts much later', () => {
    vi.useFakeTimers()
    focusEditorOf('a')
    vi.advanceTimersByTime(5000)
    expect(takeEditorFocus('a')).toBe(false)
  })
})
