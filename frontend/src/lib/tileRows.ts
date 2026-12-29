// Cards side by side in a view. A view keeps its cards in one order; a card
// marked "beside" shares a row with the one before it, and widths are columns
// of twelve.

export const COLUMNS = 12
export const MIN_SPAN = 3
export const MAX_IN_ROW = COLUMNS / MIN_SPAN

export type Side = 'left' | 'right' | 'above' | 'below'

/**
 * Items in order, grouped into rows. `group` names what an item may share a row
 * with (its section), or null for one that always has a row to itself.
 */
export function rowsOf<T>(items: readonly T[], isBeside: (item: T) => boolean, group: (item: T) => string | null): T[][] {
  const rows: T[][] = []
  for (const item of items) {
    const row = rows[rows.length - 1]
    const key = group(item)
    if (row && key !== null && row.length < MAX_IN_ROW && isBeside(item) && group(row[0]) === key) row.push(item)
    else rows.push([item])
  }
  return rows
}

export const besideOf = (rows: readonly string[][]) => rows.flatMap((row) => row.slice(1))

/** Widths that share a row equally. */
const even = (row: readonly string[]) => Object.fromEntries(row.map((id) => [id, Math.floor(COLUMNS / row.length)]))

/**
 * Rows after dropping a card at one side of another. Rows that gain or lose a
 * card are shared out equally, and a card left on its own gets its usual width
 * back. Null when it can't go there.
 */
export function placeBeside(
  rows: readonly string[][],
  widths: Readonly<Record<string, number>>,
  id: string,
  target: string,
  side: Side,
): { rows: string[][]; widths: Record<string, number> } | null {
  if (id === target) return null
  const from = rows.find((row) => row.includes(id))
  const next = rows.map((row) => row.filter((c) => c !== id))
  const at = next.findIndex((row) => row.includes(target))
  if (at < 0) return null
  const sized = { ...widths }
  const left = from?.filter((c) => c !== id) ?? []
  if (from && from.length > 1) {
    if (left.length > 1) Object.assign(sized, even(left))
    else delete sized[left[0]]
  }
  if (side === 'left' || side === 'right') {
    const row = next[at]
    if (row.length >= MAX_IN_ROW) return null
    row.splice(row.indexOf(target) + (side === 'right' ? 1 : 0), 0, id)
    Object.assign(sized, even(row))
  } else {
    next.splice(side === 'below' ? at + 1 : at, 0, [id])
    if (from && from.length > 1) delete sized[id]
  }
  return { rows: next.filter((row) => row.length), widths: sized }
}

/**
 * A row's widths after dragging the right edge of one card to `wanted` columns.
 * The card to its right gives or takes the difference; the last one only
 * changes itself.
 */
export function resizeInRow(spans: readonly number[], index: number, wanted: number): number[] {
  const next = [...spans]
  const neighbour = index + 1 < spans.length ? index + 1 : -1
  const room = neighbour >= 0
    ? spans[index] + spans[neighbour] - MIN_SPAN
    : COLUMNS - spans.reduce((sum, s, i) => (i === index ? sum : sum + s), 0)
  next[index] = Math.max(MIN_SPAN, Math.min(Math.round(wanted), room))
  if (neighbour >= 0) next[neighbour] = spans[index] + spans[neighbour] - next[index]
  return next
}

/** Which side of a box a point is nearest to, for dropping there. */
export function sideOf(rect: DOMRect, x: number, y: number): Side {
  const across = (x - rect.left) / (rect.width || 1)
  if (across < 0.25) return 'left'
  if (across > 0.75) return 'right'
  return y < rect.top + rect.height / 2 ? 'above' : 'below'
}
