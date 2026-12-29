// What a dashboard shows and how wide each tile starts.

import type { CanvasNode, TileWidth } from '../stores/schema'

export const TILE_WIDTHS: TileWidth[] = ['third', 'half', 'full']
export const REFRESH_SECONDS = [0, 30, 60, 300]

/** The kinds of card a dashboard draws. Tables and imports stay on the canvas. */
export const ON_DASHBOARD = new Set<CanvasNode['kind']>(['query', 'chart', 'test', 'markdown', 'section'])

export function defaultWidth(node: CanvasNode): TileWidth {
  if (node.kind === 'test') return 'third'
  if (node.kind === 'chart') return ['number', 'boolean', 'conditional'].includes(node.chartType) ? 'third' : 'half'
  return 'full'
}
