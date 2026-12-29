import { describe, expect, it } from 'vitest'
import { dropLine } from './dropLine'

const box = (left: number, top: number, width: number, height: number) =>
  ({ getBoundingClientRect: () => ({ left, top, width, height }), closest: () => null }) as unknown as Element

describe('the drop line', () => {
  const container = box(100, 100, 600, 600)

  it('stands in the gap beside a card, or lies across the gap above and below', () => {
    const tile = box(100, 200, 200, 50)
    expect(dropLine(tile, 'left', container, 12)).toMatchObject({ left: -7, top: 100, width: 2, height: 50 })
    expect(dropLine(tile, 'right', container, 12)).toMatchObject({ left: 205, width: 2 })
    expect(dropLine(tile, 'above', container, 12)).toMatchObject({ top: 93, width: 200, height: 2 })
    expect(dropLine(tile, 'below', container, 12)).toMatchObject({ top: 155 })
  })
})
