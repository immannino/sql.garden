// What a dashboard shows, and how wide and in which rows its tiles start.

import type { CanvasNode } from '../stores/schema'
import { COLUMNS, MAX_IN_ROW } from './tileRows'

export const REFRESH_SECONDS = [0, 30, 60, 300]

/** The kinds of card a dashboard draws. Tables and imports stay on the canvas. */
export const ON_DASHBOARD = new Set<CanvasNode['kind']>(['query', 'chart', 'test', 'markdown', 'section'])

/** A tile's usual width, in columns of twelve. */
export function defaultSpan(node: CanvasNode): number {
  if (node.kind === 'test') return 4
  if (node.kind === 'chart') return ['number', 'boolean', 'conditional'].includes(node.chartType) ? 4 : 6
  return COLUMNS
}

/** The cards that share a row when a new dashboard packs them left to right. */
export function packedBeside(cards: readonly CanvasNode[]): string[] {
  const beside: string[] = []
  let used = 0
  let count = 0
  for (const card of cards) {
    const span = card.kind === 'section' ? COLUMNS : defaultSpan(card)
    if (used && used + span <= COLUMNS && count < MAX_IN_ROW) {
      beside.push(card.id)
      used += span
      count++
    } else {
      used = span
      count = 1
    }
  }
  return beside
}
