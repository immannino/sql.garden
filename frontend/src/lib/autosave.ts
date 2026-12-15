/**
 * Dirty-check autosave. Instead of a deep reactive watcher (which walks every
 * node of every canvas on *each* mutation — ~5 ms per keystroke commit at 1000
 * nodes), serialize the persisted shape on a timer and save only when it
 * differs from what was last saved. Mutations themselves cost nothing, and
 * changes to non-persisted fields never trigger a save.
 *
 * `serialize` should read raw (toRaw) state so it doesn't go through reactive
 * proxies or register dependencies.
 */
export interface AutoSaver {
  /** Save now if the state changed since the last save. */
  flush(): void
  stop(): void
}

export function startDirtyCheckAutosave(
  serialize: () => string,
  save: (json: string) => void,
  intervalMs = 1000,
): AutoSaver {
  let last = serialize() // current state is what was just loaded
  const flush = () => {
    const next = serialize()
    if (next === last) return
    last = next
    save(next)
  }
  const timer = setInterval(flush, intervalMs)
  const onHide = () => { if (document.visibilityState === 'hidden') flush() }
  window.addEventListener('pagehide', flush)
  window.addEventListener('beforeunload', flush)
  document.addEventListener('visibilitychange', onHide)
  return {
    flush,
    stop() {
      clearInterval(timer)
      window.removeEventListener('pagehide', flush)
      window.removeEventListener('beforeunload', flush)
      document.removeEventListener('visibilitychange', onHide)
    },
  }
}
