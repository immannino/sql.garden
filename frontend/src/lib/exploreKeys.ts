import type { Direction } from './paneTree'

// Explore's direct keys are Rex's defaults (⌘ on macOS, Ctrl elsewhere), so
// the two feel the same under the hand.
export type PaneChord =
  | { do: 'split'; dir: 'row' | 'column' }
  | { do: 'focus'; to: Direction }
  | { do: 'move'; to: Direction }
  | { do: 'cycle'; by: 1 | -1 }
  | { do: 'tab'; by: 1 | -1 }
  | { do: 'zoom' | 'close' | 'new-tab' | 'reopen' }

const ARROWS: Record<string, Direction> = { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' }

export function paneChord(e: KeyboardEvent, mac: boolean): PaneChord | null {
  const mod = mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
  if (!mod) return null
  const arrow = ARROWS[e.key]
  if (e.altKey) return arrow ? { do: e.shiftKey ? 'move' : 'focus', to: arrow } : null
  // e.code: Shift changes what a key types.
  switch (e.code) {
    case 'KeyD': return { do: 'split', dir: e.shiftKey ? 'column' : 'row' }
    case 'BracketRight': return { do: e.shiftKey ? 'tab' : 'cycle', by: 1 }
    case 'BracketLeft': return { do: e.shiftKey ? 'tab' : 'cycle', by: -1 }
    case 'Enter': return e.shiftKey ? { do: 'zoom' } : null
    case 'KeyW': return e.shiftKey ? null : { do: 'close' }
    case 'KeyT': return { do: e.shiftKey ? 'reopen' : 'new-tab' }
  }
  return null
}
