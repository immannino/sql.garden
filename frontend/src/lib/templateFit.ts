import { watch, type WatchStopHandle } from 'vue'
import type { CanvasNode } from '../stores/schema'

export interface TemplateFitOptions {
  initialDelayMs?: number
  settleDelayMs?: number
  maxWaitMs?: number
}

/**
 * Fits a newly loaded template canvas once after cards finish sizing.
 * Watches node dimensions (w/h) and waits until they settle (or maxWaitMs
 * elapses), then calls `fit` once and stops watching. Returns a cancel handle.
 */
export function scheduleTemplateFit(
  getNodes: () => CanvasNode[],
  fit: () => void,
  opts: TemplateFitOptions = {},
): () => void {
  const initialDelay = opts.initialDelayMs ?? 250
  const settleDelay = opts.settleDelayMs ?? 150
  const maxWait = opts.maxWaitMs ?? 800

  let done = false
  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  let maxTimer: ReturnType<typeof setTimeout> | null = null
  let stopWatch: WatchStopHandle | null = null

  const cancel = () => {
    done = true
    if (debounceTimer !== null) { clearTimeout(debounceTimer); debounceTimer = null }
    if (maxTimer !== null) { clearTimeout(maxTimer); maxTimer = null }
    stopWatch?.()
    stopWatch = null
  }

  const runOnce = () => {
    if (done) return
    cancel()
    fit()
  }

  const sizeSignature = () =>
    getNodes()
      .map((n) => `${n.id}:${'w' in n ? (n.w ?? '') : ''}:${'h' in n ? (n.h ?? '') : ''}`)
      .join('|')

  stopWatch = watch(sizeSignature, () => {
    if (done) return
    if (debounceTimer !== null) clearTimeout(debounceTimer)
    debounceTimer = setTimeout(runOnce, settleDelay)
  })

  debounceTimer = setTimeout(runOnce, initialDelay)
  maxTimer = setTimeout(runOnce, maxWait)

  return cancel
}
