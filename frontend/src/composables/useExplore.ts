// State shared by the Explore tab's panes: what each pane holds (saved) and the
// latest query results (not saved, and nothing runs until the user asks).
import { reactive, ref, watch } from 'vue'
import { IS_DESKTOP } from '../lib/env'
import { isReadOnly } from '../lib/sqlText'
import { useDuckDB, type QueryResult } from './useDuckDB'
import { isTree, pane, split, type Tree } from '../lib/paneTree'

export interface PaneState { nodeId?: string; sql?: string; target?: { catalog: string; schema: string }; source?: string; chartType?: string; x?: string; y?: string }

const tree = ref<Tree>(starter())
const states = reactive<Record<string, PaneState>>({})
const results = reactive<Record<string, QueryResult | undefined>>({})
const focused = ref('query-1')
/** Dashboard mode: look and refresh, nothing to edit or rearrange. */
const dashboard = ref(false)

// Runs live here, not in the panes, so they carry on while the tab is hidden.
// Nothing below is saved: a restart never runs or re-runs anything.
export interface Target { catalog: string; schema: string }
export interface Run {
  running: boolean
  error: string
  cancelled: boolean
  /** What last ran, which is what a timed re-run repeats. */
  last?: { sql: string; target?: Target }
  finishedAt: number
}
const runs = reactive<Record<string, Run>>({})
const cancels = new Map<string, () => void>()
/** Seconds between re-runs: per pane, or the tab's when a pane has none. */
const every = reactive<Record<string, number>>({})
const tabEvery = ref(0)
export const ROWS_KEPT = 5000

// Read it back after creating it: `??=` would hand out the plain object, whose
// changes nothing notices.
function runOf(id: string): Run {
  if (!runs[id]) runs[id] = { running: false, error: '', cancelled: false, finishedAt: 0 }
  return runs[id]
}

/** Starts the query; on the desktop it can be cancelled. */
async function start(sql: string, target: Target | undefined, onCancel: (cancel: () => void) => void): Promise<QueryResult> {
  if (!IS_DESKTOP) return useDuckDB().queryPreview(sql, ROWS_KEPT)
  const app = await import('../../bindings/sql.garden/app')
  const call = target
    ? app.QueryPreviewIn(target.catalog, target.schema, sql, ROWS_KEPT)
    : app.QueryPreview(sql, ROWS_KEPT)
  onCancel(() => { call.cancel() })
  return (await call) as QueryResult
}

async function run(id: string, sql: string, target?: Target): Promise<void> {
  const r = runOf(id)
  const text = sql.trim()
  if (!text || r.running) return
  r.running = true
  r.error = ''
  r.cancelled = false
  r.last = { sql: text, target: target && { ...target } }
  let stopped = false
  let abort = () => {}
  cancels.set(id, () => { stopped = true; abort() })
  try {
    const result = await start(text, target, (cancel) => { abort = cancel; if (stopped) cancel() })
    if (!stopped) results[id] = result
  } catch (e) {
    if (!stopped) {
      r.error = e instanceof Error ? e.message : String(e)
      results[id] = undefined
    }
  } finally {
    r.running = false
    r.cancelled = stopped
    r.finishedAt = Date.now()
    cancels.delete(id)
  }
}

/** Stops a running query, and its timer so it isn't started again at once. */
function cancel(id: string) {
  every[id] = 0
  cancels.get(id)?.()
}

/**
 * Runs each query pane's saved SQL: what Dashboard mode offers after a restart,
 * since nothing runs by itself. Only reads, as with the timer.
 */
function runSaved(ids: string[]) {
  for (const id of ids) {
    const state = states[id]
    if (state?.sql && isReadOnly(state.sql)) run(id, state.sql, state.target)
  }
}

/** Re-runs every query pane that is due. Only reads are repeated. */
function tick(ids: string[], now = Date.now()) {
  for (const id of ids) {
    const r = runs[id]
    const seconds = every[id] ?? tabEvery.value
    if (!seconds || !r?.last || r.running || now - r.finishedAt < seconds * 1000) continue
    if (isReadOnly(r.last.sql)) run(id, r.last.sql, r.last.target)
  }
}
let storageKey = ''

function starter(): Tree {
  const query = split(pane('query-1', 'query'), 'query-1', 'column', pane('chart-1', 'chart'), 'split-2')
  return { kind: 'split', id: 'split-1', dir: 'row', ratio: 0.22, a: pane('schema-1', 'schema'), b: query }
}

export function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`
}

/** Loads the layout saved for a workspace (the app's own canvases, or a folder). */
function load(workspaceKey: string) {
  const key = `explore:v1:${workspaceKey}`
  if (key === storageKey) return
  storageKey = key
  for (const id of Object.keys(states)) delete states[id]
  for (const id of Object.keys(results)) delete results[id]
  for (const id of Object.keys(runs)) { cancel(id); delete runs[id] }
  for (const id of Object.keys(every)) delete every[id]
  tabEvery.value = 0
  let saved: { tree?: unknown; states?: Record<string, PaneState>; dashboard?: unknown } = {}
  try { saved = JSON.parse(localStorage.getItem(key) ?? '{}') } catch { /* start fresh */ }
  tree.value = isTree(saved.tree) ? saved.tree : starter()
  Object.assign(states, saved.states ?? {})
  dashboard.value = saved.dashboard === true
}

watch([tree, states, dashboard], () => {
  if (!storageKey) return
  try {
    localStorage.setItem(storageKey, JSON.stringify({ tree: tree.value, states, dashboard: dashboard.value }))
  } catch { /* storage full or denied */ }
}, { deep: true })

export function paneState(id: string): PaneState {
  if (!states[id]) states[id] = {}
  return states[id]
}

export function useExplore() {
  return { tree, results, focused, dashboard, runSaved, load, runs, run, cancel, every, tabEvery, tick }
}
