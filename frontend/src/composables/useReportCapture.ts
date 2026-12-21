import type { ChartCapture } from '../lib/report'

/**
 * Chart cards register how to hand their drawn chart to a report export.
 * Only mounted cards are registered; the export pins every chart so each
 * mounts and draws first.
 */
type Capture = () => ChartCapture | null
const captures = new Map<string, Capture>()

export function registerReportCapture(id: string, fn: Capture): () => void {
  captures.set(id, fn)
  return () => { if (captures.get(id) === fn) captures.delete(id) }
}

/** The chart's capture, or null while it isn't mounted or hasn't drawn yet. */
export function captureChart(id: string): ChartCapture | null {
  return captures.get(id)?.() ?? null
}
