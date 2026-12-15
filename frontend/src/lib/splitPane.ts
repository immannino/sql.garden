// Editor / results splitter maths for the full-screen query view.

export type ResultsPos = 'bottom' | 'right' | 'left'

export const MIN_RESULTS_PX = 100
export const MIN_EDITOR_PX = 80

interface Box { left: number; top: number; width: number; height: number }

/** Clamp a results share so both panes keep their minimum size. */
export function clampSplit(frac: number, totalPx: number): number {
  if (totalPx <= MIN_RESULTS_PX + MIN_EDITOR_PX) return 0.5
  const lo = MIN_RESULTS_PX / totalPx
  const hi = 1 - MIN_EDITOR_PX / totalPx
  return Math.min(hi, Math.max(lo, frac))
}

/** Results share of the split body for a pointer position over it. */
export function splitFromPointer(pos: ResultsPos, box: Box, clientX: number, clientY: number): number {
  if (pos === 'bottom') return clampSplit((box.top + box.height - clientY) / box.height, box.height)
  if (pos === 'right') return clampSplit((box.left + box.width - clientX) / box.width, box.width)
  return clampSplit((clientX - box.left) / box.width, box.width)
}
