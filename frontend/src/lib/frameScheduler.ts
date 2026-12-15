/**
 * Coalesces high-frequency work (pointer moves, wheel bursts, resize) into at
 * most one run per animation frame. `flush()` runs pending work immediately —
 * call it at the end of a gesture so the final state is applied synchronously.
 */
export interface FrameScheduler {
  schedule(): void
  flush(): void
  cancel(): void
  readonly pending: boolean
}

export function createFrameScheduler(run: () => void): FrameScheduler {
  let handle: number | null = null
  const fire = () => { handle = null; run() }
  return {
    schedule() {
      if (handle === null) handle = requestAnimationFrame(fire)
    },
    flush() {
      if (handle === null) return
      cancelAnimationFrame(handle)
      fire()
    },
    cancel() {
      if (handle !== null) cancelAnimationFrame(handle)
      handle = null
    },
    get pending() { return handle !== null },
  }
}
