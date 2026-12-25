import { describe, expect, it } from 'vitest'
import { paneChord } from './exploreKeys'

const key = (code: string, mods: Partial<KeyboardEvent> = {}) =>
  ({ code, key: code, metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, ...mods }) as KeyboardEvent
const cmd = { metaKey: true }

describe('paneChord', () => {
  it('matches Rex on macOS', () => {
    expect(paneChord(key('KeyD', cmd), true)).toEqual({ do: 'split', dir: 'row' })
    expect(paneChord(key('KeyD', { ...cmd, shiftKey: true }), true)).toEqual({ do: 'split', dir: 'column' })
    expect(paneChord(key('ArrowLeft', { ...cmd, altKey: true }), true)).toEqual({ do: 'focus', to: 'left' })
    expect(paneChord(key('ArrowUp', { ...cmd, altKey: true, shiftKey: true }), true)).toEqual({ do: 'move', to: 'up' })
    expect(paneChord(key('BracketRight', cmd), true)).toEqual({ do: 'cycle', by: 1 })
    expect(paneChord(key('BracketLeft', { ...cmd, shiftKey: true }), true)).toEqual({ do: 'tab', by: -1 })
    expect(paneChord(key('Enter', { ...cmd, shiftKey: true }), true)).toEqual({ do: 'zoom' })
    expect(paneChord(key('KeyW', cmd), true)).toEqual({ do: 'close' })
    expect(paneChord(key('KeyT', cmd), true)).toEqual({ do: 'new-tab' })
    expect(paneChord(key('KeyT', { ...cmd, shiftKey: true }), true)).toEqual({ do: 'reopen' })
  })

  it('uses Ctrl elsewhere, and leaves the editor its own keys', () => {
    expect(paneChord(key('KeyD', { ctrlKey: true }), false)).toEqual({ do: 'split', dir: 'row' })
    expect(paneChord(key('KeyD', { ctrlKey: true }), true)).toBeNull() // delete forward on macOS
    expect(paneChord(key('Enter', cmd), true)).toBeNull() // run the query
    expect(paneChord(key('ArrowLeft', cmd), true)).toBeNull() // start of line
    expect(paneChord(key('KeyD'), true)).toBeNull()
  })
})
