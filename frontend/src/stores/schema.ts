import type { Connection } from '../lib/connection'
import { getNodeCanvasBounds } from '../lib/canvasGeometry'
import { appendPosition } from '../lib/documentOrder'
import { outlineTree } from '../lib/report'
import { planGroup, planMove, type OutlineTarget } from '../lib/outline'
import { boundsOf, fits, padded } from '../lib/groupBox'
import { hideKey, presentation, type DocDisplay, type ViewName, type Presentation } from '../lib/presentation'
import { descendants, growSections, sectionMembership, SECTION_HEADER, SECTION_PAD } from '../lib/sectionGrow'
import { defineStore } from 'pinia'
import { ref, computed, toRaw } from 'vue'

export interface Column {
  name: string
  type: string
  primaryKey?: boolean
  nullable?: boolean
  references?: { table: string; column: string }
}

export type ViewMode = 'default' | 'collapsed' | 'chart-only'

export interface TableNode extends Presentation {
  kind: 'table'
  id: string
  name: string
  x: number
  y: number
  columns: Column[]
  color: string
  rowCount?: number
  columnCasts?: Record<string, { type: string; expr: string }>
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
}

export interface SqlHistoryEntry {
  sql: string
  ts: number
}

export interface QueryNode extends Presentation {
  kind: 'query'
  id: string
  name: string
  x: number
  y: number
  sql: string
  color: string
  isView?: boolean
  refreshInterval?: number
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  sqlHistory?: SqlHistoryEntry[]
  /** Where the SQL runs: a connected database, or (unset) the local tables. */
  connection?: Connection
  /** A server query whose result is also a DuckDB table named after the card. */
  asTable?: boolean
  /** The queries/*.sql file this card shows, which holds its name and SQL. */
  file?: string
}

export interface ConditionRule {
  // Operators: >, >=, <, <=, !=, = N   (numeric when both sides are numbers)
  //            contains X, starts X, ends X   (case-insensitive string ops)
  //            bare value → exact match   |   * → catch-all
  match: string
  label: string
  color: string
}

export type ColumnFormatType = 'auto' | 'number' | 'currency' | 'percent' | 'date' | 'text'
export type ColumnAlign = 'left' | 'center' | 'right'
export type DatePattern = 'date' | 'datetime' | 'iso' | 'us' | 'eu' | 'relative'

export interface TableColumnConfig {
  hidden?: boolean
  label?: string          // display name override
  formatType?: ColumnFormatType
  decimals?: number       // number / currency / percent
  currencySymbol?: string // currency (default '$')
  compact?: boolean       // number / currency: 1.2M
  datePattern?: DatePattern
  align?: ColumnAlign
}

export interface ChartNode extends Presentation {
  kind: 'chart'
  id: string
  name: string
  x: number
  y: number
  sourceId: string | null
  sql: string
  chartType: 'barY' | 'barX' | 'lineY' | 'areaY' | 'dot' | 'cell' | 'pie' | 'donut' | 'histogram' | 'boxplot' | 'sankey' | 'waterfall' | 'heatmap' | 'scatter-matrix' | 'number' | 'boolean' | 'conditional' | 'mermaid' | 'table'
  xColumn: string
  yColumn: string
  colorColumn?: string
  labelColumn?: string
  // number type
  chartLabel?: string
  // boolean type
  trueText?: string
  falseText?: string
  trueColor?: string
  falseColor?: string
  // conditional type
  conditions?: ConditionRule[]
  // mermaid type
  mermaidCode?: string
  // scatter-matrix type
  matrixColumns?: string[]
  // table type
  tableColumnConfigs?: Record<string, TableColumnConfig>
  color: string
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  /** Where the SQL runs: a connected database, or (unset) the local tables. */
  connection?: Connection
}

export interface MarkdownNode extends Presentation {
  kind: 'markdown'
  id: string
  name: string
  x: number
  y: number
  content: string
  color: string
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
}

export interface SectionNode extends Presentation {
  kind: 'section'
  id: string
  name: string
  x: number
  y: number
  w: number
  h: number
  color: string
  viewMode?: ViewMode
}

export interface DataNode extends Presentation {
  kind: 'data'
  id: string
  name: string          // also the DuckDB table name
  x: number
  y: number
  color: string
  columns: Column[]
  rowCount?: number
  sourceId?: string     // QueryNode that created this
  sourceSql?: string    // SQL used at materialize time — for stale detection
  sourceConnection?: Connection // where that SQL ran; none: the canvas's tables
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  columnCasts?: Record<string, { type: string; expr: string }>
  /** Renamed columns: the name in the source SQL → the name now. */
  columnRenames?: Record<string, string>
  /** Deleted columns, by their names in the source SQL. */
  droppedColumns?: string[]
}

export interface IngestNode extends Presentation {
  kind: 'ingest'
  id: string
  name: string
  x: number
  y: number
  color: string
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  mode: 'generator' | 'ingestion'
  sql: string           // generator: DML to run on schedule
  url: string           // ingestion: URL to fetch
  targetTable: string   // ingestion: DuckDB table name to write to
  conflictMode: 'append' | 'replace'
  interval: number      // seconds; 0 = manual only
  lastRunAt?: number
  lastRowsAdded?: number
}

export type ExerciseCheckKind =
  | 'set_match'     // result rows == reference SQL rows (order-insensitive)
  | 'row_count'     // row count satisfies operator + expected
  | 'non_empty'     // at least 1 row
  | 'no_nulls'      // no NULLs in specified column
  | 'column_value'  // aggregate expression on result equals expected value
  | 'column_exists' // column name present in result
  | 'sql_pattern'   // student SQL matches / must-not-match a regex

export type CountOperator = '==' | '>=' | '<=' | '>' | '<'

export interface ExerciseCheck {
  id: string
  kind: ExerciseCheckKind
  label: string            // displayed in the check list ("Returns 5 rows")
  feedbackOnFail: string   // shown when this check fails
  hint?: string            // optionally revealed after N failures
  // set_match
  referenceSql?: string
  // row_count
  expectedCount?: number
  countOperator?: CountOperator
  // no_nulls / column_exists / column_value
  column?: string
  // column_value — SQL expression evaluated as: SELECT <expression> FROM (<studentSql>) t
  expression?: string
  expectedValue?: number | string
  tolerance?: number       // for floating-point comparison
  // sql_pattern
  pattern?: string
  mustMatch?: boolean      // true = must match (default), false = must NOT match
}

export interface ExerciseNode extends Presentation {
  kind: 'exercise'
  id: string
  name: string
  x: number
  y: number
  color: string
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  sql: string              // student's starter SQL (edited in-card)
  prompt: string           // markdown shown to student
  successText?: string     // shown to student after all checks pass
  checks: ExerciseCheck[]
  revealHintsAfter: number // attempts before hints auto-reveal; 0 = never
  nextId?: string          // ID of next ExerciseNode in the lesson chain
}

export type TestAssertionMode = 'no_rows' | 'scalar_equals' | 'row_count'
export type TestOperator = '==' | '>=' | '<=' | '>' | '<'

export interface TestNode extends Presentation {
  kind: 'test'
  id: string
  name: string
  x: number
  y: number
  color: string
  w?: number
  h?: number
  viewMode?: ViewMode
  /** Size follows content (set by auto-fit). Unset + no w/h also counts as auto; a manual resize clears it. */
  autoSize?: boolean
  sql: string                      // query to run
  assertionMode: TestAssertionMode // how to evaluate the result
  expectedValue?: number           // scalar_equals / row_count: the target value
  operator?: TestOperator          // scalar_equals / row_count: comparison operator (default ==)
  interval: number                 // seconds between auto-runs; 0 = manual only
  history: { ts: number; passed: boolean }[]
  /** Where the SQL runs: a connected database, or (unset) the local tables. */
  connection?: Connection
}

export type CanvasNode = TableNode | QueryNode | ChartNode | MarkdownNode | SectionNode | DataNode | IngestNode | ExerciseNode | TestNode

export interface CanvasTab {
  id: string
  name: string
  nodes: CanvasNode[]
  /** The sidebar order was arranged by hand; otherwise the document follows the layout. */
  manualOrder?: boolean
}

const PALETTE = [
  '#6366f1', '#8b5cf6', '#06b6d4', '#10b981',
  '#f59e0b', '#ef4444', '#ec4899', '#3b82f6',
]

let colorCursor = 0

/** How wide a row of gathered cards gets before it wraps. */
const FLOW_WIDTH = 1200

function nextColor(override?: string): string {
  return override ?? PALETTE[colorCursor++ % PALETTE.length]
}

export const useSchemaStore = defineStore('schema', () => {
  // ── Multi-canvas ────────────────────────────────────────────────────────────
  const _canvases = ref<CanvasTab[]>([{ id: 'tab_1', name: 'Main', nodes: [] }])
  const _activeId  = ref<string>('tab_1')
  const _viewports = ref<Record<string, { x: number; y: number; zoom: number }>>({})

  const canvases      = computed(() => _canvases.value)
  const activeCanvasId = computed(() => _activeId.value)
  const _activeCanvas = computed(() => _canvases.value.find(c => c.id === _activeId.value) ?? _canvases.value[0])
  const manualOrder = computed(() => !!_activeCanvas.value.manualOrder)

  // Writable computed — all existing node mutations work unchanged
  const nodes = computed({
    get: () => _activeCanvas.value.nodes,
    set: (val: CanvasNode[]) => { _activeCanvas.value.nodes = val },
  })

  function addCanvas(nameOrOpts?: string | { id?: string; name?: string }): string {
    const resolvedId = typeof nameOrOpts === 'object' && nameOrOpts?.id ? nameOrOpts.id : `tab_${Date.now()}`
    const resolvedName = typeof nameOrOpts === 'string'
      ? nameOrOpts
      : (typeof nameOrOpts === 'object' ? nameOrOpts?.name : undefined) ?? `Canvas ${_canvases.value.length + 1}`
    _canvases.value.push({ id: resolvedId, name: resolvedName, nodes: [] })
    switchCanvas(resolvedId)
    return resolvedId
  }

  function addNodeToCanvas(canvasId: string, addFn: () => void) {
    if (!canvasId || canvasId === _activeId.value) { addFn(); return }
    // The undo history belongs to the canvas on screen: what's added elsewhere
    // stays out of it, or an undo here would bring that canvas's cards with it.
    const saved = _activeId.value
    const undoStack = _undoStack.value
    const redoStack = _redoStack.value
    _undoStack.value = []
    _activeId.value = canvasId
    try {
      addFn()
    } finally {
      _activeId.value = saved
      _undoStack.value = undoStack
      _redoStack.value = redoStack
    }
  }

  /** Runs fn on the canvas that holds the node; false if none does. */
  function onNodeCanvas(nodeId: string, fn: () => void): boolean {
    const canvas = _canvases.value.find((c) => c.nodes.some((n) => n.id === nodeId))
    if (canvas) addNodeToCanvas(canvas.id, fn)
    return !!canvas
  }

  function removeCanvas(id: string) {
    if (_canvases.value.length <= 1) return
    const idx = _canvases.value.findIndex(c => c.id === id)
    if (idx === -1) return
    const wasActive = _activeId.value === id
    _canvases.value.splice(idx, 1)
    if (wasActive) {
      _activeId.value = _canvases.value[Math.max(0, idx - 1)].id
      _undoStack.value = []
      _redoStack.value = []
    }
  }

  function renameCanvas(id: string, name: string) {
    const tab = _canvases.value.find(c => c.id === id)
    if (tab && name.trim()) tab.name = name.trim()
  }

  function switchCanvas(id: string) {
    if (id === _activeId.value) return
    _undoStack.value = []
    _redoStack.value = []
    _activeId.value = id
  }

  function saveViewport(id: string, vp: { x: number; y: number; zoom: number }) {
    _viewports.value[id] = vp
  }

  function getViewport(id: string): { x: number; y: number; zoom: number } | undefined {
    return _viewports.value[id]
  }

  // Called by persistence layer before filling nodes per-canvas
  function loadCanvases(tabs: Array<{ id: string; name: string; manualOrder?: boolean }>, activeId: string) {
    _canvases.value = tabs.map(t => ({ id: t.id, name: t.name, nodes: [], manualOrder: !!t.manualOrder }))
    _activeId.value = tabs.find(t => t.id === activeId) ? activeId : (tabs[0]?.id ?? 'tab_1')
    _viewports.value = {}
    _undoStack.value = []
    _redoStack.value = []
    colorCursor = 0
  }

  // ── Undo / Redo ────────────────────────────────────────────────────────────
  interface HistoryEntry { nodes: string; manualOrder: boolean }
  const _undoStack = ref<HistoryEntry[]>([])
  const _redoStack = ref<HistoryEntry[]>([])
  const MAX_HISTORY = 60

  // Read through toRaw: stringifying the reactive array goes through a proxy
  // trap for every field of every node (several ms at 1000 nodes).
  function serializeNodes(): string {
    return JSON.stringify(toRaw(nodes.value))
  }

  const current = (): HistoryEntry => ({ nodes: serializeNodes(), manualOrder: manualOrder.value })

  function restore(entry: HistoryEntry) {
    nodes.value = JSON.parse(entry.nodes)
    _activeCanvas.value.manualOrder = entry.manualOrder
  }

  function snapshot() {
    _undoStack.value.push(current())
    if (_undoStack.value.length > MAX_HISTORY) _undoStack.value.shift()
    _redoStack.value = []
  }

  /** Runs a change made of several edits so that one undo takes it all back. */
  function asOneStep(change: () => void) {
    snapshot()
    const history = [..._undoStack.value]
    change()
    _undoStack.value.splice(0, _undoStack.value.length, ...history)
  }

  /** Hides or shows cards and sections on the canvas or in the document. */
  function setHidden(ids: Iterable<string>, view: ViewName, hidden: boolean) {
    const chosen = new Set(ids)
    const key = hideKey(view)
    const changing = nodes.value.filter((n) => chosen.has(n.id) && !!n[key] !== hidden)
    if (!changing.length) return
    snapshot()
    for (const n of changing) {
      if (hidden) n[key] = true
      else delete n[key]
    }
  }

  /** Puts back what saved cards had hidden; loading isn't an edit. */
  function restorePresentation(entries: ReadonlyArray<Presentation & { id: string }>) {
    for (const entry of entries) {
      const node = nodes.value.find((n) => n.id === entry.id)
      if (node) Object.assign(node, presentation(entry))
    }
  }

  /** What a query shows in the document; unset is its SQL and its result. */
  function setDocDisplay(id: string, display: DocDisplay | undefined) {
    const node = nodes.value.find((n) => n.id === id)
    if (!node || node.docDisplay === display) return
    snapshot()
    if (display) node.docDisplay = display
    else delete node.docDisplay
  }

  function undo() {
    const prev = _undoStack.value.pop()
    if (prev === undefined) return
    _redoStack.value.push(current())
    restore(prev)
  }

  function redo() {
    const next = _redoStack.value.pop()
    if (next === undefined) return
    _undoStack.value.push(current())
    restore(next)
  }

  /**
   * Bumped after the canvas is reloaded from a workspace folder's files.
   * Query nodes re-run when it changes: their SQL or the data may be new,
   * and Vue keeps the same components (same node ids) across a reload.
   */
  const reloadGeneration = ref(0)
  function markReloaded() { reloadGeneration.value++ }

  /** Forgets undo/redo history (after restoring a saved canvas: restoring isn't an edit). */
  function resetHistory() {
    _undoStack.value = []
    _redoStack.value = []
  }

  /** Makes `nodesJson` (a serializeNodes() result) the next undo step. */
  function pushUndoState(nodesJson: string) {
    _undoStack.value.push({ nodes: nodesJson, manualOrder: manualOrder.value })
    if (_undoStack.value.length > MAX_HISTORY) _undoStack.value.shift()
    _redoStack.value = []
  }

  const canUndo = computed(() => _undoStack.value.length > 0)
  const canRedo = computed(() => _redoStack.value.length > 0)

  function addTable(table: Omit<TableNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === table.id)) return
    snapshot()
    nodes.value.push({ kind: 'table', ...table, color: nextColor(table.color) })
  }

  function addQueryNode(node: Omit<QueryNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'query', ...node, color: nextColor(node.color) })
  }

  function addChartNode(node: Omit<ChartNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'chart', ...node, color: nextColor(node.color) })
  }

  function addMarkdownNode(node: Omit<MarkdownNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'markdown', ...node, color: nextColor(node.color) })
  }

  function addSection(node: Omit<SectionNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    const section: SectionNode = { kind: 'section', ...node, color: nextColor(node.color) }
    // On an arranged canvas the array is the document's order, so a new section
    // goes last (and a restored one stays where it was).
    if (manualOrder.value) nodes.value.push(section)
    else nodes.value.unshift(section)
  }

  function addDataNode(node: Omit<DataNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'data', ...node, color: nextColor(node.color) })
  }

  function addIngestNode(node: Omit<IngestNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'ingest', ...node, color: nextColor(node.color) })
  }

  function addExerciseNode(node: Omit<ExerciseNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'exercise', ...node, color: nextColor(node.color) })
  }

  function updateExerciseNode(id: string, updates: Partial<Pick<ExerciseNode, 'prompt' | 'checks' | 'sql' | 'revealHintsAfter' | 'name' | 'successText' | 'nextId'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'exercise') Object.assign(n, updates)
  }

  function addTestNode(node: Omit<TestNode, 'kind' | 'color'> & { color?: string }) {
    if (nodes.value.some((n) => n.id === node.id)) return
    snapshot()
    nodes.value.push({ kind: 'test', ...node, color: nextColor(node.color) })
  }

  function updateTestNode(id: string, updates: Partial<Pick<TestNode, 'sql' | 'assertionMode' | 'expectedValue' | 'operator' | 'interval' | 'name' | 'history'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'test') Object.assign(n, updates)
  }

  function updateIngestNode(id: string, updates: Partial<Pick<IngestNode, 'sql' | 'url' | 'targetTable' | 'conflictMode' | 'interval' | 'mode' | 'lastRunAt' | 'lastRowsAdded' | 'name'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'ingest') Object.assign(n, updates)
  }

  function updateDataNode(id: string, updates: Partial<Pick<DataNode, 'columns' | 'rowCount' | 'sourceSql' | 'sourceConnection' | 'name' | 'columnCasts'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'data') Object.assign(n, updates)
  }

  function updateTableNode(id: string, updates: Partial<Pick<TableNode, 'columns' | 'rowCount' | 'columnCasts'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'table') Object.assign(n, updates)
  }

  function updatePositions(positions: Map<string, { x: number; y: number }>) {
    for (const node of nodes.value) {
      const p = positions.get(node.id)
      if (p) { node.x = p.x; node.y = p.y }
    }
  }

  function removeNode(id: string) {
    removeNodes([id])
  }

  /** Removes several as one undo step. Ids that aren't here are ignored. */
  function removeNodes(ids: Iterable<string>) {
    const gone = new Set(ids)
    if (!nodes.value.some((n) => gone.has(n.id))) return
    snapshot()
    nodes.value = nodes.value.filter((n) => !gone.has(n.id))
  }

  // Sections hold whatever lies inside them, so changing what a section holds
  // means moving things on the canvas too.

  /** Moves a card, or a section with its contents, so its top left is at `to`. */
  function translate(id: string, to: { x: number; y: number }, membership: Map<string, string[]>) {
    const at = nodes.value.find((n) => n.id === id)!
    const dx = to.x - at.x
    const dy = to.y - at.y
    const all = new Set([id, ...descendants(membership, id)])
    for (const n of nodes.value) if (all.has(n.id)) { n.x += dx; n.y += dy }
  }

  /** The first free place at the bottom of a section, or of the canvas. */
  function placeBelow(section: SectionNode | null, members: readonly string[], without: ReadonlySet<string>) {
    if (!section) return appendPosition(nodes.value.filter((n) => !without.has(n.id)))
    const bottoms = nodes.value
      .filter((n) => members.includes(n.id))
      .map((n) => { const b = getNodeCanvasBounds(n); return b.y + b.h })
    return { x: section.x + SECTION_PAD, y: bottoms.length ? Math.max(...bottoms) + SECTION_PAD : section.y + SECTION_HEADER }
  }

  function grow(membership: Map<string, string[]>) {
    const grown = growSections(nodes.value, membership, true)
    updatePositions(grown.positions)
    for (const n of nodes.value) {
      const size = grown.sizes.get(n.id)
      if (size && n.kind === 'section') Object.assign(n, size)
    }
  }

  /** Takes `id` out of its section and puts it in `to`, where it is on the canvas. */
  function reparent(membership: Map<string, string[]>, id: string, to: string | null) {
    for (const [section, ids] of membership) membership.set(section, ids.filter((x) => x !== id))
    if (to) membership.set(to, [...(membership.get(to) ?? []), id])
  }

  /**
   * Moves cards and sections in the sidebar outline. The first move fixes the
   * order as it stands, so the document stops following the layout. What moves
   * into or out of a section also moves on the canvas.
   */
  function arrange(ids: string | readonly string[], target: OutlineTarget) {
    const move = planMove(outlineTree(nodes.value, manualOrder.value), typeof ids === 'string' ? [ids] : ids, target)
    if (!move) return
    snapshot()
    const membership = sectionMembership(nodes.value)
    nodes.value = move.nodes
    _activeCanvas.value.manualOrder = true
    if (!move.moved.length) return
    const waiting = new Set(move.moved.flatMap((m) => [m.id, ...descendants(membership, m.id)]))
    for (const { id, to } of move.moved) {
      const section = nodes.value.find((n): n is SectionNode => n.id === to) ?? null
      translate(id, placeBelow(section, to ? membership.get(to) ?? [] : [], waiting), membership)
      for (const x of [id, ...descendants(membership, id)]) waiting.delete(x)
      reparent(membership, id, to)
    }
    grow(membership)
  }

  /**
   * Puts cards and sections in a new section, where the topmost of them is in
   * the outline, and returns its id. They stay where they are on the canvas if
   * a box can be drawn around them alone; otherwise they are gathered up.
   */
  function group(ids: Iterable<string>): string | null {
    const taken = new Set(nodes.value.filter((n) => n.kind === 'section').map((n) => n.name))
    let name = 'Group'
    for (let i = 2; taken.has(name); i++) name = `Group ${i}`
    let id = `section_${Date.now()}`
    for (let i = 2; nodes.value.some((n) => n.id === id); i++) id = `section_${Date.now()}_${i}`
    const section: SectionNode = { kind: 'section', id, name, color: nextColor(), x: 0, y: 0, w: 0, h: 0 }
    const plan = planGroup(outlineTree(nodes.value, manualOrder.value), [...ids], section)
    if (!plan) return null
    snapshot()
    const membership = sectionMembership(nodes.value)
    const heads = plan.members.map((m) => m.node.id)
    const inside = new Set(heads.flatMap((id) => [id, ...descendants(membership, id)]))
    const before = nodes.value
    const bounds = () => boundsOf(before.filter((n) => inside.has(n.id)))
    let box = padded(bounds())
    if (!fits(box, before, inside, plan.parent)) {
      const siblings = plan.parent ? (membership.get(plan.parent.id) ?? []).filter((id) => !inside.has(id)) : []
      const origin = placeBelow(plan.parent, siblings, inside)
      flow(plan.members.map((m) => m.node.id), { x: origin.x + SECTION_PAD, y: origin.y + SECTION_HEADER }, membership)
      box = padded(bounds())
    }
    Object.assign(section, box)
    nodes.value = plan.nodes
    _activeCanvas.value.manualOrder = true
    for (const id of heads) reparent(membership, id, null)
    membership.set(section.id, heads)
    if (plan.parent) reparent(membership, section.id, plan.parent.id)
    grow(membership)
    return section.id
  }

  /** Lays the chosen cards and sections out in rows from `origin`, in order. */
  function flow(ids: string[], origin: { x: number; y: number }, membership: Map<string, string[]>) {
    const size = (id: string) => getNodeCanvasBounds(nodes.value.find((n) => n.id === id)!)
    const width = Math.max(FLOW_WIDTH, ...ids.map((id) => size(id).w))
    let { x, y } = origin
    let row = 0
    for (const id of ids) {
      const { w, h } = size(id)
      if (x > origin.x && x + w > origin.x + width) { x = origin.x; y += row + SECTION_PAD; row = 0 }
      translate(id, { x, y }, membership)
      x += w + SECTION_PAD
      row = Math.max(row, h)
    }
  }

  /** Removes the chosen sections; what they held stays where it is. */
  function ungroup(ids: Iterable<string>) {
    const chosen = new Set(ids)
    removeNodes(nodes.value.filter((n) => n.kind === 'section' && chosen.has(n.id)).map((n) => n.id))
  }

  function moveNodeToIndex(id: string, toStoreIndex: number) {
    const from = nodes.value.findIndex((n) => n.id === id)
    if (from === -1) return
    snapshot()
    const arr = [...nodes.value]
    const [node] = arr.splice(from, 1)
    const clampedTo = Math.max(0, Math.min(arr.length, toStoreIndex > from ? toStoreIndex - 1 : toStoreIndex))
    arr.splice(clampedTo, 0, node)
    nodes.value = arr
  }

  function bringToFront(id: string) {
    const idx = nodes.value.findIndex((n) => n.id === id)
    if (idx === -1 || idx === nodes.value.length - 1) return
    snapshot()
    const arr = nodes.value.filter((n) => n.id !== id)
    nodes.value = [...arr, nodes.value[idx]]
  }

  function sendToBack(id: string) {
    const idx = nodes.value.findIndex((n) => n.id === id)
    if (idx === -1 || idx === 0) return
    snapshot()
    const arr = nodes.value.filter((n) => n.id !== id)
    nodes.value = [nodes.value[idx], ...arr]
  }

  function renameNode(id: string, newName: string) {
    const n = nodes.value.find((n) => n.id === id)
    if (n) { n.id = newName; n.name = newName }
  }

  function setRowCount(id: string, count: number) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'table') n.rowCount = count
  }

  function updateQuerySql(id: string, sql: string) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'query') n.sql = sql
  }

  function pushQueryHistory(id: string, sql: string) {
    const n = nodes.value.find((n) => n.id === id)
    if (!n || n.kind !== 'query') return
    const trimmed = sql.trim()
    if (!trimmed) return
    const hist = n.sqlHistory ?? []
    if (hist[0]?.sql === trimmed) return  // skip identical consecutive entries
    n.sqlHistory = [{ sql: trimmed, ts: Date.now() }, ...hist].slice(0, 30)
  }

  function setQueryIsView(id: string, isView: boolean) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'query') n.isView = isView
  }

  function updateChartConfig(id: string, updates: Partial<Pick<ChartNode, 'sourceId' | 'sql' | 'chartType' | 'xColumn' | 'yColumn' | 'colorColumn' | 'labelColumn' | 'chartLabel' | 'trueText' | 'falseText' | 'trueColor' | 'falseColor' | 'conditions' | 'mermaidCode' | 'matrixColumns' | 'tableColumnConfigs' | 'connection'>>) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'chart') Object.assign(n, updates)
  }

  function updateMarkdownContent(id: string, content: string) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'markdown') n.content = content
  }

  function setAsTable(id: string, on: boolean) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind !== 'query') return
    snapshot()
    n.asTable = on || undefined
  }

  function setConnection(id: string, connection: Connection | undefined) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind !== 'query' && n?.kind !== 'chart' && n?.kind !== 'test') return
    snapshot()
    n.connection = connection
  }

  function setRefreshInterval(id: string, seconds: number) {
    const n = nodes.value.find((n) => n.id === id)
    if (n?.kind === 'query') n.refreshInterval = seconds
  }

  function updateViewMode(id: string, mode: ViewMode) {
    const idx = nodes.value.findIndex((n) => n.id === id)
    if (idx >= 0) nodes.value.splice(idx, 1, { ...nodes.value[idx], viewMode: mode })
  }

  /** Explicit size (manual resize, MCP resize_node, sections): turns auto-fit off. */
  function updateNodeSize(id: string, w: number, h: number) {
    const n = nodes.value.find((n) => n.id === id)
    if (!n) return
    n.w = w
    n.h = h
    if (n.kind !== 'section') delete n.autoSize
  }

  /** Size written by auto-fit: keeps the node auto-sized. No undo snapshot (derived from content). */
  function setAutoSize(id: string, size: { w?: number; h?: number }) {
    const n = nodes.value.find((n) => n.id === id)
    if (!n || n.kind === 'section') return
    if (size.w !== undefined) n.w = Math.round(size.w)
    if (size.h !== undefined) n.h = Math.round(size.h)
    n.autoSize = true
  }

  function setNodeColor(id: string, color: string) {
    const n = nodes.value.find((n) => n.id === id)
    if (n) n.color = color
  }

  function duplicateNode(id: string): string | null {
    const src = nodes.value.find((n) => n.id === id)
    if (!src) return null

    const existingNames = new Set(nodes.value.map((n) => n.name))
    function uniqueName(base: string): string {
      let candidate = `${base}_copy`
      let i = 2
      while (existingNames.has(candidate)) candidate = `${base}_copy${i++}`
      return candidate
    }

    // Several can be duplicated within one millisecond.
    const taken = new Set(nodes.value.map((n) => n.id))
    const stamp = `${src.kind}_${Date.now()}`
    let newId = stamp
    for (let i = 1; taken.has(newId); i++) newId = `${stamp}_${i}`
    const name = uniqueName(src.name)
    const OFFSET = 24

    let clone: CanvasNode
    if (src.kind === 'table') {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET,
        columns: src.columns.map((c) => ({ ...c })) }
    } else if (src.kind === 'query') {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET, isView: false, file: undefined }
    } else if (src.kind === 'chart') {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET,
        conditions: src.conditions ? src.conditions.map((r) => ({ ...r })) : undefined }
    } else if (src.kind === 'markdown') {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET }
    } else if (src.kind === 'data') {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET,
        columns: src.columns.map((c) => ({ ...c })) }
    } else {
      clone = { ...src, id: newId, name, x: src.x + OFFSET, y: src.y + OFFSET }
    }

    snapshot()
    nodes.value.push(clone)
    return newId
  }

  function copyNodesToCanvas(ids: string[], targetCanvasId: string) {
    const target = _canvases.value.find(c => c.id === targetCanvasId)
    if (!target || targetCanvasId === _activeId.value) return
    const toCopy = nodes.value.filter(n => ids.includes(n.id))
    if (!toCopy.length) return
    const existingNames = new Set(target.nodes.map(n => n.name))
    const ts = Date.now()
    toCopy.forEach((src, i) => {
      let name = src.name; let counter = 2
      while (existingNames.has(name)) name = `${src.name}_${counter++}`
      existingNames.add(name)
      const newId = `${src.kind}_${ts}_${i}`
      let clone: CanvasNode
      if (src.kind === 'table') {
        clone = { ...src, id: newId, name, columns: src.columns.map(c => ({ ...c })) }
      } else if (src.kind === 'data') {
        clone = { ...src, id: newId, name, columns: src.columns.map(c => ({ ...c })) }
      } else if (src.kind === 'chart') {
        clone = { ...src, id: newId, name, conditions: src.conditions?.map(r => ({ ...r })) }
      } else {
        clone = { ...src, id: newId, name }
      }
      target.nodes.push(clone)
    })
  }

  function setColorCursor(n: number) {
    colorCursor = n
  }

  function clear() {
    _canvases.value = [{ id: 'tab_1', name: 'Main', nodes: [] }]
    _activeId.value = 'tab_1'
    _viewports.value = {}
    colorCursor = 0
    _undoStack.value = []
    _redoStack.value = []
  }

  return {
    nodes,
    canvases, activeCanvasId,
    addCanvas, removeCanvas, renameCanvas, switchCanvas, addNodeToCanvas, saveViewport, getViewport, loadCanvases,
    onNodeCanvas, addTable, addQueryNode, addChartNode, addMarkdownNode, addSection, addDataNode, updateDataNode, updateTableNode, addIngestNode, updateIngestNode, addExerciseNode, updateExerciseNode, addTestNode, updateTestNode,
    updatePositions, updateNodeSize, setAutoSize, updateViewMode, removeNode, removeNodes, renameNode,
    moveNodeToIndex, arrange, group, ungroup, asOneStep, setHidden, setDocDisplay, restorePresentation, manualOrder, bringToFront, sendToBack,
    setRowCount, updateQuerySql, pushQueryHistory, setQueryIsView, setRefreshInterval, setConnection, setAsTable, updateChartConfig, updateMarkdownContent,
    setNodeColor, duplicateNode, copyNodesToCanvas, setColorCursor, clear,
    snapshot, undo, redo, canUndo, canRedo, resetHistory, pushUndoState, serializeNodes, reloadGeneration, markReloaded,
  }
})
