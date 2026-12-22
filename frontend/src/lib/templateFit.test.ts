import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { reactive, nextTick } from 'vue'
import { scheduleTemplateFit } from './templateFit'
import type { CanvasNode } from '../stores/schema'

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

describe('scheduleTemplateFit', () => {
  it('fits once after initialDelay when no cards resize', () => {
    const nodes = reactive<CanvasNode[]>([
      { kind: 'table', id: 't1', name: 't1', x: 0, y: 0, color: '#fff', columns: [] },
    ])
    const fit = vi.fn()
    scheduleTemplateFit(() => nodes, fit, { initialDelayMs: 200, settleDelayMs: 100, maxWaitMs: 600 })

    vi.advanceTimersByTime(199)
    expect(fit).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(fit).toHaveBeenCalledTimes(1)

    // Later resizes never trigger a second fit
    nodes[0].w = 500
    vi.advanceTimersByTime(1000)
    expect(fit).toHaveBeenCalledTimes(1)
  })

  it('waits until card sizes settle before fitting once', async () => {
    const nodes = reactive<CanvasNode[]>([
      { kind: 'query', id: 'q1', name: 'q1', x: 0, y: 0, color: '#fff', sql: 'SELECT 1' },
    ])
    const fit = vi.fn()
    scheduleTemplateFit(() => nodes, fit, { initialDelayMs: 200, settleDelayMs: 150, maxWaitMs: 800 })

    vi.advanceTimersByTime(100)
    nodes[0].w = 420
    nodes[0].h = 260
    await nextTick()

    // Still waiting for settleDelay (150ms from t=100 -> t=250)
    vi.advanceTimersByTime(140)
    expect(fit).not.toHaveBeenCalled()

    vi.advanceTimersByTime(15)
    expect(fit).toHaveBeenCalledTimes(1)
  })

  it('caps total wait at maxWaitMs even if sizes keep changing', async () => {
    const nodes = reactive<CanvasNode[]>([
      { kind: 'query', id: 'q1', name: 'q1', x: 0, y: 0, color: '#fff', sql: 'SELECT 1' },
    ])
    const fit = vi.fn()
    scheduleTemplateFit(() => nodes, fit, { initialDelayMs: 200, settleDelayMs: 150, maxWaitMs: 500 })

    for (let i = 1; i <= 4; i++) {
      vi.advanceTimersByTime(100)
      nodes[0].h = 100 + i * 20
      await nextTick()
    }
    expect(fit).not.toHaveBeenCalled()
    vi.advanceTimersByTime(100)
    expect(fit).toHaveBeenCalledTimes(1)
  })

  it('cancel stops the pending fit', () => {
    const nodes = reactive<CanvasNode[]>([])
    const fit = vi.fn()
    const cancel = scheduleTemplateFit(() => nodes, fit, { initialDelayMs: 200, settleDelayMs: 100, maxWaitMs: 600 })
    cancel()
    vi.advanceTimersByTime(1000)
    expect(fit).not.toHaveBeenCalled()
  })
})
