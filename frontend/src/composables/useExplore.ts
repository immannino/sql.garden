// State shared by the Explore tab's panes: what each pane holds (saved) and the
// latest query results (not saved, and nothing runs until the user asks).
import { ensureServerTables } from './useServerTables'
import { boundSql, clearParamValues, paneParams, paramValues, tabParams, withHeaders } from './useParams'
import { computed, markRaw, reactive, ref, watch } from 'vue'
import { IS_DESKTOP } from '../lib/env'
import { isReadOnly } from '../lib/sqlText'
import { hasActiveOverride } from '../lib/exploreFilters'
import { connectionKey, type Connection } from '../lib/connection'
import { useDuckDB, type QueryResult } from './useDuckDB'
import { useQueryResults } from './useQueryResults'
import { useChartResults } from './useChartResults'
import { isTree, pane, restore, split, type Spot, type Tree } from '../lib/paneTree'
import type { CanvasNode, ChartNode } from '../stores/schema'
import { addPane, fromRows, type ExploreLayout } from '../lib/exploreLayout'

export interface PaneState { nodeId?: string; sql?: string; target?: { catalog: string; schema: string }; source?: string
  /** A chart pane's chart, as the canvas would hold it. */
  chart?: ChartNode
  /** What a chart pane saved before it had every setting; read once. */
  chartType?: string; x?: string; y?: string
  /** The query file this pane shows, and its SQL as last loaded or saved. */
  file?: string; base?: string }

/** One Explore tab: its own panes, and whether it's shown as a dashboard. */
export interface ExploreTab { id: string; name: string; tree: Tree; dashboard: boolean }

// Pane ids are unique across tabs, so everything per pane is kept by id alone.
const tabs = ref<ExploreTab[]>([firstTab()])
const activeId = ref(tabs.value[0].id)
const active = () => tabs.value.find((t) => t.id === activeId.value) ?? tabs.value[0]
const tree = computed<Tree>({ get: () => active().tree, set: (t) => { active().tree = t } })
const states = reactive<Record<string, PaneState>>({})
const results = reactive<Record<string, QueryResult | undefined>>({})
/** Pane-scoped results for NodePanes when an Explore tab filter overrides a variable,
 *  so filtered runs never overwrite the canvas tab's shared query/chart results. */
export interface NodePaneResult {
  columns: string[]
  columnTypes?: string[]
  rows: Record<string, unknown>[]
  totalRows?: number
  more?: boolean
  durationMs?: number
  truncated?: boolean
  error: string | null
  isRunning: boolean
}
const nodeResults = reactive<Record<string, NodePaneResult | undefined>>({})
const focused = ref('query-1')
/** Dashboard mode: look and refresh, nothing to edit or rearrange. */
const dashboard = computed<boolean>({ get: () => active().dashboard, set: (on) => { active().dashboard = on } })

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
const tabTimers = reactive<Record<string, number>>({})
const tabEvery = computed<number>({ get: () => tabTimers[activeId.value] ?? 0, set: (s) => { tabTimers[activeId.value] = s } })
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
  if (!target || target.schema) await ensureServerTables(sql)
  const call = target
    ? app.QueryPreviewIn(target.catalog, target.schema, sql, ROWS_KEPT)
    : app.QueryPreview(sql, ROWS_KEPT)
  onCancel(() => { call.cancel() })
  return (await call) as QueryResult
}

export interface NodeSource {
  id: string
  sql: string
  connection?: Connection
  inline?: boolean
  file?: string
}

/** Resolves what SQL a Canvas-card pane runs: its own query, or the source a chart reads. */
export function nodePaneSource(nodeId: string | undefined, nodes: readonly CanvasNode[]): NodeSource | undefined {
  if (!nodeId) return undefined
  const n = nodes.find((x) => x.id === nodeId)
  if (!n) return undefined
  if (n.kind === 'query') return { id: n.id, sql: n.sql, connection: n.connection, file: n.file }
  if (n.kind === 'chart') {
    if (!n.sourceId) return { id: n.id, sql: n.sql, connection: n.connection, inline: true }
    const s = nodes.find((x) => x.id === n.sourceId)
    if (s?.kind === 'query') return { id: s.id, sql: s.sql, connection: s.connection, file: s.file }
    if (s?.kind === 'data') return { id: s.id, sql: `SELECT * FROM "${s.name.replace(/"/g, '""')}"` }
  }
  return undefined
}

/** Finds which Explore tab owns a pane, defaulting to the active tab. */
function tabOf(paneId: string): string {
  for (const t of tabs.value) {
    if (paneIds(t.tree).includes(paneId)) return t.id
  }
  return activeId.value
}

/** Runs a Canvas-card pane. When a tab filter overrides one of its variables,
 *  keeps the result scoped to this pane instead of overwriting canvas results. */
async function runNodePane(paneId: string, src: NodeSource, opts?: { useTabOverrides?: boolean }): Promise<void> {
  if (!src.sql.trim()) return
  const overrides = opts?.useTabOverrides === false ? {} : paramValues(tabParams(tabOf(paneId)))
  if (hasActiveOverride(src.sql, overrides)) {
    if (nodeResults[paneId]?.isRunning) return
    nodeResults[paneId] = { columns: [], rows: [], error: null, isRunning: true }
    try {
      const r = await useDuckDB().queryPreview(boundSql(src, src.sql, overrides), undefined, src.connection)
      nodeResults[paneId] = {
        columns: r.columns ?? [],
        columnTypes: r.columnTypes,
        rows: markRaw(r.rows ?? []),
        totalRows: r.rowCount,
        more: r.more,
        durationMs: r.durationMs,
        truncated: r.truncated,
        error: null,
        isRunning: false,
      }
    } catch (e) {
      nodeResults[paneId] = {
        columns: [],
        rows: [],
        error: e instanceof Error ? e.message : String(e),
        isRunning: false,
      }
    }
    return
  }

  delete nodeResults[paneId]
  if (!src.inline) {
    const { results: qResults, setResult } = useQueryResults()
    if (qResults[src.id]?.isRunning) return
    setResult(src.id, { columns: [], rows: [], error: null, isRunning: true })
    try {
      const r = await useDuckDB().queryPreview(boundSql(src), undefined, src.connection)
      setResult(src.id, {
        columns: r.columns,
        columnTypes: r.columnTypes,
        rows: r.rows,
        totalRows: r.rowCount,
        more: r.more,
        durationMs: r.durationMs,
        truncated: r.truncated,
        error: null,
        isRunning: false,
      })
    } catch (e) {
      setResult(src.id, { columns: [], rows: [], error: e instanceof Error ? e.message : String(e), isRunning: false })
    }
    return
  }

  const { setChartResult } = useChartResults()
  try {
    const r = await useDuckDB().queryPreview(boundSql(src), undefined, src.connection)
    setChartResult(src.id, {
      columns: r.columns,
      rows: r.rows,
      totalRows: r.rowCount,
      more: r.more,
      durationMs: r.durationMs,
      truncated: r.truncated,
      error: null,
      isRunning: false,
      sql: `${connectionKey(src.connection)}\n${src.sql.trim()}`,
    })
  } catch (e) {
    setChartResult(src.id, { columns: [], rows: [], error: e instanceof Error ? e.message : String(e), isRunning: false })
  }
}

async function run(id: string, sql: string, target?: Target): Promise<void> {
  const r = runOf(id)
  const text = sql.trim()
  if (!text || r.running) return
  r.running = true
  r.error = ''
  r.cancelled = false
  r.last = undefined
  let stopped = false
  let abort = () => {}
  const onCancel = () => { stopped = true; abort() }
  cancels.set(id, onCancel)
  try {
    // A timer repeats this, with the values it ran with.
    const whole = states[id]?.sql ?? text
    const overrides = paramValues(tabParams(tabOf(id)))
    const bound = boundSql({ id: paneParams(id), sql: whole, connection: target }, withHeaders(text, whole), overrides)
    r.last = { sql: bound, target: target && { ...target } }
    const result = await start(bound, target, (cancel) => { abort = cancel; if (stopped) cancel() })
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
    if (cancels.get(id) === onCancel) cancels.delete(id)
  }
}

/** Stops a running query, and its timer so it isn't started again at once. */
function cancel(id: string) {
  every[id] = 0
  cancels.get(id)?.()
}

/** Forgets what a pane ran, so no result or timer outlives its SQL. */
function reset(id: string) {
  cancels.get(id)?.()
  delete runs[id]; delete results[id]; delete nodeResults[id]; delete every[id]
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

/** Schema on the left, a query over its chart on the right. */
function starter(ids = { schema: 'schema-1', query: 'query-1', chart: 'chart-1', outer: 'split-1', inner: 'split-2' }): Tree {
  const query = split(pane(ids.query, 'query'), ids.query, 'column', pane(ids.chart, 'chart'), ids.inner)
  return { kind: 'split', id: ids.outer, dir: 'row', ratio: 0.22, a: pane(ids.schema, 'schema'), b: query }
}

function firstTab(): ExploreTab {
  return { id: 'tab-1', name: 'Explore', tree: starter(), dashboard: false }
}

const paneIds = (t: Tree): string[] => (t.kind === 'pane' ? [t.id] : [...paneIds(t.a), ...paneIds(t.b)])

function addTab() {
  const taken = new Set(tabs.value.map((t) => t.name))
  let n = 2
  while (taken.has(`Explore ${n}`)) n++
  const name = taken.has('Explore') ? `Explore ${n}` : 'Explore'
  const tab: ExploreTab = {
    id: newId('tab'), name, dashboard: false,
    tree: starter({ schema: newId('schema'), query: newId('query'), chart: newId('chart'), outer: newId('split'), inner: newId('split') }),
  }
  tabs.value.push(tab)
  activeId.value = tab.id
}

// Panes closed from each tab, newest last. Their SQL and results stay in
// states and results, so reopening one brings them back.
const closed: Record<string, Spot[]> = {}
function noteClosed(spot: Spot) {
  (closed[activeId.value] ??= []).push(spot)
}

/** Puts the tab's last closed pane back, beside `beside` if its place is gone. */
function reopenPane(beside: string): string | undefined {
  const spot = closed[activeId.value]?.pop()
  if (!spot) return
  tree.value = restore(tree.value, spot) ?? split(tree.value, beside, 'row', spot.pane, newId('split'))
  return spot.pane.id
}

/** Closes a tab, stopping its queries. The last one stays. */
function closeTab(id: string) {
  const i = tabs.value.findIndex((t) => t.id === id)
  if (i < 0 || tabs.value.length < 2) return
  for (const p of paneIds(tabs.value[i].tree)) {
    cancel(p)
    delete states[p]; delete results[p]; delete nodeResults[p]; delete runs[p]; delete every[p]
  }
  for (const spot of closed[id] ?? []) {
    const p = spot.pane.id
    cancel(p)
    delete states[p]; delete results[p]; delete nodeResults[p]; delete runs[p]; delete every[p]
  }
  delete tabTimers[id]
  delete closed[id]
  clearParamValues(tabParams(id))
  const wasActive = activeId.value === id
  tabs.value.splice(i, 1)
  if (wasActive) activeId.value = tabs.value[Math.max(0, i - 1)].id
}

function renameTab(id: string, name: string) {
  const tab = tabs.value.find((t) => t.id === id)
  if (tab && name.trim()) tab.name = name.trim()
}

function selectTab(id: string) {
  if (tabs.value.some((t) => t.id === id)) activeId.value = id
}

/** The tab before (-1) or after (1) this one, wrapping round. */
function stepTab(by: 1 | -1) {
  const i = tabs.value.findIndex((t) => t.id === activeId.value)
  activeId.value = tabs.value[(i + by + tabs.value.length) % tabs.value.length].id
}

export function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`
}

// A template's tabs, for a workspace that has no layout of its own yet.
let fresh = false
let offered: ExploreLayout[] = []

function offer(layouts: ExploreLayout[]) {
  offered = layouts
  applyOffered()
}

function applyOffered() {
  if (!storageKey || !offered.length) return
  // Only for this workspace: never held over for the next one.
  const layouts = offered
  offered = []
  if (!fresh) return
  const made = layouts.flatMap((l): ExploreTab[] => {
    const built = Array.isArray(l?.rows) ? fromRows(l.rows.filter(Array.isArray), newId) : undefined
    if (!built) return []
    for (const [paneId, nodeId] of Object.entries(built.cards)) states[paneId] = { nodeId }
    return [{ id: newId('tab'), name: String(l.name || 'Dashboard'), tree: built.tree, dashboard: l.dashboard === true }]
  })
  if (!made.length) return
  fresh = false
  tabs.value = [...made, ...tabs.value]
  activeId.value = made[0].id
}

const cardsOnly = (t: ExploreTab) => paneIds(t.tree).every((id) => !!states[id]?.nodeId)

/**
 * A tab of cards in rows, as an agent asks for it. It takes the place of a tab
 * of that name that only shows cards; one with anything else in it is kept.
 */
function addCardTab(name: string, rows: string[][], asDashboard = false) {
  const built = fromRows(rows, newId)
  if (!built) return
  for (const [paneId, nodeId] of Object.entries(built.cards)) states[paneId] = { nodeId }
  const at = tabs.value.findIndex((t) => t.name === name && cardsOnly(t))
  let unique = name
  if (at < 0) for (let n = 2; tabs.value.some((t) => t.name === unique); n++) unique = `${name} ${n}`
  const tab: ExploreTab = { id: at < 0 ? newId('tab') : tabs.value[at].id, name: unique, tree: built.tree, dashboard: asDashboard }
  if (at < 0) tabs.value.push(tab)
  else tabs.value[at] = tab
  activeId.value = tab.id
}

/** Shows cards in Explore: added to the tab in view, or in a new tab of their own. */
function showCards(nodeIds: string[], newTab = false) {
  if (newTab) {
    const perRow = Math.ceil(Math.sqrt(nodeIds.length))
    const rows = Array.from({ length: Math.ceil(nodeIds.length / perRow) }, (_, i) => nodeIds.slice(i * perRow, (i + 1) * perRow))
    const built = fromRows(rows, newId)
    if (!built) return
    for (const [paneId, nodeId] of Object.entries(built.cards)) states[paneId] = { nodeId }
    addTab()
    active().tree = built.tree
    return
  }
  for (const nodeId of nodeIds) {
    const id = newId('card')
    states[id] = { nodeId }
    active().tree = addPane(active().tree, id, newId)
  }
  dashboard.value = false
}

/** Loads the layout saved for a workspace (the app's own canvases, or a folder). */
function load(workspaceKey: string) {
  const key = `explore:v1:${workspaceKey}`
  if (key === storageKey) return
  storageKey = key
  for (const id of Object.keys(closed)) delete closed[id]
  for (const id of Object.keys(states)) delete states[id]
  for (const id of Object.keys(results)) delete results[id]
  for (const id of Object.keys(nodeResults)) delete nodeResults[id]
  for (const id of Object.keys(runs)) { cancel(id); delete runs[id] }
  for (const id of Object.keys(every)) delete every[id]
  for (const id of Object.keys(tabTimers)) delete tabTimers[id]
  let saved: { tabs?: unknown; active?: string; tree?: unknown; states?: Record<string, PaneState>; dashboard?: unknown } = {}
  const stored = localStorage.getItem(key)
  fresh = stored === null
  try { saved = JSON.parse(stored ?? '{}') } catch { /* start fresh */ }
  tabs.value = savedTabs(saved)
  activeId.value = tabs.value.some((t) => t.id === saved.active) ? saved.active! : tabs.value[0].id
  Object.assign(states, saved.states ?? {})
  applyOffered()
}

function savedTabs(saved: { tabs?: unknown; tree?: unknown; dashboard?: unknown }): ExploreTab[] {
  const list = (Array.isArray(saved.tabs) ? saved.tabs : [])
    .filter((t): t is ExploreTab => !!t && typeof t.id === 'string' && isTree(t.tree))
    .map((t) => ({ id: t.id, name: String(t.name || 'Explore'), tree: t.tree, dashboard: t.dashboard === true }))
  if (list.length) return list
  // Saved before there could be more than one: it becomes the first tab.
  return [{ ...firstTab(), ...(isTree(saved.tree) ? { tree: saved.tree } : {}), dashboard: saved.dashboard === true }]
}

watch([tabs, activeId, states], () => {
  if (!storageKey) return
  try {
    localStorage.setItem(storageKey, JSON.stringify({ tabs: tabs.value, active: activeId.value, states }))
  } catch { /* storage full or denied */ }
}, { deep: true })

export function paneState(id: string): PaneState {
  if (!states[id]) states[id] = {}
  return states[id]
}

export function useExplore() {
  return { tabs, activeId, addTab, closeTab, renameTab, selectTab, stepTab, tree, results, nodeResults, focused, dashboard, runSaved, load, runs, run, runNodePane, tabOf, cancel, reset, every, tabEvery, tick, noteClosed, reopenPane, offer, showCards, addCardTab }
}
