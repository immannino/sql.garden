import { describe, it, expect } from 'vitest'
import { clampSplit, splitFromPointer, MIN_RESULTS_PX, MIN_EDITOR_PX } from './splitPane'

const box = { left: 100, top: 50, width: 1000, height: 600 }

describe('splitFromPointer', () => {
  it('results at bottom: share is the distance from the bottom edge', () => {
    expect(splitFromPointer('bottom', box, 0, 50 + 300)).toBeCloseTo(0.5)
    expect(splitFromPointer('bottom', box, 0, 50 + 450)).toBeCloseTo(0.25)
  })
  it('results at right / left: share follows the side the results are on', () => {
    expect(splitFromPointer('right', box, 100 + 700, 0)).toBeCloseTo(0.3)
    expect(splitFromPointer('left', box, 100 + 700, 0)).toBeCloseTo(0.7)
  })
  it('keeps both panes at their minimum size', () => {
    expect(splitFromPointer('bottom', box, 0, 10_000)).toBeCloseTo(MIN_RESULTS_PX / 600)
    expect(splitFromPointer('bottom', box, 0, -10_000)).toBeCloseTo(1 - MIN_EDITOR_PX / 600)
  })
})

describe('clampSplit', () => {
  it('falls back to half when there is no room for both minimums', () => {
    expect(clampSplit(0.9, 150)).toBe(0.5)
  })
})
