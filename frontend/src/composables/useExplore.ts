// State shared by the Explore tab's panes: what each pane holds (saved) and the
// latest query results (not saved, and nothing runs until the user asks).
import { ensureServerTables } from './useServerTables'
import { boundSql, clearParamValues, paneParams, paramValues, setParamValues, tabParams, withHeaders } from './useParams'
import { computed, markRaw, reactive, ref, toRaw, watch } from 'vue'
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

/**
 * Splits and closes made by `change`, as something that can be undone. What the
 * panes held is kept either way, but nothing runs again.
 */
function layoutStep(change: () => void): { undo: () => void; redo: () => void } | undefined {
  const id = activeId.value
  const before = tree.value
  change()
  const after = tree.value
  if (after === before) return
  const show = (next: typeof before) => () => {
    const tab = tabs.value.find((t) => t.id === id)
    if (!tab) return
    activeId.value = id
    tree.value = next
    // A pane that's back isn't there to be reopened.
    const shown = new Set(paneIds(next))
    closed[id] = (closed[id] ?? []).filter((spot) => !shown.has(spot.pane.id))
  }
  return { undo: show(before), redo: show(after) }
}

/** Puts the tab's last closed pane back, beside `beside` if its place is gone. */
function reopenPane(beside: string): string | undefined {
  const spot = closed[activeId.value]?.pop()
  if (!spot) return
  tree.value = restore(tree.value, spot) ?? split(tree.value, beside, 'row', spot.pane, newId('split'))
  return spot.pane.id
}

/**
 * Closes a tab, stopping its queries. The last one stays. Returns how to take
 * that back: what the tab's panes held is kept, but nothing runs again.
 */
function closeTab(id: string): { undo: () => void; redo: () => void } | undefined {
  markMoved() // closing is a choice the old layout mustn't undo
  const i = tabs.value.findIndex((t) => t.id === id)
  if (i < 0 || tabs.value.length < 2) return
  const tab = tabs.value[i]
  // What closing drops, kept to put back.
  let kept: (() => void)[] = []
  const stash = <T>(from: Record<string, T>, key: string) => {
    const value = toRaw(from)[key]
    if (value !== undefined) kept.push(() => { from[key] = value })
    delete from[key]
  }
  const take = () => {
    const at = tabs.value.findIndex((t) => t.id === id)
    if (at < 0 || tabs.value.length < 2) return
    const panes = [...paneIds(tabs.value[at].tree), ...(closed[id] ?? []).map((spot) => spot.pane.id)]
    kept = []
    for (const p of panes) {
      cancel(p)
      stash(states, p); stash(results, p); stash(nodeResults, p)
      delete runs[p]; delete every[p]
    }
    const filters = { ...paramValues(tabParams(id)) }
    if (Object.keys(filters).length) kept.push(() => setParamValues(tabParams(id), filters))
    clearParamValues(tabParams(id))
    delete tabTimers[id]
    const wasActive = activeId.value === id
    tabs.value.splice(at, 1)
    if (wasActive) activeId.value = tabs.value[Math.max(0, at - 1)].id
  }
  take()
  const put = () => {
    if (tabs.value.some((t) => t.id === id)) return
    for (const back of kept) back()
    tabs.value.splice(i, 0, tab)
    activeId.value = id
  }
  return { undo: put, redo: take }
}

/** New ids for a tab's layout and panes, so a copy shares nothing with it. */
function freshTab(saved: SavedTab, name: string, nodeIds: Record<string, string>): { tab: ExploreTab; panes: Record<string, PaneState> } {
  const panes: Record<string, PaneState> = {}
  const copy = (t: Tree): Tree => {
    if (t.kind !== 'pane') return { ...t, id: newId('split'), a: copy(t.a), b: copy(t.b) }
    const id = newId(t.view)
    const from = saved.panes?.[t.id]
    if (from) {
      const state = JSON.parse(JSON.stringify(from)) as PaneState
      if (state.nodeId) state.nodeId = nodeIds[state.nodeId] ?? state.nodeId
      panes[id] = state
    }
    return { ...t, id }
  }
  return { tab: { id: newId('tab'), name, dashboard: saved.dashboard === true, tree: copy(saved.tree) }, panes }
}

/** Adds a tab, shows it, and returns how to take that back. */
function insertTab({ tab, panes }: ReturnType<typeof freshTab>, at: number) {
  Object.assign(states, panes)
  tabs.value.splice(at, 0, tab)
  activeId.value = tab.id
  markMoved()
  let closed: ReturnType<typeof closeTab>
  return { undo: () => { closed = closeTab(tab.id) }, redo: () => closed?.undo() }
}

/** One tab as it would be saved. */
function savedTab(id: string): SavedTab | undefined {
  const t = tabs.value.find((t) => t.id === id)
  if (!t) return
  const all = toRaw(states)
  const tree = toRaw(t).tree
  return JSON.parse(JSON.stringify({
    id: t.id, name: t.name, dashboard: t.dashboard, tree,
    panes: Object.fromEntries(paneIds(tree).filter((p) => all[p]).map((p) => [p, all[p]])),
  })) as SavedTab
}

/** `name`, or the first "name copy" no tab has yet. */
function freeName(name: string): string {
  const taken = new Set(tabs.value.map((t) => t.name))
  let free = name
  for (let i = 1; taken.has(free); i++) free = i === 1 ? `${name} copy` : `${name} copy ${i}`
  return free
}

function duplicateTab(id: string) {
  const saved = savedTab(id)
  if (!saved) return
  return insertTab(freshTab(saved, freeName(saved.name), {}), tabs.value.findIndex((t) => t.id === id) + 1)
}

/**
 * Adds tabs from an imported file, pointing their panes at the imported cards.
 * A file's panes don't get to name files on this machine.
 */
function importTabs(saved: unknown, nodeIds: Record<string, string>) {
  for (const t of Array.isArray(saved) ? (saved as SavedTab[]) : []) {
    if (!t || !isTree(t.tree)) continue
    const built = freshTab(t, freeName(String(t.name || 'Explore')), nodeIds)
    for (const pane of Object.values(built.panes)) {
      delete pane.file
      delete pane.base
      delete pane.source
    }
    insertTab(built, tabs.value.length)
  }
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

// ── Saved tabs ───────────────────────────────────────────────────────────────
// Tabs are saved with the canvases (in a workspace folder, a file each), so the
// persistence layer reads and restores them. Which tab is in view is kept on
// this machine.

/** A tab as it's saved: its layout and what each pane holds. */
export interface SavedTab { id: string; name: string; dashboard: boolean; tree: Tree; panes: Record<string, PaneState> }

/** Nothing has been done to the tab a workspace starts with, so it isn't saved. */
function untouched(t: ExploreTab): boolean {
  if (t.id !== 'tab-1' || t.name !== 'Explore' || t.dashboard) return false
  if (paneIds(t.tree).join() !== paneIds(starter()).join()) return false
  return paneIds(t.tree).every((id) => {
    const s = states[id]
    // A chart pane gives itself an empty chart as soon as it shows.
    return !s || (!s.nodeId && !s.file && !s.sql && !s.source && !s.target && !s.chart?.sql && !s.chart?.xColumn)
  })
}

/** The tabs to save. Read from raw state: the autosave compares it often. */
function snapshot(): SavedTab[] {
  const list = toRaw(tabs.value)
  const all = toRaw(states)
  return list.filter((t) => !untouched(t)).map((t) => ({
    id: t.id, name: t.name, dashboard: t.dashboard, tree: t.tree,
    panes: Object.fromEntries(paneIds(t.tree).filter((id) => all[id]).map((id) => [id, all[id]])),
  }))
}

// Set once tabs have been saved with the canvases, after which the layout this
// machine kept by itself before then is no longer read.
const movedKey = () => `explore:moved:${storageKey}`
const oldKey = () => `explore:v1:${storageKey}`
let storageKey = ''
/** The canvases have come with tabs of their own. */
let restored = false
/** A layout was taken over from this machine and hasn't been saved since. */
let adopted = false
function takeAdopted() {
  const was = adopted
  adopted = false
  return was
}
// A template's tabs, for a workspace that has none yet.
let offered: ExploreLayout[] = []

/** Replaces the tabs with those saved with the canvases, if there are any. */
function restoreTabs(saved: unknown) {
  const list = (Array.isArray(saved) ? saved : []).filter(
    (t): t is SavedTab => !!t && typeof t.id === 'string' && isTree(t.tree))
  if (!list.length) {
    // They were all removed in the folder.
    if (restored) show([firstTab()], {})
    restored = false
    adopt()
    return
  }
  restored = true
  const panes: Record<string, PaneState> = {}
  for (const t of list) {
    for (const id of paneIds(t.tree)) {
      const s = t.panes?.[id]
      if (s && typeof s === 'object') panes[id] = s
    }
  }
  show(list.map((t) => ({ id: t.id, name: String(t.name || 'Explore'), tree: t.tree, dashboard: t.dashboard === true })), panes)
  markMoved()
}

function show(list: ExploreTab[], panes: Record<string, PaneState>) {
  const current = activeId.value
  for (const id of Object.keys(states)) delete states[id]
  Object.assign(states, panes)
  tabs.value = list
  activeId.value = list.some((t) => t.id === current) ? current : list[0].id
  selectSaved()
}

function markMoved() {
  if (!storageKey) return
  try { localStorage.setItem(movedKey(), '1') } catch { /* storage full or denied */ }
}

/** Shows the tab that was in view here last time. */
function selectSaved() {
  if (!storageKey) return
  const id = localStorage.getItem(`explore:active:${storageKey}`)
  if (id && tabs.value.some((t) => t.id === id)) activeId.value = id
}

/** Takes over the layout this machine kept before tabs were saved with the canvases. */
function adopt() {
  if (!storageKey || restored || localStorage.getItem(movedKey())) return
  if (!(tabs.value.length === 1 && untouched(tabs.value[0]))) return
  let saved: { tabs?: unknown; active?: string; tree?: unknown; states?: Record<string, PaneState>; dashboard?: unknown }
  try { saved = JSON.parse(localStorage.getItem(oldKey()) ?? 'null') } catch { return }
  if (!saved) return
  show(savedTabs(saved), saved.states ?? {})
  adopted = true
  if (tabs.value.some((t) => t.id === saved.active)) activeId.value = saved.active!
}

function savedTabs(saved: { tabs?: unknown; tree?: unknown; dashboard?: unknown }): ExploreTab[] {
  const list = (Array.isArray(saved.tabs) ? saved.tabs : [])
    .filter((t): t is ExploreTab => !!t && typeof t.id === 'string' && isTree(t.tree))
    .map((t) => ({ id: t.id, name: String(t.name || 'Explore'), tree: t.tree, dashboard: t.dashboard === true }))
  if (list.length) return list
  // Saved before there could be more than one: it becomes the first tab.
  return [{ ...firstTab(), ...(isTree(saved.tree) ? { tree: saved.tree } : {}), dashboard: saved.dashboard === true }]
}

function offer(layouts: ExploreLayout[]) {
  offered = layouts
  applyOffered()
}

function applyOffered() {
  if (!storageKey || !offered.length) return
  // Only for this workspace: never held over for the next one.
  const layouts = offered
  offered = []
  if (restored || localStorage.getItem(movedKey()) || localStorage.getItem(oldKey())) return
  const made = layouts.flatMap((l): ExploreTab[] => {
    const built = Array.isArray(l?.rows) ? fromRows(l.rows.filter(Array.isArray), newId) : undefined
    if (!built) return []
    for (const [paneId, nodeId] of Object.entries(built.cards)) states[paneId] = { nodeId }
    return [{ id: newId('tab'), name: String(l.name || 'Dashboard'), tree: built.tree, dashboard: l.dashboard === true }]
  })
  if (!made.length) return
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

/** Says which workspace's tabs these are: the app's own canvases, or a folder. */
function load(workspaceKey: string) {
  if (workspaceKey === storageKey) return
  // Another workspace: nothing of the last one carries over.
  if (storageKey) {
    for (const id of Object.keys(closed)) delete closed[id]
    for (const id of Object.keys(results)) delete results[id]
    for (const id of Object.keys(nodeResults)) delete nodeResults[id]
    for (const id of Object.keys(runs)) { cancel(id); delete runs[id] }
    for (const id of Object.keys(every)) delete every[id]
    for (const id of Object.keys(tabTimers)) delete tabTimers[id]
    restored = false
    for (const id of Object.keys(states)) delete states[id]
    tabs.value = [firstTab()]
    activeId.value = tabs.value[0].id
  }
  storageKey = workspaceKey
  selectSaved()
  adopt()
  applyOffered()
}

watch(activeId, (id) => {
  if (!storageKey) return
  try { localStorage.setItem(`explore:active:${storageKey}`, id) } catch { /* storage full or denied */ }
})

export function paneState(id: string): PaneState {
  if (!states[id]) states[id] = {}
  return states[id]
}

export function useExplore() {
  return { tabs, activeId, addTab, closeTab, renameTab, selectTab, stepTab, tree, results, nodeResults, focused, dashboard, runSaved, load, runs, run, runNodePane, tabOf, cancel, reset, every, tabEvery, tick, noteClosed, reopenPane, layoutStep, offer, showCards, addCardTab, snapshot, restoreTabs, takeAdopted, savedTab, duplicateTab, importTabs }
}
