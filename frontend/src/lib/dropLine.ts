// Where the line goes that shows what letting go of a dragged card will do:
// upright in the gap beside a card, or across the whole row for a row of its own.

import type { Side } from './tileRows'

export interface DropLine {
  side: Side
  left: number
  top: number
  width: number
  height: number
}

/** The line's place inside `container`, for a drop at one side of `tile`. */
export function dropLine(tile: Element, side: Side, container: Element, gap: number): DropLine {
  const upright = side === 'left' || side === 'right'
  const box = (upright ? tile : tile.closest('[data-row]') ?? tile).getBoundingClientRect()
  const origin = container.getBoundingClientRect()
  const left = box.left - origin.left
  const top = box.top - origin.top
  if (upright) {
    return { side, left: left + (side === 'left' ? -gap / 2 : box.width + gap / 2) - 1, top, width: 2, height: box.height }
  }
  return { side, left, top: top + (side === 'above' ? -gap / 2 : box.height + gap / 2) - 1, width: box.width, height: 2 }
}
