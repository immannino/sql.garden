// How a chart looks, apart from where its data comes from. Shared by the
// preview window's draft and Explore's chart pane.
import type { ChartNode } from '../stores/schema'

export const DISPLAY_KEYS = [
  'chartType', 'xColumn', 'yColumn', 'colorColumn', 'labelColumn',
  'chartLabel', 'trueText', 'falseText', 'trueColor', 'falseColor',
  'conditions', 'mermaidCode', 'matrixColumns', 'tableColumnConfigs',
] as const

export type ChartDisplay = Pick<ChartNode, typeof DISPLAY_KEYS[number]>

/** A plain copy of a chart's display settings, those that are set. */
export function displayOf(chart: ChartNode): ChartDisplay {
  const out: Record<string, unknown> = {}
  for (const k of DISPLAY_KEYS) if (chart[k] !== undefined) out[k] = JSON.parse(JSON.stringify(chart[k]))
  return out as ChartDisplay
}
