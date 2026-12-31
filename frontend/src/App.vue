<script setup lang="ts">
import { useQueryFiles } from './composables/useQueryFiles'
import { boundSql, copyParamValues, loadParams, paramValues, tabParams } from './composables/useParams'
import { markStale, runAll } from './composables/useRunAll'
import { useQueryBridge } from './composables/useQueryBridge'
import { storageNotice } from './lib/webTables'
import { setServerTableSource } from './composables/useServerTables'
import { useCanvasPins } from './composables/useCanvasPins'
import { captureChart } from './composables/useReportCapture'
import { buildMarkdown, buildReport, outlineTree, type OutlineItem, type ChartCapture, type ReportData } from './lib/report'
import { ref, shallowRef, nextTick, onMounted, onUnmounted, watch, computed } from 'vue'
import Canvas from './components/Canvas.vue'
import CanvasTabs from './components/CanvasTabs.vue'
import DashboardView from './components/dashboard/DashboardView.vue'
import { ON_DASHBOARD, packedBeside } from './lib/dashboard'
import DocumentView from './components/document/DocumentView.vue'
import ExploreView from './components/explore/ExploreView.vue'
import { descendants, sectionMembership } from './lib/sectionGrow'
import { hiddenIds, hideKey } from './lib/presentation'
import ViewSwitcher from './components/ViewSwitcher.vue'
import { useViewRename } from './composables/useViewRename'
import { setViewEditing } from './composables/useViewEditing'
import { useActiveView } from './composables/useActiveView'
import { reportCards } from './lib/views'
import { viewExportRequest } from './composables/useViewExport'
import ConfirmDialog from './components/ConfirmDialog.vue'
import { useLayerRename } from './composables/useLayerRename'
import { useDeleteCards } from './composables/useDeleteCards'
import { exploreCode } from './lib/exploreCode'
import { appendPosition } from './lib/documentOrder'
import { canvasViewMode, documentViewFor, isDocumentView, loadCanvasViews, setCanvasViewMode, toggleCanvasViewMode } from './composables/useCanvasView'
import { paneState, useExplore } from './composables/useExplore'
import { toExploreLayouts } from './lib/exploreLayout'
import { usePrefs } from './composables/usePrefs'
import QueryPanel from './components/QueryPanel.vue'
import ImportModal from './components/ImportModal.vue'
import Sidebar from './components/Sidebar.vue'
import ExercisesPanel from './components/ExercisesPanel.vue'
import PracticeView from './components/practice/PracticeView.vue'
import { openExternal } from './lib/external'
import TestsPanel from './components/TestsPanel.vue'
import SettingsModal from './components/SettingsModal.vue'
import DatasetPickerModal from './components/DatasetPickerModal.vue'
import CloneModal from './components/CloneModal.vue'
import ExportTemplateModal from './components/ExportTemplateModal.vue'
import SyncModal from './components/SyncModal.vue'
import ChartPropertiesPanel from './components/ChartPropertiesPanel.vue'
import type { ChartDisplay } from './lib/chartConfig'
import { chartPatch } from './lib/chartPatch'
import ChartPreviewModal from './components/ChartPreviewModal.vue'
import ImportReviewModal from './components/ImportReviewModal.vue'
import { useColumnOps } from './composables/useColumnOps'
import { useDataPanel } from './composables/useDataPanel'
import DataPropertiesPanel from './components/DataPropertiesPanel.vue'
import HelpPanel from './components/HelpPanel.vue'
import SearchPalette from './components/SearchPalette.vue'
import ContextMenu from './components/ContextMenu.vue'
import AppMenuBar from './components/AppMenuBar.vue'
import { menuCommands, matchesAccel, singleKeyCommands, accelLabel, revealLabel } from './lib/menus'
import { useContextMenu } from './composables/useContextMenu'
import type { MenuSection } from './components/ContextMenu.vue'
import { useDuckDB } from './composables/useDuckDB'
import { focusEditorOf } from './composables/useEditorFocus'
import { useSchemaStore, type CanvasNode, type CanvasView, type ChartNode, type ExerciseCheck } from './stores/schema'
import { useAiStore } from './stores/ai'
import { usePersistence } from './composables/usePersistence'
import { useUpdater } from './composables/useUpdater'
import { useAppReady } from './composables/useAppReady'
import { useTheme } from './composables/useTheme'
import { useChartPanel } from './composables/useChartPanel'
import { useQueryResults } from './composables/useQueryResults'
import { useChartResults } from './composables/useChartResults'
import { useSelection } from './composables/useSelection'
import { IS_DESKTOP, IN_WINDOW_MENU } from './lib/env'
import { NARROW } from './lib/narrow'
import { scheduleTemplateFit } from './lib/templateFit'
import { usePendingFullscreen } from './composables/usePendingFullscreen'
import { useExerciseResults } from './composables/useExerciseResults'
import { useAutoSize, installAutoSize } from './composables/useAutoSize'
import { layoutSample, SAMPLE_LAYOUTS, type SampleLayoutStyle } from './lib/sampleLayout'
import { getNodeCanvasBounds } from './lib/canvasGeometry'
import type { Connection } from './lib/connection'
import { dataFormat, readDrop, type PickedFolder } from './lib/dataFolder'
import { parseBundle, bundleTabs, bundleViews, cleanNodes, type BundleNode, codeItems } from './lib/bundle'
import type * as main from '../bindings/sql.garden/models'

const { init, isReady, isLoading, initError, exec, query, getTableInfo, importTableFromJSON } = useDuckDB()
const schemaStore = useSchemaStore()
setServerTableSource(() => schemaStore.canvases.flatMap((c) => c.nodes.filter((n) => n.kind === 'query')))
const { loadAll, flushCanvas, startAutoSave, saveAndStopAutoSave, stopAutoSave, reloadFromStore } = usePersistence({ reviewSQL })

// SQL that arrived in the folder's files (a git pull, another editor) is shown
// before it runs.
const sqlReview = ref<{ nodes: BundleNode[]; done: (choice: 'once' | 'always' | 'close') => void } | null>(null)

async function reviewSQL(state: string, changed: string) {
  const { ApproveSQL, CloseWorkspaceFolder } = await import('../bindings/sql.garden/app')
  const nodes = cleanNodes(JSON.parse(changed))
  const choice = codeItems(nodes).length
    ? await new Promise<'once' | 'always' | 'close'>((done) => { sqlReview.value = { nodes, done } })
    : 'once'
  sqlReview.value = null
  if (choice !== 'close') return ApproveSQL(state, choice === 'always')
  await CloseWorkspaceFolder()
  window.location.reload()
  await new Promise(() => {}) // the page is going away: load nothing more
}
const { markAppReady } = useAppReady()
const { loadTheme, reloadTheme } = useTheme()
const { selectedIds } = useSelection()
const { contextMenu, openWorkspaceMenu, close: closeContextMenu } = useContextMenu()
const { openPanel, closePanel, previewChartId, openPreview } = useChartPanel()
const { results: queryResults } = useQueryResults()
const { chartResults } = useChartResults()
const { pendingFullscreenId } = usePendingFullscreen()
const { navigateRequest } = useExerciseResults()
const showPalette = ref(false)
const showSettings = ref(false)
const settingsInitialTab = ref<'appearance' | 'mcp' | 'updates' | undefined>(undefined)
const showDatasetPicker = ref(false)
const showCloneModal = ref(false)
const showExportTemplate = ref(false)
const showSyncModal = ref(false)
// The folder has to hold what's on screen before it's compared, and nothing
// may write to it while a sync is being chosen.
async function openSync() {
  if (showSyncModal.value) return
  try {
    await saveAndStopAutoSave()
  } catch (e) {
    startAutoSave()
    window.alert(`The canvas couldn't be saved, so the workspace wasn't checked.\n\n${e}`)
    return
  }
  showSyncModal.value = true
}
function closeSync() {
  showSyncModal.value = false
  startAutoSave()
}
const reloadWindow = () => window.location.reload()
// Cloning first means autosave only stops for the switch itself.
function openClonedWorkspace(path: string) {
  showCloneModal.value = false
  openRecentWorkspace(path)
}
const showFabMore = ref(false)
// Close the bottom bar's "+" menu on a press anywhere else.
function onFabOutside(e: PointerEvent) {
  if (!(e.target as HTMLElement).closest?.('.fab-more')) showFabMore.value = false
}
watch(showFabMore, (open) => {
  if (open) window.addEventListener('pointerdown', onFabOutside, true)
  else window.removeEventListener('pointerdown', onFabOutside, true)
})
const showHelp = ref(false)
const updateBanner = ref(false)
const updater = useUpdater()

// ── Workspace folders (desktop) ──────────────────────────────────────────────
// Where this window's canvases are stored: the app's own storage, or a folder.
const workspace = ref<{ kind: string; path: string; name: string; author?: string } | null>(null)
// Set when files in the open folder changed outside the app; saving is paused.
const changedOnDisk = ref('')
// Shown for a few seconds after the canvas reloads files changed outside the app.
const reloadNotice = ref('')
let reloadNoticeTimer: ReturnType<typeof setTimeout> | undefined
let reloading: Promise<void> | null = null
let reloadAgain = false

// Files in the open folder changed outside the app: the folder wins. Reload
// in place (one reload at a time; a change during a reload triggers another).
async function onFilesChanged(files: string[]) {
  if (reloading) { reloadAgain = true; return }
  reloading = (async () => {
    do {
      reloadAgain = false
      const { undoable } = await reloadFromStore()
      useQueryFiles().refresh().catch(console.warn) // Explore panes show these too
      changedOnDisk.value = ''
      const n = files.length
      const what = n === 1 ? files[0].replace(/ \((new|changed|removed)\)$/, '') : `${n} files`
      reloadNotice.value = `Reloaded from the folder: ${what} changed outside sql.garden.` +
        (undoable ? ' ⌘Z brings back your version.' : '')
      clearTimeout(reloadNoticeTimer)
      reloadNoticeTimer = setTimeout(() => { reloadNotice.value = '' }, 8000)
    } while (reloadAgain)
  })().catch((e) => { console.warn('Reloading from the folder failed:', e) }).finally(() => { reloading = null })
}

async function refreshWorkspace() {
  const { GetWorkspaceInfo } = await import('../bindings/sql.garden/app')
  workspace.value = await GetWorkspaceInfo()
}

// Saves, switches this window's workspace (the Go call shows any dialogs),
// then reloads the window onto it. A cancelled dialog changes nothing.
async function switchWorkspace(run: () => Promise<{ kind: string } | void>) {
  try {
    await saveAndStopAutoSave()
  } catch (e) {
    startAutoSave()
    window.alert(`The canvas couldn't be saved, so the workspace wasn't changed.\n\n${e}`)
    return
  }
  try {
    const res = await run()
    if (res && !res.kind) { startAutoSave(); return } // cancelled
    window.location.reload()
  } catch (e) {
    startAutoSave()
    window.alert(String(e))
  }
}

// A template runs locked. A workspace doesn't, so show its SQL before saving
// one as the other.
const templateReview = ref<BundleNode[] | null>(null)

function saveAsWorkspace() {
  if (workspace.value?.kind === 'template') {
    templateReview.value = cleanNodes(schemaStore.canvases.flatMap((c) =>
      (c.id === schemaStore.activeCanvasId ? schemaStore.nodes : c.nodes).map(serializeForExport)))
    return
  }
  runSaveAsWorkspace()
}

function runSaveAsWorkspace() {
  templateReview.value = null
  switchWorkspace(async () => (await import('../bindings/sql.garden/app')).SaveAsWorkspaceFolder())
}

// A folder sql.garden hasn't opened before shows its SQL first. Go holds it
// until it's approved here.
const workspaceReview = ref<{ id: string; path: string; nodes: BundleNode[] } | null>(null)
let canvasReady = false // approving saves this canvas, so it must have loaded

async function takeWorkspaceReview() {
  if (!IS_DESKTOP || !canvasReady || workspaceReview.value) return
  const { TakeWorkspaceReview } = await import('../bindings/sql.garden/app')
  const review = await TakeWorkspaceReview()
  if (!review) return
  const state = JSON.parse(review.state)
  const canvases: { nodes?: unknown[] }[] = state.canvases ?? []
  const nodes = cleanNodes([...canvases.flatMap((c) => c.nodes ?? []), ...exploreCode(state.exploreTabs)])
  workspaceReview.value = { id: review.id, path: review.path, nodes }
  if (!codeItems(nodes).length) approveWorkspaceReview() // nothing to show
}

async function approveWorkspaceReview() {
  const review = workspaceReview.value
  if (!review) return
  workspaceReview.value = null
  const { ApproveWorkspaceReview } = await import('../bindings/sql.garden/app')
  await switchWorkspace(() => ApproveWorkspaceReview(review.id))
  takeWorkspaceReview()
}

async function dismissWorkspaceReview() {
  const review = workspaceReview.value
  if (!review) return
  workspaceReview.value = null
  const { DismissWorkspaceReview } = await import('../bindings/sql.garden/app')
  await DismissWorkspaceReview(review.id)
  takeWorkspaceReview()
}

function reloadFromDisk() {
  stopAutoSave() // the folder wins; the app's version is in .garden/unsaved-canvas.json
  window.location.reload()
}
const loadError = ref<string | null>(null)
const pendingPackUrl = ref<string | null>(null)
const packImporting = ref(false)

const WEB_QUICKSTART = `# Welcome to sql.garden 🌱

An infinite canvas SQL workspace powered by **DuckDB WebAssembly** — everything runs locally in your browser.

---

## Get started

| Action | How |
|---|---|
| Load sample data | **File → Open Sample…** |
| Import CSV / Parquet / JSON | **Import** or press \`I\` |
| Add a SQL query node | Press \`Q\` |
| Add a chart | Press \`C\` |
| Add a note | Press \`N\` |
| Fit canvas to view | Press \`F\` |
| Jump to any node | Press \`⌘K\` |

Press **\`?\`** anytime to see all keyboard shortcuts.

---

> Data is **in-memory only** in the browser — re-import or reload a sample each session. Canvas layout is saved automatically.`

function newNodePosition(offsetX: number, offsetY: number): { x: number; y: number } {
  if (inDocumentView.value) return appendPosition(schemaStore.nodes)
  const center = canvasRef.value?.getCenter() ?? { x: 200, y: 200 }
  return { x: center.x - offsetX, y: center.y - offsetY }
}

function addQueryNode() {
  const pos = newNodePosition(140, 80)
  const n = schemaStore.nodes.filter((n) => n.kind === 'query').length + 1
  const id = `query_${Date.now()}`
  schemaStore.addQueryNode({
    id,
    name: `query_${n}`,
    x: pos.x,
    y: pos.y,
    sql: '',
  })
  focusEditorOf(id)
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addChartNode() {
  const pos = newNodePosition(170, 120)
  const n = schemaStore.nodes.filter((n) => n.kind === 'chart').length + 1
  const id = `chart_${Date.now()}`
  schemaStore.addChartNode({
    id,
    name: `chart_${n}`,
    x: pos.x,
    y: pos.y,
    sourceId: null,
    sql: '',
    chartType: 'barY',
    xColumn: '',
    yColumn: '',
  })
  openPanel(id)
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addMarkdownNode() {
  const pos = newNodePosition(150, 100)
  const n = schemaStore.nodes.filter((n) => n.kind === 'markdown').length + 1
  const id = `md_${Date.now()}`
  schemaStore.addMarkdownNode({
    id,
    name: `note_${n}`,
    x: pos.x,
    y: pos.y,
    content: '',
  })
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addIngestNode() {
  const pos = newNodePosition(170, 80)
  const n = schemaStore.nodes.filter((n) => n.kind === 'ingest').length + 1
  const id = `ingest_${Date.now()}`
  schemaStore.addIngestNode({
    id,
    name: `ingest_${n}`,
    x: pos.x,
    y: pos.y,
    color: '#6366f1',
    mode: 'generator',
    sql: '',
    url: '',
    targetTable: '',
    conflictMode: 'append',
    interval: 0,
  })
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addExerciseNode() {
  const pos = newNodePosition(220, 160)
  const n = schemaStore.nodes.filter((n) => n.kind === 'exercise').length + 1
  const id = `exercise_${Date.now()}`
  schemaStore.addExerciseNode({
    id,
    name: `exercise_${n}`,
    x: pos.x,
    y: pos.y,
    color: '#f59e0b',
    sql: '',
    prompt: '',
    checks: [],
    revealHintsAfter: 0,
  })
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addTestNode() {
  const pos = newNodePosition(200, 160)
  const n = schemaStore.nodes.filter((n) => n.kind === 'test').length + 1
  const id = `test_${Date.now()}`
  schemaStore.addTestNode({
    id,
    name: `Test ${n}`,
    x: pos.x,
    y: pos.y,
    sql: 'SELECT 1 AS ok',
    assertionMode: 'no_rows',
    interval: 0,
    history: [],
  })
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

function addSection() {
  const pos = newNodePosition(200, 150)
  const id = `section_${Date.now()}`
  schemaStore.addSection({
    id,
    name: 'Section',
    x: pos.x,
    y: pos.y,
    w: 400,
    h: 300,
  })
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
}

// ── Report export ─────────────────────────────────────────────────────────────
const exportingReport = ref(false)

/** Saves what's on screen as a self-contained HTML report, or opens it to print as a PDF. */
async function exportReport(format: 'html' | 'pdf' = 'html') {
  if (exportingReport.value) return
  exportingReport.value = true
  try {
    const view = inDocumentView.value ? activeView.value : undefined
    const nodes = view ? reportCards(schemaStore.nodes, view) : [...schemaStore.nodes]
    const queries = inDocumentView.value ? [] : nodes.filter((n) => n.kind === 'query' && n.sql.trim()).map((n) => n.id)
    const charts = nodes.filter((n) => n.kind === 'chart').map((n) => n.id)
    // Off-screen cards aren't mounted, so they haven't run or drawn: pin them
    // until every query has a result and every chart has drawn.
    const pins = useCanvasPins()
    const pinnedHere = inDocumentView.value ? [] : [...queries, ...charts].filter((id) => !pins.pinned.has(id))
    pinnedHere.forEach((id) => pins.pin(id))
    const captured: Record<string, ChartCapture | undefined> = {}
    try {
      // Until every chart has drawn and stopped changing (it redraws once it
      // knows its width) and nothing is running. A chart that was never run
      // has nothing to wait for.
      const started = Date.now()
      const running = () => [...queries, ...charts].some((id) => queryResults[id]?.isRunning || chartResults[id]?.isRunning)
      for (;;) {
        await new Promise((r) => setTimeout(r, 150))
        let chartsDone = true
        for (const id of charts) {
          const c = captureChart(id)
          if (!c || JSON.stringify(c) !== JSON.stringify(captured[id])) chartsDone = false
          if (c) captured[id] = c
        }
        const queriesDone = queries.every((id) => queryResults[id] && !queryResults[id].isRunning)
        const waited = Date.now() - started
        if ((queriesDone && chartsDone) || (waited > 2000 && !running() && inDocumentView.value) || waited > 10_000) break
      }
    } finally {
      pinnedHere.forEach((id) => pins.unpin(id))
    }

    const results: Record<string, ReportData | undefined> = {}
    for (const n of nodes) {
      if (n.kind === 'query') results[n.id] = queryResults[n.id]
      if (n.kind === 'chart') results[n.id] = n.sourceId ? queryResults[n.sourceId] : chartResults[n.id]
    }
    // A filtered dashboard exports what it shows, and says which filters.
    const shown = documentViewRef.value && 'filtered' in documentViewRef.value ? documentViewRef.value.filtered : {}
    Object.assign(results, shown)
    const filters = view && Object.keys(shown).length
      ? Object.entries(paramValues(tabParams(view.id))).filter(([, v]) => v !== '').map(([k, v]) => `${k} = ${v}`).join(', ')
      : ''
    const canvasName = schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas'
    const html = buildReport({
      title: view ? `${canvasName}: ${view.name}` : canvasName,
      subtitle: [workspace.value?.name, filters && `filtered by ${filters}`].filter(Boolean).join(' · '),
      layout: view ? { beside: view.beside, widths: view.widths, dashboard: view.kind === 'dashboard' } : undefined,
      print: format === 'pdf' && IS_DESKTOP,
      nodes,
      manualOrder: !!view || schemaStore.manualOrder,
      results,
      charts: captured,
      generatedAt: new Date(),
    })
    if (format === 'html') await saveText(`${exportName(view?.name)}.html`, html, 'text/html')
    else if (IS_DESKTOP) {
      const { PrintReport } = await import('../bindings/sql.garden/app')
      await PrintReport(html)
    } else printInFrame(html)
  } catch (err) {
    loadError.value = `Export failed: ${err instanceof Error ? err.message : String(err)}`
    setTimeout(() => { loadError.value = null }, 6000)
  } finally {
    exportingReport.value = false
  }
}

async function exportCanvasMarkdown() {
  const view = inDocumentView.value ? activeView.value : undefined
  const canvasName = schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas'
  const nodes = view ? reportCards(schemaStore.nodes, view) : schemaStore.nodes
  const md = buildMarkdown(view ? `${canvasName}: ${view.name}` : canvasName, nodes, !!view || schemaStore.manualOrder)
  await saveText(`${exportName(view?.name)}.md`, md, 'text/markdown')
}

function exportName(view?: string): string {
  const canvas = schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas'
  return (view ? `${canvas} - ${view}` : canvas).replace(/[\\/:*?"<>|]+/g, '-').trim() || 'report'
}

async function saveText(file: string, text: string, type: string) {
  if (IS_DESKTOP) {
    const { SaveFileWithDialog } = await import('../bindings/sql.garden/app')
    await SaveFileWithDialog(file, text)
  } else {
    const url = URL.createObjectURL(new Blob([text], { type }))
    const a = document.createElement('a')
    a.href = url; a.download = file
    document.body.appendChild(a); a.click(); document.body.removeChild(a)
    setTimeout(() => URL.revokeObjectURL(url), 150)
  }
}

/** Web: prints the report from a frame of its own, leaving the app as it is. */
function printInFrame(html: string) {
  const frame = document.createElement('iframe')
  // No scripts: the frame is only laid out and printed.
  frame.setAttribute('sandbox', 'allow-same-origin allow-modals')
  frame.style.cssText = 'position: fixed; width: 0; height: 0; border: 0;'
  frame.onload = () => {
    frame.contentWindow?.addEventListener('afterprint', () => frame.remove())
    frame.contentWindow?.print()
  }
  frame.srcdoc = html
  document.body.appendChild(frame)
}

watch(viewExportRequest, async (request) => {
  if (!request) return
  viewExportRequest.value = null
  setActiveCanvasView(request.id)
  await nextTick()
  if (request.format === 'markdown') await exportCanvasMarkdown()
  else await exportReport(request.format)
})

/**
 * A chart with its own SQL has no inputs, so it gets the values filled in. With
 * one missing it keeps the variables, and says which when it runs.
 */
function chartSql(sql: string, connection?: Connection, paramsFrom?: string): string {
  try {
    return boundSql({ id: paramsFrom, sql, connection })
  } catch {
    return sql
  }
}

function onPanelCreate(payload: { type: 'query' | 'chart'; sql: string; connection?: Connection; paramsFrom?: string; openFullscreen?: boolean }) {
  if (payload.type === 'query') {
    const pos = newNodePosition(140, 80)
    const n = schemaStore.nodes.filter((n) => n.kind === 'query').length + 1
    const id = `query_${Date.now()}`
    schemaStore.addQueryNode({
      id,
      name: `query_${n}`,
      x: pos.x,
      y: pos.y,
      sql: payload.sql,
      connection: payload.connection,
    })
    if (payload.paramsFrom) copyParamValues(payload.paramsFrom, id)
    if (inDocumentView.value) documentViewRef.value?.focusNode(id)
    else if (payload.openFullscreen) pendingFullscreenId.value = id
  } else {
    const pos = newNodePosition(170, 120)
    const n = schemaStore.nodes.filter((n) => n.kind === 'chart').length + 1
    const id = `chart_${Date.now()}`
    schemaStore.addChartNode({
      id,
      name: `chart_${n}`,
      x: pos.x,
      y: pos.y,
      sourceId: null,
      sql: chartSql(payload.sql, payload.connection, payload.paramsFrom),
      connection: payload.connection,
      chartType: 'barY',
      xColumn: '',
      yColumn: '',
    })
    if (inDocumentView.value) documentViewRef.value?.focusNode(id)
  }
}

// ── Explore tabs ──
const { showExplore } = usePrefs()
const exploreOpen = ref(false)
const exploring = computed(() => showExplore.value && exploreOpen.value)
// Practice: the canvas's exercises, one to a page, in place of the canvas.
const practiceOpen = ref(false)
const practiceStart = ref<string>()
const practicing = computed(() => practiceOpen.value && !exploring.value)
const canvasHidden = computed(() => exploring.value || practicing.value)
const inDocumentView = computed(() => !canvasHidden.value && isDocumentView(schemaStore.activeCanvasId))

const activeView = useActiveView()
const viewMode = computed(() => activeView.value?.id ?? (inDocumentView.value ? 'document' : 'canvas'))

function uniqueViewName(base: string): string {
  const taken = new Set(schemaStore.views.map((v) => v.name))
  let name = base
  for (let i = 2; taken.has(name); i++) name = `${base} ${i}`
  return name
}

/** A new view starts as what's on screen: the open view, or the document. */
function createView(kind: 'document' | 'dashboard' = 'document') {
  const from = activeView.value
  const nodes = schemaStore.nodes
  const flat = (items: OutlineItem[]): string[] => items.flatMap((i) => [i.node.id, ...flat(i.children)])
  const hidden = hiddenIds(nodes, 'document')
  const cards = from ? from.cards : flat(outlineTree(nodes, schemaStore.manualOrder)).filter((id) => !hidden.has(id))
  const show = from ? from.show : Object.fromEntries(nodes.flatMap((n) => (n.docDisplay ? [[n.id, n.docDisplay]] : [])))
  const dashboard = kind === 'dashboard'
  // A dashboard leaves tables and imports on the canvas.
  const taken = dashboard ? cards.filter((c) => nodes.some((n) => n.id === c && ON_DASHBOARD.has(n.kind))) : cards
  // A new dashboard packs its tiles; a copy of a view keeps the rows it had.
  const rows = from?.kind === kind ? { beside: from.beside, widths: from.widths }
    : dashboard ? { beside: packedBeside(taken.flatMap((c) => nodes.find((n) => n.id === c) ?? [])) }
    : { beside: from?.beside, widths: from?.widths }
  const id = schemaStore.createView(uniqueViewName(dashboard ? 'Dashboard' : 'View'), taken, show, { kind: dashboard ? kind : undefined, ...rows })
  // A new view is there to be arranged.
  setViewEditing(id, true)
  setActiveCanvasView(id)
  nextTick(() => { useViewRename().renamingViewId.value = id })
}

function duplicateView(id: string) {
  const view = schemaStore.views.find((v) => v.id === id)
  if (view) setActiveCanvasView(schemaStore.createView(uniqueViewName(`${view.name} copy`), view.cards, view.show, view))
}

function renameViewFrom(id: string) {
  setActiveCanvasView(id)
  nextTick(() => { useViewRename().renamingViewId.value = id })
}

function setActiveCanvasView(wanted: string) {
  const id = schemaStore.activeCanvasId
  if (!id) return
  const mode = wanted === 'last' ? documentViewFor(id) : wanted
  exploreOpen.value = false
  practiceOpen.value = false
  closeContextMenu()
  // The selection comes along, and the view goes to it.
  const chosen = selectedIds.value.size === 1 ? [...selectedIds.value][0] : null
  if (chosen) nextTick(() => nextTick(() => onFocusNode(chosen)))
  if (mode !== 'canvas') {
    if (canvasRef.value) schemaStore.saveViewport(id, canvasRef.value.getViewport())
    setCanvasViewMode(id, mode)
  } else {
    setCanvasViewMode(id, 'canvas')
    nextTick(() => {
      const vp = schemaStore.getViewport(id)
      if (vp) canvasRef.value?.setViewport(vp.x, vp.y, vp.zoom)
      else canvasRef.value?.fitView()
    })
  }
}

function toggleDocumentView() {
  if (canvasHidden.value) {
    setActiveCanvasView('document')
    return
  }
  const id = schemaStore.activeCanvasId
  if (!isDocumentView(id) && canvasRef.value) schemaStore.saveViewport(id, canvasRef.value.getViewport())
  closeContextMenu()
  selectedIds.value = new Set()
  const next = toggleCanvasViewMode(id)
  if (next === 'canvas') {
    nextTick(() => {
      const vp = schemaStore.getViewport(id)
      if (vp) canvasRef.value?.setViewport(vp.x, vp.y, vp.zoom)
      else canvasRef.value?.fitView()
    })
  }
}
function openPractice(start?: string) {
  practiceStart.value = start
  if (!schemaStore.nodes.some((n) => n.kind === 'exercise')) { showAssertions.value = true; return }
  closeContextMenu()
  closePanel()
  selectedIds.value = new Set()
  exploreOpen.value = false
  practiceOpen.value = true
}
const exploreKey = computed(() => workspace.value?.path || 'app')
watch(exploreKey, useExerciseResults().loadProgress, { immediate: true })
const explore = useExplore()
const { tabs: exploreTabs, activeId: exploreTabId } = explore
const activeCanvasName = computed(() =>
  schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Main',
)
const exportTemplateExplore = computed(() =>
  toExploreLayouts(explore.tabs.value, (id) => paneState(id).nodeId),
)
const exportTemplateParamCards = computed(() =>
  schemaStore.nodes
    .filter((n) => Object.keys(paramValues(n.id)).length > 0)
    .map((n) => n.name || n.id),
)
// The tab bar lists the Explore tabs before Explore is first opened.
watch([exploreKey, showExplore], ([key, on]) => { if (on) explore.load(key) }, { immediate: true })

function openExplore(id?: string) {
  if (id) explore.selectTab(id)
  closeContextMenu()
  closePanel()
  selectedIds.value = new Set()
  practiceOpen.value = false
  exploreOpen.value = true
}

// Commands that act on the canvas, which is out of sight while exploring or practicing.
const CANVAS_ONLY = /^(add-|zoom-|toggle-)|^(export-report|export-markdown|duplicate|group|ungroup|find-node|run-all|fit-view|mosaic)$/
// Commands that only apply to the 2D canvas surface (not Document view).
const CANVAS_2D_ONLY = /^(zoom-|fit-view|mosaic|duplicate)$/
function hiddenCanvasCommand(id: string): boolean {
  if (canvasHidden.value) {
    if (id === 'undo' || id === 'redo') return false
    if (id === 'delete') return !editableFocus()
    return CANVAS_ONLY.test(id)
  }
  if (inDocumentView.value) {
    return CANVAS_2D_ONLY.test(id)
  }
  return false
}

function onExploreChart(chart: { sql: string; connection?: Connection; paramsFrom?: string; display: ChartDisplay }) {
  exploreOpen.value = false
  nextTick(() => {
    const pos = newNodePosition(170, 120)
    const n = schemaStore.nodes.filter((n) => n.kind === 'chart').length + 1
    const id = `chart_${Date.now()}`
    schemaStore.addChartNode({
      id, name: `chart_${n}`, x: pos.x, y: pos.y, sourceId: null,
      sql: chartSql(chart.sql, chart.connection, chart.paramsFrom), connection: chart.connection, ...chart.display,
    })
    if (inDocumentView.value) documentViewRef.value?.focusNode(id)
  })
}

function onExploreQuery(sql: string, connection?: Connection, paramsFrom?: string) {
  exploreOpen.value = false
  nextTick(() => onPanelCreate({ type: 'query', sql, connection, paramsFrom }))
}

function onExploreAddToLog(sql: string, connection?: Connection, paramsFrom?: string) {
  const activeId = schemaStore.activeCanvasId
  exploreOpen.value = false
  practiceOpen.value = false
  setCanvasViewMode(activeId, 'document')
  const pos = appendPosition(schemaStore.nodes)
  const existing = new Set(schemaStore.nodes.map((n) => n.name))
  let n = schemaStore.nodes.filter((node) => node.kind === 'query').length + 1
  let name = `query_${n}`
  while (existing.has(name)) name = `query_${++n}`
  const id = `query_${Date.now()}`
  schemaStore.addQueryNode({
    id,
    name,
    x: pos.x,
    y: pos.y,
    sql,
    connection,
  })
  if (paramsFrom) copyParamValues(paramsFrom, id)
  nextTick(() => documentViewRef.value?.focusNode(id))
}

// ── Canvas tab management ─────────────────────────────────────────────────────
function onTabSwitch(id: string) {
  exploreOpen.value = false
  practiceOpen.value = false
  if (id === schemaStore.activeCanvasId) return
  // Save current viewport before switching
  if (canvasRef.value) schemaStore.saveViewport(schemaStore.activeCanvasId, canvasRef.value.getViewport())
  closePanel()
  pendingFullscreenId.value = null
  schemaStore.switchCanvas(id)
  if (!isDocumentView(id)) {
    nextTick(() => {
      const vp = schemaStore.getViewport(id)
      if (vp) canvasRef.value?.setViewport(vp.x, vp.y, vp.zoom)
      else canvasRef.value?.fitView()
    })
  }
}

function onTabAdd() {
  exploreOpen.value = false
  if (canvasRef.value) schemaStore.saveViewport(schemaStore.activeCanvasId, canvasRef.value.getViewport())
  closePanel()
  schemaStore.addCanvas()
  nextTick(() => canvasRef.value?.fitView())
}

function onTabDuplicate(id: string) {
  onTabSwitch(id)
  if (canvasRef.value) schemaStore.saveViewport(id, canvasRef.value.getViewport())
  const view = canvasViewMode(id)
  const copy = schemaStore.duplicateCanvas(id)
  if (!copy) return
  setCanvasViewMode(copy, view)
  nextTick(() => canvasRef.value?.fitView())
}

/** Closing an Explore tab is a step like any other; undoing it shows the tab. */
function onExploreDuplicate(id: string) {
  const added = explore.duplicateTab(id)
  if (!added) return
  openExplore()
  schemaStore.record(added)
}

/** A tab's layout and SQL, with the cards its panes show. */
async function exportExploreTab(id: string) {
  const tab = explore.savedTab(id)
  if (!tab) return
  const wanted = new Set(Object.values(tab.panes).map((p) => p.nodeId))
  // Panes can show cards from any canvas; a chart needs the query it draws.
  const all = schemaStore.canvases.flatMap((c) => c.nodes)
  for (const n of all) if (wanted.has(n.id) && n.kind === 'chart' && n.sourceId) wanted.add(n.sourceId)
  const nodes: Record<string, unknown>[] = []
  for (const node of all.filter((n) => wanted.has(n.id))) {
    const n = serializeForExport(node)
    if ((node.kind === 'data' || node.kind === 'table') && isReady.value) {
      try { n._rows = (await query(`SELECT * FROM "${node.name.replace(/"/g, '""')}"`)).rows } catch { /* metadata only */ }
    }
    nodes.push(n)
  }
  await saveBundle(`${tab.name}.sql.garden.json`, { version: 1, exportedAt: new Date().toISOString(), nodes, explore: [tab] })
}

async function saveBundle(filename: string, bundle: object) {
  const json = JSON.stringify(bundle, null, 2)
  if (IS_DESKTOP) {
    const { SaveFileWithDialog } = await import('../bindings/sql.garden/app')
    await SaveFileWithDialog(filename, json)
  } else {
    const url = URL.createObjectURL(new Blob([json], { type: 'application/json' }))
    const a = document.createElement('a')
    a.href = url; a.download = filename
    document.body.appendChild(a); a.click(); document.body.removeChild(a)
    setTimeout(() => URL.revokeObjectURL(url), 150)
  }
}

function onExploreRemove(id: string) {
  const closed = explore.closeTab(id)
  if (closed) schemaStore.record({ undo: () => { closed.undo(); exploreOpen.value = true }, redo: closed.redo })
}

function onExploreLayout(step: { undo: () => void; redo: () => void }) {
  const inExplore = (run: () => void) => () => { run(); exploreOpen.value = true }
  schemaStore.record({ undo: inExplore(step.undo), redo: inExplore(step.redo) })
}

/** Undo or redo, bringing the canvas it changes on screen first. */
function stepHistory(way: 'undo' | 'redo') {
  const canvas = way === 'undo' ? schemaStore.nextUndoCanvas() : schemaStore.nextRedoCanvas()
  if (canvas) onTabSwitch(canvas)
  schemaStore[way]()
}

// Its view setting is kept, so undo brings the tab back as it was.
function onTabRemove(id: string) {
  const wasActive = id === schemaStore.activeCanvasId
  schemaStore.removeCanvas(id)
  if (!wasActive) return
  if (!isDocumentView(schemaStore.activeCanvasId)) {
    nextTick(() => {
      const vp = schemaStore.getViewport(schemaStore.activeCanvasId)
      if (vp) canvasRef.value?.setViewport(vp.x, vp.y, vp.zoom)
      else canvasRef.value?.fitView()
    })
  }
}

const deletion = useDeleteCards()
const canvasRef = ref<InstanceType<typeof Canvas> | null>(null)
// The document or dashboard on screen: both can be sent to a card and run.
const documentViewRef = ref<InstanceType<typeof DocumentView> | InstanceType<typeof DashboardView> | null>(null)
const sidebarRef = ref<InstanceType<typeof Sidebar> | null>(null)
const queryPanelRef = ref<InstanceType<typeof QueryPanel> | null>(null)
const importModalRef = ref<InstanceType<typeof ImportModal> | null>(null)
const webFileInputRef = ref<HTMLInputElement | null>(null)
// On a phone the side panels cover the canvas, so they start closed.
const showQuery = ref(!NARROW)
// A card sending a query opens the panel to show it.
const { pendingQuery } = useQueryBridge()
watch(pendingQuery, (q) => { if (q !== null) showQuery.value = true })
// Web: a table that couldn't be kept or loaded, shown for a while.
let noticeTimer: ReturnType<typeof setTimeout> | undefined
watch(storageNotice, (notice) => {
  clearTimeout(noticeTimer)
  if (notice) noticeTimer = setTimeout(() => { storageNotice.value = null }, 8000)
})
const showSidebar = ref(!NARROW)
// Only one panel fits over a phone-sized canvas.
if (NARROW) {
  watch(showSidebar, (open) => { if (open) showQuery.value = false })
  watch(showQuery, (open) => { if (open) showSidebar.value = false })
}
const showAssertions = ref(false)
const showTests = ref(false)
const showImport = ref(false)
const initialDrop = shallowRef<{ files: File[]; folders: PickedFolder[] } | null>(null)
const initialPathsForModal = ref<string[]>([])

// ── Run All ───────────────────────────────────────────────────────────────────
/** Rerun every query, inline chart and test on the active canvas. */
function runAllNodes() {
  if (!isReady.value) return
  if (inDocumentView.value) {
    void documentViewRef.value?.runAllInOrder()
    return
  }
  runAll(schemaStore.nodes)
}

const DROPPABLE = /\.(csv|tsv|txt|parquet|json|jsonl|sqlite|db|duckdb)$/i

async function handleFileDrop(_x: number, _y: number, paths: string[]) {
  if (!isReady.value) return

  const bundles = paths.filter((p) => p.endsWith('.sql.garden.json'))
  // Anything without a data extension may still be a folder of data files.
  const others = paths.filter((p) => !p.endsWith('.sql.garden.json'))
  const { InspectPaths } = await import('../bindings/sql.garden/app')
  const folders = new Set(((await InspectPaths(others).catch(() => null)) ?? []).filter((p) => p.isDir).map((p) => p.path))
  const dataFiles = others.filter((p) => DROPPABLE.test(p) || folders.has(p))

  for (const path of bundles) {
    try {
      const { ReadTextFile } = await import('../bindings/sql.garden/app')
      const text = await ReadTextFile(path)
      await reviewAndImport(path, parseBundle(text), bundleTabs(text), bundleViews(text))
    } catch (err) {
      loadError.value = `Node import failed: ${err instanceof Error ? err.message : String(err)}`
      setTimeout(() => { loadError.value = null }, 6000)
    }
  }

  if (!dataFiles.length) return
  if (showImport.value && importModalRef.value) {
    importModalRef.value.enqueuePaths(dataFiles)
  } else {
    initialPathsForModal.value = dataFiles
    showImport.value = true
  }
}

// The web sandbox takes drops itself; on desktop Wails reports them with paths.
// Capture phase, so an editor under the pointer doesn't paste the file in.
function onWebDragOver(e: DragEvent) {
  if (e.dataTransfer?.types.includes('Files')) e.preventDefault()
}
async function onWebDrop(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('Files')) return
  e.preventDefault()
  e.stopPropagation()
  if (!isReady.value) return
  const { files, folders } = await readDrop(e.dataTransfer)
  const isBundle = (f: File) => f.name.endsWith('.sql.garden.json')
  for (const file of files.filter(isBundle)) await importBundleFile(file)
  const drop = { files: files.filter((f) => !isBundle(f) && dataFormat(f.name)), folders }
  if (!drop.files.length && !drop.folders.length) return
  if (showImport.value && importModalRef.value) {
    importModalRef.value.enqueueDrop(drop)
  } else {
    initialDrop.value = drop
    showImport.value = true
  }
}

function onFocusNode(id: string) {
  if (NARROW) showSidebar.value = false // it's lying over the card
  if (inDocumentView.value) documentViewRef.value?.focusNode(id)
  else canvasRef.value?.focusNode(id)
}

async function revealWorkspace() {
  try {
    const { RevealWorkspace } = await import('../bindings/sql.garden/app')
    await RevealWorkspace()
  } catch (err) {
    loadError.value = `Couldn't show the folder: ${err instanceof Error ? err.message : String(err)}`
    setTimeout(() => { loadError.value = null }, 6000)
  }
}

function contextMenuSections(): MenuSection[] {
  const cm = contextMenu.value
  if (!cm) return []

  if (cm.type === 'workspace') return [{ label: revealLabel(), action: revealWorkspace }]

  if (cm.type === 'canvas') {
    return [
      { label: 'Add Query',    shortcut: 'Q', action: () => { if (isReady.value) addQueryNode() } },
      { label: 'Add Chart',    shortcut: 'C', action: () => { if (isReady.value) addChartNode() } },
      { label: 'Add Note',     shortcut: 'N', action: addMarkdownNode },
      { label: 'Add Section',  shortcut: 'S', action: addSection },
      { label: 'Add Test',     shortcut: 'T', action: () => { if (isReady.value) addTestNode() } },
      { label: 'Add Ingest',   shortcut: 'G', action: () => { if (isReady.value) addIngestNode() } },
      { label: 'Add Exercise', shortcut: 'E', action: () => { if (isReady.value) addExerciseNode() } },
      { divider: true },
      { label: 'Paste', shortcut: accelLabel('CmdOrCtrl+V'), action: pasteFromClipboard },
      { label: 'Import nodes from .sql.garden.json…', action: () => jsonImportInputRef.value?.click() },
      { divider: true },
      { label: 'Run All', shortcut: accelLabel('CmdOrCtrl+Shift+R'), action: runAllNodes },
      { label: 'Fit View', shortcut: 'F', action: () => canvasRef.value?.fitView() },
      { label: 'Arrange as Mosaic', shortcut: accelLabel('CmdOrCtrl+Shift+M'), action: autoMosaic },
      { divider: true },
      { label: 'Export Report…', shortcut: accelLabel('CmdOrCtrl+E'), action: () => exportReport() },
      { label: 'Export as Markdown…', action: exportCanvasMarkdown },
    ]
  }

  // node menu
  const { id } = cm
  const node = schemaStore.nodes.find((n) => n.id === id)
  if (!node) return []

  const isSection = node.kind === 'section'
  const multiNonSection = selectedIds.value.size >= 2 &&
    [...selectedIds.value].every((sid) => schemaStore.nodes.find((n) => n.id === sid)?.kind !== 'section')

  const items: MenuSection[] = []

  if (isSection) {
    items.push({ label: 'Fit to Contents', action: () => fitSectionContents(id) })
    // A mosaic would pull cards out of the sections inside.
    const holds = descendants(sectionMembership(schemaStore.nodes), id)
    if (!holds.some((h) => schemaStore.nodes.find((n) => n.id === h)?.kind === 'section')) {
      items.push({ label: 'Mosaic Contents', action: () => mosaicSectionContents(id) })
    }
    items.push({ divider: true })
  }

  // What Group and Ungroup act on: the selection, if the card is part of it.
  const chosen = selectedIds.value.has(id) ? [...selectedIds.value] : [id]
  if (chosen.length === 1) items.push({ label: 'Rename', action: () => { useLayerRename().renamingId.value = id } })
  items.push({ label: 'Group', shortcut: accelLabel('CmdOrCtrl+G'), action: () => groupSelection(chosen) })
  if (chosen.some((sid) => schemaStore.nodes.find((n) => n.id === sid)?.kind === 'section')) {
    items.push({ label: 'Ungroup', shortcut: accelLabel('CmdOrCtrl+Shift+G'), action: () => schemaStore.ungroup(chosen) })
  }
  const view = inDocumentView.value ? 'document' : 'canvas'
  const hide = !node[hideKey(view)]
  items.push({
    label: view === 'canvas' ? (hide ? 'Hide from Canvas' : 'Show on Canvas') : (hide ? 'Hide from Document' : 'Show in Document'),
    action: () => schemaStore.setHidden(chosen, view, hide),
  })
  items.push({ divider: true })

  if (multiNonSection) {
    items.push({ label: 'Arrange as Mosaic', shortcut: accelLabel('CmdOrCtrl+Shift+M'), action: autoMosaic })
    items.push({ divider: true })
  }

  if (node.kind === 'table' || node.kind === 'data') {
    items.push({ label: 'Edit Table…', action: () => useDataPanel().openPanel(id) })
    items.push({ label: 'Query First 100 Rows', action: () => useQueryBridge().sendQuery(`SELECT * FROM "${node.name.replace(/"/g, '""')}" LIMIT 100;`) })
    items.push({ divider: true })
  }

  if (node.kind === 'chart') {
    items.push({ label: 'Edit Chart…', action: () => openPanel(id) })
    items.push({ label: 'Edit with Preview…', action: () => openPreview(id) })
    items.push({ divider: true })
  }

  if (!isSection && node.viewMode !== 'collapsed' && ['query', 'markdown', 'table', 'data', 'chart'].includes(node.kind)) {
    items.push({ label: 'Fit to Content', action: () => autoSize.fitToContent(id) })
  }

  if (!isSection) {
    items.push({
      label: 'Duplicate',
      shortcut: accelLabel('CmdOrCtrl+D'),
      action: () => {
        const newId = schemaStore.duplicateNode(id)
        if (newId) { selectedIds.value = new Set([newId]); canvasRef.value?.focusNode(newId) }
      },
    })
  }

  const cards = (selectedIds.value.size > 1 && selectedIds.value.has(id) ? [...selectedIds.value] : [id])
    .filter((sid) => (schemaStore.nodes.find((n) => n.id === sid)?.kind ?? 'section') !== 'section')
  if (showExplore.value && cards.length) {
    items.push({ label: 'Add to Explore tab', action: () => { openExplore(); explore.showCards(cards) } })
    if (cards.length > 1) {
      items.push({ label: `New Explore tab with ${cards.length} cards`, action: () => { openExplore(); explore.showCards(cards, true) } })
    }
  }

  // Cross-tab copy — show one item per other canvas
  const copyIds = selectedIds.value.size > 1 && selectedIds.value.has(id)
    ? [...selectedIds.value].filter(sid => schemaStore.nodes.find(n => n.id === sid)?.kind !== 'section')
    : (node.kind !== 'section' ? [id] : [])
  const otherCanvases = schemaStore.canvases.filter(c => c.id !== schemaStore.activeCanvasId)
  if (copyIds.length && otherCanvases.length) {
    items.push({ divider: true })
    for (const canvas of otherCanvases) {
      items.push({
        label: `Copy to "${canvas.name}"`,
        action: () => schemaStore.copyNodesToCanvas(copyIds, canvas.id),
      })
    }
  }

  if (!isSection) items.push({ divider: true })

  const exportIds = selectedIds.value.size > 1 && selectedIds.value.has(id)
    ? [...selectedIds.value]
    : [id]
  items.push(
    { label: 'Bring to Front', action: () => schemaStore.bringToFront(id) },
    { label: 'Send to Back',   action: () => schemaStore.sendToBack(id) },
    { divider: true },
    {
      label: exportIds.length > 1 ? `Export ${exportIds.length} nodes…` : 'Export node…',
      action: () => doExportNodes(exportIds),
    },
    { divider: true },
    {
      label: 'Delete',
      shortcut: accelLabel('Backspace'),
      danger: true,
      action: () => deletion.request(chosen),
    },
  )

  return items
}

function onCreateQueryFromConnection(payload: { name: string; sql: string }) {
  const center = canvasRef.value?.getCenter() ?? { x: 200, y: 200 }
  const baseName = payload.name
  const names = new Set(schemaStore.nodes.map((n) => n.name))
  let name = baseName
  let i = 2
  while (names.has(name)) name = `${baseName}_${i++}`
  const id = `query_${Date.now()}`
  schemaStore.addQueryNode({ id, name, x: center.x - 140, y: center.y - 80, sql: payload.sql })
  canvasRef.value?.focusNode(id)
}

// ── Node export / import ──────────────────────────────────────────────────────

const jsonImportInputRef = ref<HTMLInputElement | null>(null)

function serializeForExport(node: CanvasNode): Record<string, unknown> {
  // Spread all fields; drop sqlHistory (internal undo state, not useful in export)
  const { sqlHistory: _drop, ...rest } = node as any
  return rest
}

const CLIPBOARD_TAG = '__sqlgarden_nodes__'

// What this window last copied. Nodes from anywhere else (another window, or a
// web page that wrote to the clipboard) are reviewed before they're pasted.
let lastCopied = ''

async function copySelectedToClipboard() {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  const toCopy = schemaStore.nodes.filter(n => ids.includes(n.id))
  try {
    const text = JSON.stringify({ [CLIPBOARD_TAG]: true, nodes: toCopy.map(serializeForExport) })
    await navigator.clipboard.writeText(text)
    lastCopied = text
  } catch { /* clipboard access denied */ }
}

async function pasteFromClipboard() {
  try {
    const text = await navigator.clipboard.readText()
    if (!text) return
    const data = JSON.parse(text)
    if (data[CLIPBOARD_TAG] !== true || !Array.isArray(data.nodes)) return
    const nodes = cleanNodes(data.nodes)
    if (text === lastCopied) await importNodeBundle(nodes)
    else await reviewAndImport('Clipboard', nodes)
  } catch { /* not our format or access denied */ }
}

async function doExportNodes(nodeIds: string[]) {
  const toExport = schemaStore.nodes.filter((n) => nodeIds.includes(n.id))
  if (!toExport.length) return
  const exportedNodes: Record<string, unknown>[] = []
  for (const node of toExport) {
    const n = serializeForExport(node)
    if ((node.kind === 'data' || node.kind === 'table') && isReady.value) {
      try {
        const res = await query(`SELECT * FROM "${node.name.replace(/"/g, '""')}"`)
        n._rows = res.rows
      } catch { /* table not in DuckDB — export metadata only */ }
    }
    exportedNodes.push(n)
  }
  const bundle = { version: 1, exportedAt: new Date().toISOString(), nodes: exportedNodes }
  await saveBundle(toExport.length === 1 ? `${toExport[0].name}.sql.garden.json` : 'canvas_nodes.sql.garden.json', bundle)
}

async function exportCanvasTab(canvasId: string) {
  const canvas = schemaStore.canvases.find(c => c.id === canvasId)
  if (!canvas || !canvas.nodes.length) return
  const exportedNodes: Record<string, unknown>[] = []
  for (const node of canvas.nodes) {
    const n = serializeForExport(node)
    if ((node.kind === 'data' || node.kind === 'table') && isReady.value) {
      try {
        const res = await query(`SELECT * FROM "${node.name.replace(/"/g, '""')}"`)
        n._rows = res.rows
      } catch { /* table not in DuckDB — export metadata only */ }
    }
    exportedNodes.push(n)
  }
  const bundle = { version: 1, exportedAt: new Date().toISOString(), nodes: exportedNodes, ...(canvas.views?.length ? { views: canvas.views } : {}) }
  await saveBundle(`${canvas.name}.sql.garden.json`, bundle)
}

async function onNodeImportFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) await importBundleFile(file)
}

async function importBundleFile(file: File) {
  try {
    const text = await file.text()
    await reviewAndImport(file.name, parseBundle(text), bundleTabs(text), bundleViews(text))
  } catch (err) {
    loadError.value = `Node import failed: ${err instanceof Error ? err.message : String(err)}`
    setTimeout(() => { loadError.value = null }, 6000)
  }
}

// ── Import review ─────────────────────────────────────────────────────────────
const pendingReview = ref<{ source: string; nodes: BundleNode[]; done: (ok: boolean) => void } | null>(null)
let reviews: Promise<unknown> = Promise.resolve()

/** Shows the code in nodes, and imports them if the user accepts. One at a time. */
function reviewAndImport(source: string, nodes: BundleNode[], tabs: unknown[] = [], views: CanvasView[] = []): Promise<void> {
  if (!nodes.length && !tabs.length) return Promise.reject(new Error('The file has no cards in it'))
  const next = reviews.then(async () => {
    // The SQL in a tab's panes is reviewed with the cards'.
    const reviewed = [...nodes, ...cleanNodes(exploreCode(tabs))]
    let ok = true
    if (reviewed.length) ok = await new Promise<boolean>((done) => { pendingReview.value = { source, nodes: reviewed, done } })
    pendingReview.value = null
    if (!ok) return
    const ids = await importNodeBundle(nodes, views)
    if (tabs.length && showExplore.value) {
      explore.importTabs(tabs, ids)
      openExplore()
    }
  })
  reviews = next.catch(() => {})
  return next
}

/** Adds a bundle's cards and views as one undo step, and returns each card's new id. */
async function importNodeBundle(rawNodes: BundleNode[], views: CanvasView[] = []): Promise<Record<string, string>> {
  let ids: Record<string, string> = {}
  if (!rawNodes.length) return ids
  await schemaStore.asOneStep(async () => {
    ids = await addBundleCards(rawNodes)
    schemaStore.importViews(views, ids)
  })
  return ids
}

async function addBundleCards(rawNodes: BundleNode[]): Promise<Record<string, string>> {
  const idMap: Record<string, string> = {}

  // Cards that bring their own rows create a table, replacing any of the same
  // name, so those also avoid the tables on other canvases. (A pasted card has
  // no rows and keeps using the table it names.) DuckDB names ignore case.
  const hasRows = (n: BundleNode) => (n.kind === 'data' || n.kind === 'table') && Array.isArray(n._rows) && n._rows.length > 0
  const tableNames = new Set<string>()
  const existingNames = new Set(schemaStore.nodes.map((n) => n.name.toLowerCase()))
  if (rawNodes.some(hasRows)) {
    const tables = await query('SELECT table_name FROM duckdb_tables() UNION SELECT view_name FROM duckdb_views() WHERE NOT internal')
    for (const row of tables.rows) tableNames.add(String(row.table_name).toLowerCase())
  }
  const ts = Date.now()

  function uniqueName(base: string, newTable: boolean): string {
    let name = base
    let i = 2
    while (existingNames.has(name.toLowerCase()) || (newTable && tableNames.has(name.toLowerCase()))) name = `${base}_${i++}`
    existingNames.add(name.toLowerCase())
    return name
  }

  // Center the imported bundle on the current viewport
  const center = canvasRef.value?.getCenter() ?? { x: 400, y: 300 }
  let minX = Infinity, minY = Infinity
  for (const n of rawNodes) {
    if (typeof n.x === 'number' && n.x < minX) minX = n.x
    if (typeof n.y === 'number' && n.y < minY) minY = n.y
  }
  const dx = isFinite(minX) ? center.x - minX - 120 : 40
  const dy = isFinite(minY) ? center.y - minY - 80 : 40

  // Sort: charts last so their sourceId refs are already in idMap
  const sorted = [...rawNodes].sort((a, b) => (a.kind === 'chart' ? 1 : 0) - (b.kind === 'chart' ? 1 : 0))

  for (let i = 0; i < sorted.length; i++) {
    const node = sorted[i] as any
    const oldId = String(node.id ?? '')
    const newId = `${node.kind}_imp_${ts}_${i}`
    if (oldId) idMap[oldId] = newId
    const name = uniqueName(String(node.name ?? `imported_${i}`), hasRows(node))
    const x = (typeof node.x === 'number' ? node.x : 0) + dx
    const y = (typeof node.y === 'number' ? node.y : 0) + dy
    const base = { id: newId, name, x, y, color: node.color, w: node.w, h: node.h, viewMode: node.viewMode }

    if (node.kind === 'query') {
      schemaStore.addQueryNode({ ...base, sql: node.sql ?? '', connection: node.connection })
    } else if (node.kind === 'markdown') {
      schemaStore.addMarkdownNode({ ...base, content: node.content ?? '' })
    } else if (node.kind === 'section') {
      schemaStore.addSection({ ...base, w: node.w ?? 300, h: node.h ?? 200 })
    } else if (node.kind === 'chart') {
      const sourceId = node.sourceId ? (idMap[node.sourceId] ?? null) : null
      schemaStore.addChartNode({
        ...base,
        sourceId,
        sql: node.sql ?? '',
        connection: node.connection,
        chartType: node.chartType ?? 'barY',
        xColumn: node.xColumn ?? '',
        yColumn: node.yColumn ?? '',
        colorColumn: node.colorColumn,
        labelColumn: node.labelColumn,
        chartLabel: node.chartLabel,
        mermaidCode: node.mermaidCode,
        matrixColumns: Array.isArray(node.matrixColumns) ? node.matrixColumns.map(String) : undefined,
        conditions: node.conditions,
        tableColumnConfigs: node.tableColumnConfigs,
        trueText: node.trueText,
        falseText: node.falseText,
        trueColor: node.trueColor,
        falseColor: node.falseColor,
      })
    } else if (node.kind === 'ingest') {
      schemaStore.addIngestNode({
        ...base,
        mode: node.mode ?? 'generator',
        sql: node.sql ?? '',
        url: node.url ?? '',
        targetTable: node.targetTable ?? '',
        conflictMode: node.conflictMode ?? 'append',
        interval: node.interval ?? 0,
      })
    } else if (node.kind === 'test') {
      schemaStore.addTestNode({
        ...base,
        sql: node.sql ?? '',
        connection: node.connection,
        assertionMode: node.assertionMode ?? 'no_rows',
        expectedValue: node.expectedValue,
        operator: node.operator,
        interval: node.interval ?? 0,
        history: [],
      })
    } else if (node.kind === 'exercise') {
      schemaStore.addExerciseNode({
        ...base,
        sql: typeof node.sql === 'string' ? node.sql : '',
        prompt: node.prompt ?? '',
        successText: typeof node.successText === 'string' ? node.successText : '',
        checks: Array.isArray(node.checks) ? node.checks : [],
        revealHintsAfter: typeof node.revealHintsAfter === 'number' ? node.revealHintsAfter : 0,
        nextId: typeof node.nextId === 'string' ? node.nextId : undefined,
      })
    } else if (node.kind === 'data' || node.kind === 'table') {
      let columns = Array.isArray(node.columns) ? node.columns : []
      let rowCount = typeof node.rowCount === 'number' ? node.rowCount : 0
      if (hasRows(node)) {
        await importTableFromJSON(name, JSON.stringify(node._rows))
        columns = await getTableInfo(name)
        const rc = await query(`SELECT COUNT(*) AS n FROM "${name.replace(/"/g, '""')}"`)
        rowCount = Number(rc.rows[0]?.n ?? 0)
      }
      if (node.kind === 'data') {
        schemaStore.addDataNode({ ...base, name, columns, rowCount, columnCasts: node.columnCasts, columnRenames: node.columnRenames, droppedColumns: node.droppedColumns, sourceSql: node.sourceSql, sourceConnection: node.sourceConnection })
      } else {
        schemaStore.addTable({ ...base, name, columns, rowCount, columnCasts: node.columnCasts })
      }
    }
  }
  return idMap
}

async function confirmPackImport() {
  const packURL = pendingPackUrl.value
  if (!packURL) return
  packImporting.value = true
  try {
    let text: string
    if (IS_DESKTOP) {
      const { FetchPackJSON } = await import('../bindings/sql.garden/app')
      text = await FetchPackJSON(packURL)
    } else {
      const resp = await fetch(packURL)
      if (!resp.ok) throw new Error(`Server returned ${resp.status}`)
      text = await resp.text()
    }
    const nodes = parseBundle(text)
    pendingPackUrl.value = null
    await reviewAndImport(packURL, nodes, [], bundleViews(text))
  } catch (err) {
    loadError.value = `Pack import failed: ${err instanceof Error ? err.message : String(err)}`
    setTimeout(() => { loadError.value = null }, 8000)
    pendingPackUrl.value = null
  } finally {
    packImporting.value = false
  }
}

// ── AI node mosaic placement ──────────────────────────────────────────────────
// The grid origin is locked on the FIRST placement of each session so that
// newly-added AI nodes don't shift it right on subsequent calls.
let aiPlacementIndex = 0
let aiOriginX: number | null = null  // null = needs anchoring
let aiOriginY: number | null = null
const AI_W = 340, AI_H = 300, AI_GAP_X = 25, AI_GAP_Y = 25, AI_COLS = 3
let aiPlacedIds: string[] = []
const aiRowY: number[] = []

function nextAIPosition(): { x: number; y: number } {
  if (aiOriginX === null) {
    // Snapshot the canvas right-edge once; subsequent nodes use the same anchor.
    const nodes = schemaStore.nodes
    if (nodes.length === 0) {
      aiOriginX = 100
      aiOriginY = 80
    } else {
      let maxRight = -Infinity
      let minY = Infinity
      for (const n of nodes) {
        const w = (n as any).w ?? AI_W
        if (n.x + w > maxRight) maxRight = n.x + w
        if (n.y < minY) minY = n.y
      }
      aiOriginX = maxRight + AI_GAP_X
      aiOriginY = minY
    }
  }
  // Rows of AI_COLS, spaced by the real (possibly auto-fitted) size of the
  // nodes already placed in this session, so fitted nodes never collide.
  if (aiPlacementIndex === 0) aiPlacedIds = []
  const col = aiPlacementIndex % AI_COLS
  const row = Math.floor(aiPlacementIndex / AI_COLS)
  aiPlacementIndex++
  const boundsOf = (nid: string) => {
    const n = schemaStore.nodes.find((x) => x.id === nid)
    return n ? getNodeCanvasBounds(n) : null
  }
  let y = aiOriginY ?? 80
  if (row > 0) {
    const prevRow = aiPlacedIds.slice((row - 1) * AI_COLS, row * AI_COLS).map(boundsOf).filter(Boolean) as Array<{ y: number; h: number }>
    const prevY = aiRowY[row - 1] ?? y
    y = prevRow.length ? Math.max(...prevRow.map((b) => b.y + b.h)) + AI_GAP_Y : prevY + AI_H + AI_GAP_Y
  }
  aiRowY[row] = col === 0 ? y : (aiRowY[row] ?? y)
  let x = aiOriginX
  if (col > 0) {
    const prev = boundsOf(aiPlacedIds[aiPlacementIndex - 2])
    x = prev ? prev.x + prev.w + AI_GAP_X : aiOriginX + col * (AI_W + AI_GAP_X)
  }
  return { x, y: aiRowY[row] }
}

function applyNodeEdit(id: string, action: main.CanvasAction) {
  if (action.type === 'set_color') { schemaStore.setNodeColor(id, action.name); return }
  if (action.type === 'remove_node') { schemaStore.removeNode(id); return }
  schemaStore.snapshot()
  const node = schemaStore.nodes.find((n) => n.id === id)
  if (!node) return
  if (action.name) node.name = action.name
  if (action.type === 'update_query') schemaStore.updateQuerySql(id, action.sql ?? '')
  else if (action.type === 'update_markdown') { if (action.content) schemaStore.updateMarkdownContent(id, action.content) }
  else {
    schemaStore.updateChartConfig(id, chartPatch(action))
    // The card keeps its last result until told to run the new SQL.
    if (action.sql || action.connection) markStale([id])
  }
}

/** An agent's change to a named view, made on the canvas it belongs to. */
function applyViewAction(action: main.CanvasAction) {
  const rows = (action.rows ?? []).map((r) => r ?? [])
  const ids = new Set([...rows.flat(), ...(action.follows ? [action.follows] : [])])
  const score = (c: (typeof schemaStore.canvases)[number]) =>
    action.type === 'remove_view'
      ? Number(!!c.views?.some((v) => v.name === action.name))
      : c.nodes.filter((n) => ids.has(n.id)).length
  const home = action.canvasId
    ? schemaStore.canvases.find((c) => c.id === action.canvasId)
    : [...schemaStore.canvases].sort((a, b) => score(b) - score(a))[0]
  if (!home || (!action.canvasId && !score(home))) return
  if (home.id !== schemaStore.activeCanvasId) onTabSwitch(home.id)
  const existing = schemaStore.views.find((v) => v.name === action.name)
  if (action.type === 'remove_view') {
    if (existing) schemaStore.removeView(existing.id)
    return
  }
  const cards = rows.flat()
  const beside = rows.flatMap((r) => r.slice(1))
  const widths = Object.fromEntries(rows.filter((r) => r.length > 1).flatMap((r) => r.map((id) => [id, Math.floor(12 / r.length)])))
  const kind = action.dashboard ? 'dashboard' as const : undefined
  // A view that changes kind is made again.
  if (existing && existing.kind !== kind) schemaStore.removeView(existing.id)
  let id = existing && existing.kind === kind ? existing.id : ''
  if (id) {
    schemaStore.setViewFollows(id, undefined)
    if (!action.follows) schemaStore.setViewLayout(id, { cards, beside, widths })
  } else id = schemaStore.createView(action.name, cards, undefined, { kind, beside, widths })
  if (action.follows) schemaStore.setViewFollows(id, action.follows)
  setActiveCanvasView(id)
}

function handleCanvasAction(action: main.CanvasAction) {
  // ── Canvas tab lifecycle ────────────────────────────────────────────────────
  if (action.type === 'add_canvas') {
    schemaStore.addCanvas({ id: action.canvasId || undefined, name: action.name || undefined })
    return
  }
  if (action.type === 'remove_canvas') {
    if (action.canvasId) schemaStore.removeCanvas(action.canvasId)
    return
  }
  if (action.type === 'rename_canvas') {
    if (action.canvasId && action.name) schemaStore.renameCanvas(action.canvasId, action.name)
    return
  }
  if (action.type === 'switch_canvas') {
    if (action.canvasId) onTabSwitch(action.canvasId)
    return
  }

  // ── Canvas-wide operations ──────────────────────────────────────────────────
  if (action.type === 'clear') {
    if (action.canvasId) {
      const tab = schemaStore.canvases.find(c => c.id === action.canvasId)
      if (tab) schemaStore.addNodeToCanvas(tab.id, () => schemaStore.removeNodes(tab.nodes.map((n) => n.id)))
    } else {
      schemaStore.clear()
      aiPlacementIndex = 0; aiOriginX = null; aiOriginY = null
    }
    return
  }
  if (action.type === 'run_all') {
    if (action.canvasId && action.canvasId !== schemaStore.activeCanvasId) {
      if (!schemaStore.canvases.some((c) => c.id === action.canvasId)) return
      onTabSwitch(action.canvasId)
    }
    nextTick(runAllNodes)
    return
  }
  if (action.type === 'fit_view') {
    if (action.name === 'reset') {
      canvasRef.value?.resetZoom()
    } else {
      setTimeout(() => canvasRef.value?.fitView(), 60)
    }
    return
  }

  // ── Node mutation (no canvas targeting needed — nodes are referenced by id) ─
  if (action.type === 'resize_node') {
    if (action.nodeId && action.width && action.height)
      schemaStore.updateNodeSize(action.nodeId, action.width, action.height)
    return
  }
  if (action.type === 'move_node') {
    if (action.nodeId != null && action.x != null && action.y != null)
      schemaStore.updatePositions(new Map([[action.nodeId, { x: action.x, y: action.y }]]))
    return
  }
  if (action.type === 'rename_column') {
    // The column is already renamed in DuckDB; bring the cards up to date.
    if (action.targetTable && action.column && action.newName) {
      useColumnOps().applyColumnRename(action.targetTable, action.column, action.newName).catch(console.warn)
    }
    return
  }
  if (action.type === 'set_column_type') {
    if (action.targetTable && action.column && action.newType) {
      useColumnOps().applyColumnType(action.targetTable, action.column, action.newType, action.expr ?? '').catch(console.warn)
    }
    return
  }
  if (action.type === 'add_explore_tab') {
    const rows = action.rows ?? []
    // Explore shows the active canvas's cards, so go to the one holding these.
    const ids = new Set(rows.flat())
    const shown = (c: { nodes: { id: string }[] }) => c.nodes.filter((n) => ids.has(n.id)).length
    const home = [...schemaStore.canvases].sort((a, b) => shown(b) - shown(a))[0]
    if (home && shown(home) && home.id !== schemaStore.activeCanvasId) onTabSwitch(home.id)
    openExplore()
    explore.addCardTab(action.name, rows.map((r) => r ?? []), action.dashboard)
    return
  }
  if (action.type === 'add_view' || action.type === 'remove_view') {
    applyViewAction(action)
    return
  }
  if (action.type === 'focus_node') {
    if (action.nodeId) {
      const node = action.nodeId
      setTimeout(() => canvasRef.value?.focusNode(node), 60)
    }
    return
  }
  // Edits go to whichever canvas holds the card.
  if (['update_query', 'update_chart', 'update_markdown', 'remove_node', 'set_color'].includes(action.type)) {
    const id = action.nodeId
    if (id) schemaStore.onNodeCanvas(id, () => applyNodeEdit(id, action))
    return
  }

  // ── Node creation — route to target canvas if specified ────────────────────
  const pos = action.hasPosition ? { x: action.x ?? 0, y: action.y ?? 0 } : nextAIPosition()
  const id = action.nodeId ?? `ai_${Date.now()}`
  if (!action.hasPosition) aiPlacedIds.push(id)
  const targetCanvasId = (action as any).canvasId as string | undefined

  const withTarget = (fn: () => void) => {
    if (targetCanvasId) schemaStore.addNodeToCanvas(targetCanvasId, fn)
    else fn()
  }

  if (action.type === 'query') {
    withTarget(() => schemaStore.addQueryNode({ id, name: action.name, sql: action.sql ?? '', connection: action.connection ?? undefined, asTable: action.asTable || undefined, isView: action.isView || undefined, ...pos }))
  } else if (action.type === 'chart') {
    withTarget(() => schemaStore.addChartNode({
      id, name: action.name, ...pos,
      sql: action.sql ?? '',
      connection: action.connection ?? undefined,
      sourceId: action.sourceId ?? null,
      chartType: (action.chartType as any) || 'barY',
      xColumn: action.xColumn ?? '',
      yColumn: action.yColumn ?? '',
      colorColumn: action.colorColumn || undefined,
      labelColumn: action.labelColumn || undefined,
      mermaidCode: action.mermaidCode || undefined,
      matrixColumns: action.matrixColumns?.length ? action.matrixColumns : undefined,
      chartLabel: action.chartLabel || undefined,
      trueText: action.trueText || undefined,
      falseText: action.falseText || undefined,
      trueColor: action.trueColor || undefined,
      falseColor: action.falseColor || undefined,
      conditions: action.conditions?.length ? action.conditions : undefined,
      tableColumnConfigs: (action.tableColumnConfigs ?? undefined) as ChartNode['tableColumnConfigs'],
    }))
  } else if (action.type === 'markdown') {
    withTarget(() => schemaStore.addMarkdownNode({ id, name: action.name, ...pos, content: action.content ?? '' }))
  } else if (action.type === 'table') {
    const cols = (action.columns ?? []).map((c) => ({ name: c.name, type: c.type }))
    withTarget(() => {
      schemaStore.addTable({ id, name: action.name, ...pos, columns: cols })
      if (action.rowCount) schemaStore.setRowCount(id, action.rowCount)
    })
  } else if (action.type === 'data') {
    const cols = (action.columns ?? []).map((c) => ({ name: c.name, type: c.type }))
    withTarget(() => schemaStore.addDataNode({
      id,
      name: action.name,
      ...pos,
      columns: cols,
      rowCount: Number(action.rowCount ?? 0),
      sourceId: action.sourceId || undefined,
      sourceSql: action.sql || undefined,
    }))
  } else if (action.type === 'section') {
    withTarget(() => schemaStore.addSection({
      id,
      name: action.name,
      ...pos,
      w: action.width || 400,
      h: action.height || 300,
    }))
  } else if (action.type === 'ingest') {
    withTarget(() => schemaStore.addIngestNode({
      id,
      name: action.name,
      ...pos,
      color: '#6366f1',
      mode: (action.mode as 'generator' | 'ingestion') || 'generator',
      sql: action.sql ?? '',
      url: action.url ?? '',
      targetTable: action.targetTable ?? '',
      conflictMode: (action.conflictMode as 'append' | 'replace') || 'append',
      interval: Number(action.interval ?? 0),
    }))
  } else if (action.type === 'test') {
    withTarget(() => schemaStore.addTestNode({
      id,
      name: action.name,
      ...pos,
      sql: action.sql ?? '',
      connection: action.connection ?? undefined,
      assertionMode: 'no_rows',
      interval: Number(action.interval ?? 0),
      history: [],
    }))
  } else if (action.type === 'exercise') {
    withTarget(() => schemaStore.addExerciseNode({
      id,
      name: action.name,
      ...pos,
      color: '#f59e0b',
      sql: action.sql ?? '',
      prompt: action.content ?? '',
      checks: Array.isArray(action.checks) ? action.checks as ExerciseCheck[] : [],
      revealHintsAfter: action.revealHintsAfter ?? 0,
      successText: action.successText ?? '',
      nextId: action.nextId || undefined,
    }))
  }
  if (!batchLoading && !targetCanvasId) autoSize.fitNewNode(id)
  if (!action.hasPosition) setTimeout(() => canvasRef.value?.fitView(), 120)
}

async function onImportCreated(_tableName: string) {
  await queryPanelRef.value?.refreshStats()
  setTimeout(() => canvasRef.value?.fitView(), 120)
}

// ── Auto-size ──────────────────────────────────────────────────────────────────
const autoSize = useAutoSize()
let batchLoading = false

/**
 * Create many nodes at once (samples, learn tracks), then lay them out with
 * fitted sizes. With a section layout style, nodes are grouped into sections
 * and re-arranged as their sizes settle (results, rendered notes).
 */
function applyBatch(create: () => void, layout?: SampleLayoutStyle) {
  batchLoading = true
  try { create() } finally { batchLoading = false }
  const ids = schemaStore.nodes.map((n) => n.id)
  autoSize.settleBatch(ids, layout ? () => applySampleLayout(ids, layout) : undefined)
}

function applySampleLayout(ids: string[], style: SampleLayoutStyle) {
  const idSet = new Set(ids)
  const members = schemaStore.nodes.filter((n) => idSet.has(n.id) && n.kind !== 'section')
  const { positions, sections } = layoutSample(members, style)
  schemaStore.updatePositions(positions)
  for (const sec of sections) {
    const id = `sample_sec_${sec.key.replace(/[^\w]/g, '_')}`
    if (!schemaStore.nodes.some((n) => n.id === id)) {
      schemaStore.addSection({ id, name: sec.name, x: sec.x, y: sec.y, w: sec.w, h: sec.h })
    } else {
      schemaStore.updatePositions(new Map([[id, { x: sec.x, y: sec.y }]]))
      schemaStore.updateNodeSize(id, sec.w, sec.h)
    }
  }
}

// ── Sample datasets ───────────────────────────────────────────────────────────
// A sample or learning track replaces every canvas and starts undo over, so it
// asks first when there's something to lose.
const replacing = ref<(() => void) | null>(null)

function replaceCanvases(load: () => void) {
  showDatasetPicker.value = false
  // The web sandbox's own welcome note isn't work.
  const inUse = schemaStore.canvases.some((c) => c.nodes.some((n) => n.id !== 'web_quickstart'))
  if (inUse) replacing.value = load
  else load()
}

function confirmReplace() {
  const load = replacing.value
  replacing.value = null
  load?.()
}

async function loadDataset(id: string) {
  showDatasetPicker.value = false
  try {
    let actions: main.CanvasAction[]
    if (IS_DESKTOP) {
      const { LoadSampleDataset } = await import('../bindings/sql.garden/app')
      actions = (await LoadSampleDataset(id)) ?? []
    } else {
      const { loadWebDataset } = await import('./lib/webSampleData')
      actions = await loadWebDataset(id)
    }
    schemaStore.clear()
    aiPlacementIndex = 0; aiOriginX = null; aiOriginY = null
    applyBatch(() => { for (const action of actions) handleCanvasAction(action) }, SAMPLE_LAYOUTS[id])
    setTimeout(() => canvasRef.value?.fitView(), 200)
  } catch (e) {
    console.error('loadDataset failed', e)
    loadError.value = `Failed to load dataset: ${e instanceof Error ? e.message : String(e)}`
    setTimeout(() => { loadError.value = null }, 6000)
  }
}

async function loadLearnTrack(id: string) {
  showDatasetPicker.value = false
  try {
    let actions: unknown[]
    if (IS_DESKTOP) {
      const { LoadLearnTrack } = await import('../bindings/sql.garden/app')
      actions = (await LoadLearnTrack(id)) ?? []
    } else {
      const { getWebLearnTrackSQL, getWebLearnTrackActions } = await import('./lib/learnTracksWeb')
      for (const sql of getWebLearnTrackSQL(id)) {
        await exec(sql)
      }
      actions = getWebLearnTrackActions(id)
    }
    schemaStore.clear()
    aiPlacementIndex = 0; aiOriginX = null; aiOriginY = null
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    applyBatch(() => { for (const action of actions) handleCanvasAction(action as any) })
    setTimeout(() => canvasRef.value?.fitView(), 200)
  } catch (e) {
    console.error('loadLearnTrack failed', e)
    loadError.value = `Failed to load learning track: ${e instanceof Error ? e.message : String(e)}`
    setTimeout(() => { loadError.value = null }, 6000)
  }
}

// ── MCP canvas-action stream ──────────────────────────────────────────────────
let mcpStream: EventSource | null = null
// Unsubscribe functions for Wails runtime event listeners (desktop only).
const wailsUnsubs: Array<() => void> = []

function connectMCPStream(windowName: string) {
  // Naming the window means this window only gets MCP changes for its own workspace.
  mcpStream = new EventSource(`http://localhost:37421/canvas-stream?window=${encodeURIComponent(windowName)}`)
  mcpStream.addEventListener('canvas-action', (e) => {
    try { handleCanvasAction(JSON.parse(e.data)) } catch { /* ignore malformed */ }
  })
  // Reset placement index each time the stream (re-)connects so the grid
  // starts fresh relative to the current canvas state.
  mcpStream.addEventListener('open', () => { aiPlacementIndex = 0; aiOriginX = null; aiOriginY = null })
}

async function onToolbarDblClick(e: MouseEvent) {
  if (!IS_DESKTOP) return
  if ((e.target as HTMLElement).closest('button, a, input, select')) return
  const { Window } = await import('@wailsio/runtime')
  Window.ToggleMaximise()
}

// ── Multi-node alignment ───────────────────────────────────────────────────────
type AlignOp = 'left' | 'centerH' | 'right' | 'top' | 'middleV' | 'bottom' | 'distH' | 'distV'

function getAlignBounds() {
  return [...selectedIds.value].map((id) => {
    const n = schemaStore.nodes.find((n) => n.id === id)
    if (!n) return null
    const w = ('w' in n ? n.w : undefined) ?? 280
    const h = ('h' in n ? n.h : undefined) ?? 120
    return { id, x: n.x, y: n.y, w, h }
  }).filter(Boolean) as Array<{ id: string; x: number; y: number; w: number; h: number }>
}

function autoMosaic() {
  const canvas = canvasRef.value
  if (!canvas) return
  const target = selectedIds.value.size > 0
    ? schemaStore.nodes.filter((n) => selectedIds.value.has(n.id))
    : schemaStore.nodes
  if (target.length < 2) return
  const vp = canvas.getViewportRect()
  const aspect = vp.w / Math.max(1, vp.h)
  const { positions } = computeMosaicLayout(target, aspect)
  schemaStore.snapshot()
  schemaStore.updatePositions(positions)
  setTimeout(() => canvas.fitView(), 50)
}

// Shared mosaic engine — returns (positions, contentW, contentH) without committing anything.
function computeMosaicLayout(
  nodeList: typeof schemaStore.nodes,
  aspect: number,
): { positions: Map<string, { x: number; y: number }>; contentW: number; contentH: number } {
  const bounds = nodeList.map((n) => {
    const el = document.querySelector(`[data-node-id="${n.id}"]`) as HTMLElement | null
    const w = el ? el.offsetWidth : (('w' in n ? n.w : undefined) ?? 280)
    const h = el ? el.offsetHeight : (('h' in n ? n.h : undefined) ?? 120)
    return { node: n, w, h }
  })
  const totalArea = bounds.reduce((s, b) => s + b.w * b.h, 0)
  const targetW = Math.sqrt(totalArea * aspect) * 1.25
  const sorted = [...bounds].sort((a, b) => b.w * b.h - a.w * a.h)
  const GAP = 24
  const positions = new Map<string, { x: number; y: number }>()
  let rowX = 0, rowY = 0, rowMaxH = 0
  for (const b of sorted) {
    if (rowX > 0 && rowX + b.w > targetW) { rowY += rowMaxH + GAP; rowX = 0; rowMaxH = 0 }
    positions.set(b.node.id, { x: rowX, y: rowY })
    rowX += b.w + GAP
    rowMaxH = Math.max(rowMaxH, b.h)
  }
  // Content bounding box of the layout result
  let contentW = 0, contentH = 0
  for (const b of sorted) {
    const p = positions.get(b.node.id)!
    contentW = Math.max(contentW, p.x + b.w)
    contentH = Math.max(contentH, p.y + b.h)
  }
  return { positions, contentW, contentH }
}

function groupSelection(ids: Iterable<string> = selectedIds.value) {
  const id = schemaStore.group(ids)
  if (id) selectedIds.value = new Set([id])
}

function fitSectionContents(sectionId: string) {
  const section = schemaStore.nodes.find((n) => n.id === sectionId)
  if (!section || section.kind !== 'section') return

  // Everything in it, inner sections included, so none is left outside.
  const within = new Set(descendants(sectionMembership(schemaStore.nodes), sectionId))
  const inside = schemaStore.nodes.filter((n) => within.has(n.id))
  if (!inside.length) return

  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity
  for (const n of inside) {
    const el = document.querySelector(`[data-node-id="${n.id}"]`) as HTMLElement | null
    const nw = el ? el.offsetWidth : (('w' in n ? n.w : undefined) ?? 280)
    const nh = el ? el.offsetHeight : (('h' in n ? n.h : undefined) ?? 120)
    minX = Math.min(minX, n.x); minY = Math.min(minY, n.y)
    maxX = Math.max(maxX, n.x + nw); maxY = Math.max(maxY, n.y + nh)
  }

  const PAD = 20, TOP_PAD = 52
  schemaStore.snapshot()
  schemaStore.updatePositions(new Map([[sectionId, { x: minX - PAD, y: minY - TOP_PAD }]]))
  schemaStore.updateNodeSize(sectionId, maxX - minX + PAD * 2, maxY - minY + TOP_PAD + PAD)
}

function mosaicSectionContents(sectionId: string) {
  const canvas = canvasRef.value
  if (!canvas) return
  const section = schemaStore.nodes.find((n) => n.id === sectionId)
  if (!section || section.kind !== 'section') return

  // Find nodes whose center falls inside the section bounds
  const inside = schemaStore.nodes.filter((n) => {
    if (n.kind === 'section' || n.id === sectionId) return false
    const el = document.querySelector(`[data-node-id="${n.id}"]`) as HTMLElement | null
    const nw = el ? el.offsetWidth : (('w' in n ? n.w : undefined) ?? 280)
    const nh = el ? el.offsetHeight : (('h' in n ? n.h : undefined) ?? 120)
    const cx = n.x + nw / 2
    const cy = n.y + nh / 2
    return cx >= section.x && cx <= section.x + section.w && cy >= section.y && cy <= section.y + section.h
  })
  if (!inside.length) return

  const vp = canvas.getViewportRect()
  const aspect = vp.w / Math.max(1, vp.h)
  const { positions: relPos, contentW, contentH } = computeMosaicLayout(inside, aspect)

  const PAD = 20         // horizontal + bottom padding
  const TOP_PAD = 52    // clears label bar (8px offset + 22px height + 22px breathing room)
  const positions = new Map<string, { x: number; y: number }>()
  for (const [id, pos] of relPos) {
    positions.set(id, { x: section.x + PAD + pos.x, y: section.y + TOP_PAD + pos.y })
  }

  // Resize section to fit
  const newW = Math.max(section.w, contentW + PAD * 2)
  const newH = Math.max(section.h, contentH + TOP_PAD + PAD)

  schemaStore.snapshot()
  schemaStore.updatePositions(positions)
  schemaStore.updateNodeSize(sectionId, newW, newH)
}

function alignNodes(op: AlignOp) {
  const bounds = getAlignBounds()
  if (bounds.length < 2) return
  schemaStore.snapshot()
  const positions = new Map<string, { x: number; y: number }>()

  if (op === 'left') {
    const anchor = Math.min(...bounds.map((b) => b.x))
    bounds.forEach((b) => positions.set(b.id, { x: anchor, y: b.y }))
  } else if (op === 'centerH') {
    const anchor = (Math.min(...bounds.map((b) => b.x)) + Math.max(...bounds.map((b) => b.x + b.w))) / 2
    bounds.forEach((b) => positions.set(b.id, { x: anchor - b.w / 2, y: b.y }))
  } else if (op === 'right') {
    const anchor = Math.max(...bounds.map((b) => b.x + b.w))
    bounds.forEach((b) => positions.set(b.id, { x: anchor - b.w, y: b.y }))
  } else if (op === 'top') {
    const anchor = Math.min(...bounds.map((b) => b.y))
    bounds.forEach((b) => positions.set(b.id, { x: b.x, y: anchor }))
  } else if (op === 'middleV') {
    const anchor = (Math.min(...bounds.map((b) => b.y)) + Math.max(...bounds.map((b) => b.y + b.h))) / 2
    bounds.forEach((b) => positions.set(b.id, { x: b.x, y: anchor - b.h / 2 }))
  } else if (op === 'bottom') {
    const anchor = Math.max(...bounds.map((b) => b.y + b.h))
    bounds.forEach((b) => positions.set(b.id, { x: b.x, y: anchor - b.h }))
  } else if (op === 'distH') {
    const sorted = [...bounds].sort((a, b) => a.x - b.x)
    const totalW = sorted.reduce((s, b) => s + b.w, 0)
    const span = sorted.at(-1)!.x + sorted.at(-1)!.w - sorted[0].x
    const gap = (span - totalW) / (sorted.length - 1)
    let cur = sorted[0].x
    sorted.forEach((b) => { positions.set(b.id, { x: cur, y: b.y }); cur += b.w + gap })
  } else if (op === 'distV') {
    const sorted = [...bounds].sort((a, b) => a.y - b.y)
    const totalH = sorted.reduce((s, b) => s + b.h, 0)
    const span = sorted.at(-1)!.y + sorted.at(-1)!.h - sorted[0].y
    const gap = (span - totalH) / (sorted.length - 1)
    let cur = sorted[0].y
    sorted.forEach((b) => { positions.set(b.id, { x: b.x, y: cur }); cur += b.h + gap })
  }

  schemaStore.updatePositions(positions)
}

// ── Commands ──────────────────────────────────────────────────────────────────
// Every menu item in lib/menus.json with an id runs one of these. The desktop
// menu bar sends menu:<id>, the web sandbox's menu bar calls them directly,
// and onGlobalKey runs them for their shortcuts.

/** The focused text field or code editor, if any. */
function editableFocus(): HTMLElement | null {
  const el = document.activeElement as HTMLElement | null
  if (!el) return null
  const editable = el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable || el.closest('.cm-editor') !== null
  return editable ? el : null
}

function duplicateSelection() {
  const ids = [...selectedIds.value]
  const newIds = ids.map((id) => schemaStore.duplicateNode(id)).filter(Boolean) as string[]
  if (newIds.length) {
    selectedIds.value = new Set(newIds)
    if (newIds.length === 1) canvasRef.value?.focusNode(newIds[0])
  }
}

const ready = (fn: () => void) => () => { if (isReady.value) fn() }

const commands: Record<string, () => void> = {
  'settings':        () => { showSettings.value = true },
  'new-tab':         () => onTabAdd(),
  'import':          ready(() => { showImport.value = true }),
  'samples':         ready(() => { showDatasetPicker.value = true }),
  'export-report':   ready(() => { exportReport() }),
  'export-markdown': () => { exportCanvasMarkdown() },
  // In a text field the menu's Undo/Redo act on the text; on the canvas, on the canvas.
  'undo':            () => { if (editableFocus()) document.execCommand('undo'); else stepHistory('undo') },
  'redo':            () => { if (editableFocus()) document.execCommand('redo'); else stepHistory('redo') },
  'duplicate':       () => { if (!editableFocus()) duplicateSelection() },
  'delete':          () => { if (editableFocus()) document.execCommand('delete'); else deletion.request(selectedIds.value) },
  'group':           () => { if (!editableFocus()) groupSelection() },
  'ungroup':         () => { if (!editableFocus()) schemaStore.ungroup(selectedIds.value) },
  'find-node':       () => { closeContextMenu(); showPalette.value = !showPalette.value },
  'add-query':       ready(addQueryNode),
  'add-chart':       ready(addChartNode),
  'add-note':        () => addMarkdownNode(),
  'add-section':     () => addSection(),
  'add-test':        ready(addTestNode),
  'add-ingest':      ready(addIngestNode),
  'add-exercise':    ready(addExerciseNode),
  'run-all':         () => runAllNodes(),
  'document-view':   () => toggleDocumentView(),
  'fit-view':        () => canvasRef.value?.fitView(),
  'mosaic':          () => autoMosaic(),
  'zoom-in':         () => canvasRef.value?.zoomIn(),
  'zoom-out':        () => canvasRef.value?.zoomOut(),
  'zoom-reset':      () => canvasRef.value?.resetZoom(),
  'toggle-layers':   () => { showSidebar.value = !showSidebar.value },
  'toggle-query':    () => { showQuery.value = !showQuery.value },
  'toggle-exercises': () => { showAssertions.value = !showAssertions.value },
  'practice':        () => { openPractice() },
  'toggle-tests':    () => { showTests.value = !showTests.value },
  'shortcuts':       () => { showHelp.value = !showHelp.value },
  'mcp-setup':       () => { showHelp.value = false; settingsInitialTab.value = 'mcp'; showSettings.value = true },
}
// Links (Documentation, Report an Issue) open in the browser.
for (const item of menuCommands()) {
  if (item.url && !commands[item.id!]) commands[item.id!] = () => openExternal(item.url!)
}

/** Run a menu command by id; the web menu bar calls this. */
function runCommand(id: string) {
  if (hiddenCanvasCommand(id)) return
  if (id === 'new-tab' || id === 'samples') exploreOpen.value = practiceOpen.value = false
  commands[id]?.()
}

// Cut, Copy, Paste and Select All for the in-window menu bar; on macOS the
// system's own menu items do this.
Object.assign(commands, {
  'cut':        () => { document.execCommand('cut') },
  'copy':       () => { if (editableFocus() || window.getSelection()?.toString()) document.execCommand('copy'); else copySelectedToClipboard() },
  'paste':      () => { pasteFromMenu() },
  'select-all': () => { if (editableFocus()) document.execCommand('selectAll') },
})

async function pasteFromMenu() {
  if (!editableFocus()) return pasteFromClipboard()
  const text = await navigator.clipboard.readText().catch(() => '')
  if (text) document.execCommand('insertText', false, text)
}

// Workspace items of the in-window menu (desktop only).
const recentWorkspaces = ref<{ path: string; name: string; exists: boolean }[]>([])
const disabledMenuItems = computed(() => (workspace.value && workspace.value.kind !== 'app' ? [] : ['workspace-close']))
let openRecentWorkspace = (_path: string) => {}
let onMenuOpening = (_title: string) => {}

// Looked up on each key press: the desktop app adds commands after it loads.
const accelItem = (e: KeyboardEvent) => menuCommands().find((i) => i.accel && commands[i.id!] && matchesAccel(e, i.accel))
const SINGLE_KEYS = singleKeyCommands()

function onGlobalKey(e: KeyboardEvent) {
  // The chart preview window handles its own keys.
  if (previewChartId.value) return
  // A dialog has the keyboard.
  if (deletion.pending.value || replacing.value) return
  // Cmd+K opens the search palette from anywhere — check before the input guard
  if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
    e.preventDefault()
    runCommand('find-node')
    return
  }

  // ⌘1–⌘9: switch tabs — works even from code editors
  if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key >= '1' && e.key <= '9') {
    const idx = parseInt(e.key) - 1
    const tabTarget = schemaStore.canvases[idx]
    if (tabTarget && (tabTarget.id !== schemaStore.activeCanvasId || exploring.value)) {
      e.preventDefault()
      onTabSwitch(tabTarget.id)
    }
    return
  }

  // Never intercept when focus is in a text field or code editor. On the
  // desktop the menu bar still gets the key, and its commands check focus.
  const target = e.target as HTMLElement
  const tag = target.tagName
  const inInput = tag === 'INPUT' || tag === 'TEXTAREA' || target.isContentEditable
    || target.closest('.cm-editor') !== null
  if (inInput) {
    // With no system menu bar, the app's shortcuts have to work from a field
    // too. Keys the editor used, and its own undo and redo, stay with it.
    if (IS_DESKTOP && IN_WINDOW_MENU && !e.defaultPrevented && (e.metaKey || e.ctrlKey)) {
      const item = accelItem(e)
      if (item && !['undo', 'redo', 'duplicate'].includes(item.id!)) { e.preventDefault(); runCommand(item.id!) }
    }
    return
  }

  if (canvasHidden.value) {
    // No canvas keys here; the app's shortcuts still work.
    const item = (e.metaKey || e.ctrlKey) ? accelItem(e) : undefined
    if (item) { e.preventDefault(); runCommand(item.id!) }
    return
  }

  if (e.metaKey || e.ctrlKey) {
    // Copy and paste are the platform's own menu items; on the canvas they copy nodes.
    if (e.key === 'c' && selectedIds.value.size > 0 && !window.getSelection()?.toString()) { e.preventDefault(); copySelectedToClipboard(); return }
    if (e.key === 'v') { e.preventDefault(); pasteFromClipboard(); return }
    if (e.key === 'y') { e.preventDefault(); stepHistory('redo'); return }
    // Handling the key here (preventDefault) keeps the menu from running it again.
    const item = accelItem(e)
    if (item) { e.preventDefault(); runCommand(item.id!) }
    return
  }
  if (e.altKey) return

  // The canvas handles these itself; Document view has no canvas.
  if (inDocumentView.value) {
    if (e.key === 'Escape') { selectedIds.value = new Set(); return }
    if ((e.key === 'Delete' || e.key === 'Backspace') && selectedIds.value.size) {
      e.preventDefault()
      deletion.request(selectedIds.value)
      return
    }
  }

  const id = SINGLE_KEYS.get(e.key.toLowerCase())
  if (id && commands[id]) { e.preventDefault(); runCommand(id) }
}

// Navigate to a specific exercise node when the student clicks "Next Lesson" in AssertionCard
watch(navigateRequest, (req) => {
  if (!req) return
  nextTick(() => canvasRef.value?.focusNode(req.id))
})

let stopAutoSize: (() => void) | null = null
let cancelTemplateFit: (() => void) | null = null
onMounted(async () => {
  stopAutoSize = installAutoSize()
  let wsReady: Promise<void> = Promise.resolve()
  if (IS_DESKTOP) {
    const { Events, Window } = await import('@wailsio/runtime')
    // Wails sends events to every window. Events meant for one window carry its
    // name as the sender; ignore those addressed to another window.
    const myWindow = await Window.Name()
    const onEvent = (name: string, cb: (e: { data: unknown }) => void) => {
      wailsUnsubs.push(Events.On(name, (e) => { if (!e.sender || e.sender === myWindow) cb(e) }))
    }
    const EventsOn = (name: string, cb: () => void) => onEvent(name, () => cb())
    onEvent('files-dropped', (e) => {
      const { paths, x, y } = e.data as { paths: string[] | null; x: number; y: number }
      handleFileDrop(x, y, paths ?? [])
    })
    connectMCPStream(myWindow)
    // Workspace folders
    const ws = await import('../bindings/sql.garden/app')
    commands['workspace-open'] = () => { switchWorkspace(() => ws.OpenWorkspaceFolder()) }
    commands['workspace-open-git'] = () => { showCloneModal.value = true }
    commands['workspace-sync'] = () => { openSync() }
    commands['workspace-save-as'] = () => { saveAsWorkspace() }
    commands['workspace-close'] = () => { switchWorkspace(() => ws.CloseWorkspaceFolder()) }
    commands['export-template'] = () => { showExportTemplate.value = true }
    openRecentWorkspace = (path) => { if (path) switchWorkspace(() => ws.OpenWorkspacePath(path)) }
    if (IN_WINDOW_MENU) {
      // Items the system menu bar would run in Go.
      for (const id of ['new-window', 'workspace-open-new-window', 'template-open']) {
        commands[id] = () => { ws.RunMenuItem(id) }
      }
      onMenuOpening = async (title) => {
        if (title === 'File') recentWorkspaces.value = (await ws.ListRecentWorkspaces()) ?? []
      }
    }
    // Native menu → frontend bridge: each item sends menu:<id>.
    for (const id of Object.keys(commands)) EventsOn(`menu:${id}`, () => runCommand(id))
    // Settings or connections changed outside the app (sqlgarden config/connection).
    EventsOn('app-state-changed', () => {
      reloadTheme()
      useAiStore().loadSettings()
      sidebarRef.value?.syncConnections()
      sidebarRef.value?.refreshWorkspaceConnections()
    })
    // Deep links are buffered in Go (they can arrive before this listener
    // exists on cold launch); the event is only a signal to collect them.
    const takeDeepLink = async () => {
      const { TakePendingDeepLink } = await import('../bindings/sql.garden/app')
      const packURL = await TakePendingDeepLink()
      if (packURL) pendingPackUrl.value = packURL
    }
    EventsOn('deep-link:import', () => { takeDeepLink() })
    onEvent('menu:workspace-open-recent', (e) => openRecentWorkspace(e.data as string))
    onEvent('workspace:review', () => { takeWorkspaceReview() })
    onEvent('workspace:changed-on-disk', (e) => { changedOnDisk.value = String(e.data ?? '') })
    onEvent('workspace:files-changed', (e) => { onFilesChanged((e.data as { files?: string[] })?.files ?? []) })
    wsReady = refreshWorkspace().catch(console.warn)
    takeDeepLink()
  }
  // Web sandbox: check for ?import=<url> query param (deep-link equivalent for browser)
  if (!IS_DESKTOP) {
    const importParam = new URLSearchParams(window.location.search).get('import')
    if (importParam) pendingPackUrl.value = importParam
  }
  if (!IS_DESKTOP) {
    window.addEventListener('dragover', onWebDragOver, true)
    window.addEventListener('drop', onWebDrop, true)
  }
  window.addEventListener('keydown', onGlobalKey)
  // Startup update check — quiet, non-blocking
  if (IS_DESKTOP) {
    updater.onInstall(saveAndStopAutoSave, startAutoSave)
    updater.check().then(info => { if (info?.hasUpdate) updateBanner.value = true })
  }
  await loadTheme()
  try {
    await init()
  } catch {
    // initError already set by useDuckDB
    return
  }
  // Before anything runs: variable values and view modes are kept per workspace.
  await wsReady
  loadParams(exploreKey.value)
  loadCanvasViews(exploreKey.value)
  let restored = false
  let loadedOk = false
  try {
    restored = await loadAll()
    loadedOk = true
  } catch (e) {
    console.error('[sql.garden] Failed to load saved canvas:', e)
    loadError.value = `Failed to load canvas: ${e instanceof Error ? e.message : String(e)}`
  }
  if (loadedOk && !restored) {
    if (IS_DESKTOP) {
      showDatasetPicker.value = true
    } else {
      // Web: seed the canvas with the Quickstart guide so new users aren't
      // staring at a blank screen. The Samples picker can be opened manually.
      schemaStore.addMarkdownNode({
        id: 'web_quickstart',
        name: 'quickstart',
        x: 60,
        y: 60,
        content: WEB_QUICKSTART,
      })
    }
  }

  // Re-register any QueryNodes that were published as views before the session
  // ended. DuckDB is in-memory so views don't survive a restart.
  const viewNodes = schemaStore.nodes
    .filter((n) => n.kind === 'query')
    .map((n) => n as import('./stores/schema').QueryNode)
    .filter((n) => n.isView && n.sql.trim())
  await Promise.allSettled(
    viewNodes.map((n) =>
      // Async, so a variable without a value fails only its own view.
      (async () => exec(`CREATE OR REPLACE VIEW "${n.name.replace(/"/g, '""')}" AS ${boundSql(n)}`))(),
    ),
  )

  await queryPanelRef.value?.refreshStats().catch((e) => console.warn('[sql.garden] refreshStats failed:', e))
  if (loadedOk) startAutoSave()
  // A layout taken over from this machine is written out at once.
  if (loadedOk && explore.takeAdopted()) flushCanvas().catch(console.warn)
  markAppReady()
  if (loadedOk) {
    canvasReady = true
    takeWorkspaceReview().catch(console.warn)
  }
  // A phone opens zoomed to what's there; a template does the same anywhere.
  if (NARROW || (restored && workspace.value?.kind === 'template')) {
    await nextTick()
    cancelTemplateFit = scheduleTemplateFit(
      () => schemaStore.nodes,
      () => canvasRef.value?.fitView(),
    )
  }
})
onUnmounted(async () => {
  window.removeEventListener('dragover', onWebDragOver, true)
  window.removeEventListener('drop', onWebDrop, true)
  cancelTemplateFit?.()
  cancelTemplateFit = null
  stopAutoSize?.()
  if (IS_DESKTOP) {
    wailsUnsubs.splice(0).forEach((off) => off())
    mcpStream?.close()
  }
  window.removeEventListener('keydown', onGlobalKey)
})
</script>

<template>
  <div class="app-shell">
    <!-- Toolbar -->
    <header class="toolbar" @dblclick="onToolbarDblClick">
      <!-- Windows, Linux and the web sandbox have no system menu bar, so the menus are in the window -->
      <AppMenuBar
        v-if="IN_WINDOW_MENU"
        :desktop="IS_DESKTOP"
        :recents="recentWorkspaces"
        :disabled="disabledMenuItems"
        @command="runCommand"
        @opening="onMenuOpening"
        @open-recent="openRecentWorkspace"
      />
      <!-- macOS traffic-light spacer (TitleBarHiddenInset) -->
      <div v-else class="macos-inset" />

      <div class="toolbar-center">
        <div class="db-status" :class="{ ready: isReady, loading: isLoading, error: !!initError }">
          <span class="status-dot" />
          <span class="status-text">
            {{ initError ? 'DuckDB error' : isLoading ? 'Initializing DuckDB…' : 'DuckDB ready' }}
          </span>
        </div>
        <div
          v-if="workspace && workspace.kind !== 'app'"
          class="workspace-chip"
          :title="`${workspace.kind === 'template' ? 'Template' : 'Workspace folder'}: ${workspace.path}`"
          @contextmenu.prevent="openWorkspaceMenu($event.clientX, $event.clientY)"
        >
          <svg viewBox="0 0 16 16" fill="none"><path d="M2 4.5A1.5 1.5 0 0 1 3.5 3h3l1.5 1.5h4.5A1.5 1.5 0 0 1 14 6v5.5a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 11.5v-7z" stroke="currentColor" stroke-width="1.3"/></svg>
          <span>{{ workspace.name }}</span>
        </div>
      </div>

      <div class="toolbar-right">
        <ViewSwitcher
          v-if="!canvasHidden && !showSidebar"
          class="toolbar-views"
          :views="schemaStore.views"
          :mode="viewMode"
          :shortcut="accelLabel('CmdOrCtrl+Shift+D')"
          @select="setActiveCanvasView"
          @create="createView"
          @rename="renameViewFrom"
          @duplicate="duplicateView"
        />

        <button
          class="toolbar-btn"
          :disabled="!isReady"
          :title="inDocumentView
            ? `Run every read-only query, chart and test in document order (${accelLabel('CmdOrCtrl+Shift+R')})`
            : `Rerun every query, chart and test on this canvas (${accelLabel('CmdOrCtrl+Shift+R')})`"
          @click="runAllNodes"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M4.5 3.2v9.6a.6.6 0 00.9.5l7.6-4.8a.6.6 0 000-1L5.4 2.7a.6.6 0 00-.9.5z" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"/>
          </svg>
          {{ inDocumentView ? 'Run all in order' : 'Run All' }}
        </button>
        <button
          class="toolbar-btn"
          :disabled="!isReady"
          title="Import a file, a URL or from S3 (I)"
          @click="showImport = true"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M8 2v8M5 7l3 3 3-3" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>
            <path d="M3 11v1a1 1 0 001 1h8a1 1 0 001-1v-1" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
          </svg>
          Import
        </button>
        <!-- Web-only hidden file input — ImportModal triggers it via ref -->
        <input
          v-if="!IS_DESKTOP"
          ref="webFileInputRef"
          type="file"
          accept=".csv,.tsv,.txt,.parquet,.json,.jsonl"
          multiple
          style="display:none"
        />

        <button
          class="toolbar-btn"
          :disabled="!isReady || exportingReport"
          title="Export a report of this canvas: notes, results and charts as one HTML page (print it for a PDF)"
          @click="exportReport()"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M8 10V2M5 5l3-3 3 3" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>
            <path d="M3 11v1a1 1 0 001 1h8a1 1 0 001-1v-1" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
          </svg>
          {{ exportingReport ? 'Exporting…' : 'Export' }}
        </button>


        <!-- Alignment tools — shown when 2+ nodes are selected -->
        <template v-if="!inDocumentView && selectedIds.size >= 2">
          <div class="toolbar-divider" />
          <div class="align-group" title="Align selected nodes">
            <button class="align-btn" title="Align left edges"    @click="alignNodes('left')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="2" y1="1" x2="2" y2="13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="3.5" y="2.5" width="7" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="3.5" y="8.5" width="5" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <button class="align-btn" title="Align centers horizontally" @click="alignNodes('centerH')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="7" y1="1" x2="7" y2="13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="2.5" y="2.5" width="9" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="3.5" y="8.5" width="7" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <button class="align-btn" title="Align right edges"   @click="alignNodes('right')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="12" y1="1" x2="12" y2="13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="3.5" y="2.5" width="7" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="5.5" y="8.5" width="5" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <div class="align-sep" />
            <button class="align-btn" title="Align top edges"     @click="alignNodes('top')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="1" y1="2" x2="13" y2="2" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="1.5" y="3.5" width="4" height="8" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="8.5" y="3.5" width="4" height="6" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <button class="align-btn" title="Align middles vertically" @click="alignNodes('middleV')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="1" y1="7" x2="13" y2="7" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="1.5" y="2" width="4" height="10" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="8.5" y="3.5" width="4" height="7" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <button class="align-btn" title="Align bottom edges"  @click="alignNodes('bottom')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="1" y1="12" x2="13" y2="12" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="1.5" y="2.5" width="4" height="8" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="8.5" y="4.5" width="4" height="6" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <div class="align-sep" />
            <button class="align-btn" title="Distribute horizontally" @click="alignNodes('distH')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="1" y1="2" x2="1" y2="12" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <line x1="13" y1="2" x2="13" y2="12" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="3" y="4" width="3" height="6" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="8" y="4" width="3" height="6" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
            <button class="align-btn" title="Distribute vertically" @click="alignNodes('distV')">
              <svg viewBox="0 0 14 14" fill="none">
                <line x1="2" y1="1" x2="12" y2="1" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <line x1="2" y1="13" x2="12" y2="13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                <rect x="4" y="3" width="6" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
                <rect x="4" y="8" width="6" height="3" rx="0.8" fill="currentColor" opacity="0.75"/>
              </svg>
            </button>
          </div>
        </template>

        <template v-if="!inDocumentView">
          <div class="toolbar-divider" />

          <button
            class="toolbar-btn"
            :title="`Fit every node in view (F, ${accelLabel('CmdOrCtrl+Shift+F')})`"
            @click="canvasRef?.fitView()"
          >
            <svg viewBox="0 0 16 16" fill="none">
              <rect x="1" y="1" width="5" height="5" rx="1" stroke="currentColor" stroke-width="1.3"/>
              <rect x="10" y="1" width="5" height="5" rx="1" stroke="currentColor" stroke-width="1.3"/>
              <rect x="1" y="10" width="5" height="5" rx="1" stroke="currentColor" stroke-width="1.3"/>
              <rect x="10" y="10" width="5" height="5" rx="1" stroke="currentColor" stroke-width="1.3"/>
            </svg>
            Fit View
          </button>
        </template>

      </div>
    </header>
    <!-- Update available banner -->
    <div v-if="updateBanner" class="update-banner">
      <template v-if="updater.installing.value">
        <span>{{ updater.status.value }} The app restarts when it's installed.</span>
        <progress class="update-progress" max="100" :value="updater.progress.value ?? undefined" aria-label="Update progress" />
      </template>
      <span v-else-if="updater.installError.value" class="update-banner-error" :title="updater.installError.value">Couldn't update: {{ updater.installError.value }}</span>
      <span v-else>sql.garden {{ updater.info.value?.latestVersion }} is available.</span>
      <button v-if="updater.info.value?.canInstall && !updater.installing.value" class="update-banner-settings" @click="updater.install()">Install and Restart</button>
      <button v-if="!updater.installing.value" class="update-banner-settings" @click="settingsInitialTab = 'updates'; showSettings = true">Details</button>
      <button class="update-banner-close" @click="updateBanner = false">✕</button>
    </div>
    <!-- The canvas just reloaded files changed outside the app -->
    <div v-if="reloadNotice" class="update-banner reload-banner" :title="reloadNotice">
      <span>{{ reloadNotice }}</span>
      <button class="update-banner-close" @click="reloadNotice = ''">✕</button>
    </div>
    <div v-if="workspace?.kind === 'template'" class="update-banner">
      <span><strong>Template by {{ workspace.author }}.</strong> File and network access is off, and changes aren't saved.</span>
      <button class="update-banner-settings" @click="saveAsWorkspace">Save as Workspace Folder…</button>
    </div>
    <!-- Workspace folder changed outside the app: saving is paused until reload -->
    <div v-if="changedOnDisk" class="update-banner disk-banner" :title="changedOnDisk">
      <span>Files in this workspace changed outside sql.garden. Changes made here aren't being saved.</span>
      <button class="update-banner-settings" @click="reloadFromDisk">Reload from folder</button>
    </div>


    <!-- Canvas tabs -->
    <CanvasTabs
      :canvases="schemaStore.canvases"
      :active-id="exploring ? '' : schemaStore.activeCanvasId"
      :explore="showExplore ? exploreTabs : undefined"
      :explore-active="exploring ? exploreTabId : undefined"
      @explore="openExplore"
      @explore-add="explore.addTab()"
      @explore-remove="onExploreRemove"
      @explore-duplicate="onExploreDuplicate"
      @explore-export="exportExploreTab"
      @explore-rename="explore.renameTab"
      @switch="onTabSwitch"
      @add="onTabAdd"
      @remove="onTabRemove"
      @duplicate="onTabDuplicate"
      @rename="schemaStore.renameCanvas"
      @export="exportCanvasTab"
    />

    <ExploreView v-if="exploring" :workspace-key="exploreKey" @add-query="onExploreQuery" @practice="openPractice" @layout-step="onExploreLayout" @add-to-log="onExploreAddToLog" @add-chart="onExploreChart" />

    <!-- Main content -->
    <PracticeView v-if="practicing" :start="practiceStart" @close="practiceOpen = false" />
    <div v-show="!canvasHidden" class="main-area">
      <!-- Left rail: sits below macOS traffic lights, contains Layers toggle -->
      <nav class="left-rail">
        <button
          class="rail-btn"
          :class="{ active: showSidebar }"
          title="Layers (L)"
          @click="showSidebar = !showSidebar"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <rect x="1" y="1" width="5" height="14" rx="1.5" stroke="currentColor" stroke-width="1.3"/>
            <line x1="9" y1="4" x2="14" y2="4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            <line x1="9" y1="8" x2="14" y2="8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            <line x1="9" y1="12" x2="12" y2="12" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
          </svg>
        </button>

        <button
          class="rail-btn"
          :class="{ active: showAssertions }"
          :title="`Exercises (${accelLabel('CmdOrCtrl+Shift+E')})`"
          @click="showAssertions = !showAssertions"
        >
          <!-- Checkmark list icon -->
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M2 4l1.5 1.5L6 3" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
            <path d="M8 4.5h6" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            <path d="M2 8.5l1.5 1.5L6 7.5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
            <path d="M8 9h6" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            <rect x="2" y="11.5" width="3" height="3" rx="0.5" stroke="currentColor" stroke-width="1.2"/>
            <path d="M8 13h6" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
          </svg>
        </button>

        <button
          class="rail-btn"
          :class="{ active: showTests }"
          :title="`Tests (${accelLabel('CmdOrCtrl+Shift+T')})`"
          @click="showTests = !showTests"
        >
          <!-- Shield icon -->
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M8 2L3 4.5v4C3 11.5 5.5 14 8 14.5 10.5 14 13 11.5 13 8.5v-4L8 2z" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"/>
            <path d="M5.5 8.5l2 2 3.5-3.5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
          </svg>
        </button>

        <button
          class="rail-btn"
          :class="{ active: showQuery }"
          title="Query panel (/)"
          @click="showQuery = !showQuery"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <rect x="1.5" y="2.5" width="13" height="11" rx="1.5" stroke="currentColor" stroke-width="1.3"/>
            <line x1="9.5" y1="2.5" x2="9.5" y2="13.5" stroke="currentColor" stroke-width="1.3"/>
            <path d="M4 6l2 2-2 2" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
          </svg>
        </button>

        <!-- Spacer pushes gear to bottom -->
        <div class="rail-spacer" />

        <button
          class="rail-btn"
          :class="{ active: showSettings }"
          :title="`Settings (${accelLabel('CmdOrCtrl+,')})`"
          @click="showSettings = true"
        >
          <svg viewBox="0 0 16 16" fill="none">
            <circle cx="8" cy="8" r="2.2" stroke="currentColor" stroke-width="1.3"/>
            <path d="M8 1v1.5M8 13.5V15M1 8h1.5M13.5 8H15M3.1 3.1l1.1 1.1M11.8 11.8l1.1 1.1M3.1 12.9l1.1-1.1M11.8 4.2l1.1-1.1" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
          </svg>
        </button>
      </nav>

      <Sidebar v-if="showSidebar" ref="sidebarRef" :view="inDocumentView ? 'document' : 'canvas'" :mode="viewMode" :view-shortcut="accelLabel('CmdOrCtrl+Shift+D')" @select-view="setActiveCanvasView" @create-view="createView" @rename-view="renameViewFrom" @duplicate-view="duplicateView" @focus-node="onFocusNode" @create-query="onCreateQueryFromConnection" />
      <ExercisesPanel v-if="showAssertions" @focus-node="onFocusNode" @practice="openPractice" />
      <TestsPanel v-if="showTests" @focus-node="onFocusNode" />
      <Canvas v-if="!inDocumentView" ref="canvasRef" @delete="deletion.request($event)" @mosaic-contents="mosaicSectionContents" @fit-contents="fitSectionContents" />
      <DashboardView v-else-if="activeView?.kind === 'dashboard'" :key="activeView.id" ref="documentViewRef" :view="activeView" :workspace-key="exploreKey" @duplicate="duplicateView" @switch-canvas="setActiveCanvasView('canvas')" />
      <DocumentView v-else ref="documentViewRef" @duplicate="duplicateView" @switch-canvas="setActiveCanvasView('canvas')" @practice="openPractice" />
      <QueryPanel v-if="showQuery" ref="queryPanelRef" @close="showQuery = false" @create="onPanelCreate" />

      <!-- Help button + panel -->
      <button
        class="help-btn"
        :class="{ active: showHelp }"
        title="Help & keyboard shortcuts (?)"
        @click="showHelp = !showHelp"
      >?</button>
      <HelpPanel
        v-if="showHelp"
        @close="showHelp = false"
        @open-mcp-settings="showHelp = false; settingsInitialTab = 'mcp'; showSettings = true"
      />

      <!-- Floating action bar: add nodes -->
      <div v-if="!inDocumentView" class="fab">
        <button class="fab-btn" :disabled="!isReady" title="Query (Q)" @click="addQueryNode">
          <span class="fab-badge">SQL</span>
        </button>

        <div class="fab-divider" />

        <button class="fab-btn" :disabled="!isReady" title="Chart (C)" @click="addChartNode">
          <svg viewBox="0 0 16 16" fill="none">
            <rect x="1" y="1" width="14" height="14" rx="2" stroke="currentColor" stroke-width="1.3"/>
            <polyline points="3,11 6,6 9,9 13,4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
          </svg>
        </button>

        <button class="fab-btn" :disabled="!isReady" title="Ingest — generate or load data (G)" @click="addIngestNode">
          <svg viewBox="0 0 16 16" fill="none">
            <path d="M2 3h12l-4.5 5.5v4l-3-1.5V8.5L2 3z" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"/>
            <circle cx="13" cy="13" r="2" fill="currentColor" fill-opacity="0.2" stroke="currentColor" stroke-width="1.2"/>
            <path d="M12 13h2M13 12v2" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"/>
          </svg>
        </button>

        <div class="fab-divider" />

        <button class="fab-btn" title="Note (N)" @click="addMarkdownNode">
          <span class="fab-badge">MD</span>
        </button>

        <button class="fab-btn" title="Section — a titled frame that groups nodes (S)" @click="addSection">
          <svg viewBox="0 0 16 16" fill="none">
            <rect x="1" y="1" width="14" height="14" rx="2" stroke="currentColor" stroke-width="1.3"/>
            <rect x="1" y="1" width="7" height="5" rx="1.5" fill="currentColor" opacity=".3"/>
            <line x1="4" y1="10" x2="12" y2="10" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" opacity=".5"/>
          </svg>
        </button>

        <div class="fab-divider" />

        <div class="fab-more">
          <button
            class="fab-btn"
            :class="{ active: showFabMore }"
            :disabled="!isReady"
            title="More: Test, Exercise"
            @click="showFabMore = !showFabMore"
          >
            <svg viewBox="0 0 16 16" fill="none">
              <path d="M8 3v10M3 8h10" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
            </svg>
          </button>
          <div v-if="showFabMore" class="fab-menu" @click="showFabMore = false">
            <button @click="addTestNode"><span>Test</span><kbd>T</kbd></button>
            <button @click="addExerciseNode"><span>Exercise</span><kbd>E</kbd></button>
          </div>
        </div>
      </div>
    </div>

    <!-- Cmd+K search palette -->
    <SearchPalette
      v-if="showPalette"
      @close="showPalette = false"
      @select="onFocusNode"
    />

    <ConfirmDialog
      v-if="replacing"
      title="Replace your canvases?"
      detail="Every canvas and its cards are replaced. This can't be undone."
      confirm-label="Replace"
      @confirm="confirmReplace"
      @cancel="replacing = null"
    />

    <ConfirmDialog
      v-if="deletion.pending.value"
      :title="deletion.pending.value.title"
      :detail="deletion.pending.value.detail"
      @confirm="deletion.confirm"
      @cancel="deletion.cancel"
    />

    <!-- Right-click context menu -->
    <ContextMenu
      v-if="contextMenu"
      :x="contextMenu.x"
      :y="contextMenu.y"
      :sections="contextMenuSections()"
      @close="closeContextMenu"
    />

    <!-- Settings modal -->
    <SettingsModal
      v-if="showSettings"
      :initial-tab="settingsInitialTab"
      @close="showSettings = false; settingsInitialTab = undefined"
      @environments-changed="sidebarRef?.refreshWorkspaceConnections()"
    />

    <!-- Dataset picker modal -->
    <SyncModal v-if="showSyncModal" @close="closeSync" @synced="reloadWindow" />
    <CloneModal v-if="showCloneModal" @close="showCloneModal = false" @cloned="openClonedWorkspace" />
    <ExportTemplateModal
      v-if="showExportTemplate"
      :canvas-name="activeCanvasName"
      :multi-canvas="schemaStore.canvases.length > 1"
      :locked="workspace?.kind === 'template'"
      :default-title="workspace?.name || activeCanvasName"
      :explore="exportTemplateExplore"
      :param-cards="exportTemplateParamCards"
      :prepare="flushCanvas"
      @close="showExportTemplate = false"
    />
    <DatasetPickerModal
      v-if="showDatasetPicker"
      @close="showDatasetPicker = false"
      @load="(id: string) => replaceCanvases(() => loadDataset(id))"
      @load-learn="(id: string) => replaceCanvases(() => loadLearnTrack(id))"
      @open-link="showDatasetPicker = false; commands['workspace-open-git']?.()"
    />

    <!-- Chart properties panel (Figma-style right rail) -->
    <ChartPropertiesPanel />
    <ChartPreviewModal v-if="previewChartId" :key="previewChartId" />

    <!-- Data node schema panel -->
    <DataPropertiesPanel />


    <!-- Import modal -->
    <ImportModal
      v-if="showImport"
      ref="importModalRef"
      :initial-paths="initialPathsForModal"
      :web-file-input="webFileInputRef"
      :initial-drop="initialDrop"
@close="showImport = false; initialPathsForModal = []; initialDrop = null"
      @created="onImportCreated"
    />

    <!-- Hidden file input for JSON node import -->
    <input
      ref="jsonImportInputRef"
      type="file"
      accept=".sql.garden.json,.json"
      style="display:none"
      @change="onNodeImportFile"
    />

    <!-- sqlgarden:// deep-link import confirmation -->
    <Teleport to="body">
      <ImportReviewModal
        v-if="workspaceReview"
        :source="workspaceReview.path"
        :nodes="workspaceReview.nodes"
        purpose="open"
        @cancel="dismissWorkspaceReview"
        @confirm="approveWorkspaceReview"
      />
      <ImportReviewModal
        v-if="sqlReview"
        :source="workspace?.path ?? ''"
        :nodes="sqlReview.nodes"
        purpose="changed"
        @cancel="sqlReview.done('close')"
        @confirm="sqlReview.done('once')"
        @always="sqlReview.done('always')"
      />
      <ImportReviewModal
        v-if="templateReview"
        :source="workspace?.path ?? ''"
        :nodes="templateReview"
        purpose="save"
        @cancel="templateReview = null"
        @confirm="runSaveAsWorkspace"
      />
      <ImportReviewModal
        v-if="pendingReview"
        :source="pendingReview.source"
        :nodes="pendingReview.nodes"
        @cancel="pendingReview.done(false)"
        @confirm="pendingReview.done(true)"
      />
      <div v-if="pendingPackUrl" class="pack-import-backdrop" @mousedown.self="pendingPackUrl = null">
        <div class="pack-import-dialog">
          <h3 class="pack-import-title">Download this file?</h3>
          <p class="pack-import-body">
            A link asked sql.garden to import cards from this address.
            You can review their SQL before anything is added.
          </p>
          <code class="pack-import-url">{{ pendingPackUrl }}</code>
          <div class="pack-import-actions">
            <button class="pack-btn-cancel" :disabled="packImporting" @click="pendingPackUrl = null">Cancel</button>
            <button class="pack-btn-import" :disabled="packImporting" @click="confirmPackImport">
              {{ packImporting ? 'Downloading…' : 'Download' }}
            </button>
          </div>
        </div>
      </div>
    </Teleport>

    <!-- Dataset load error toast -->
    <Transition name="toast">
      <div v-if="loadError || storageNotice" class="load-error-toast">
        <span>⚠ {{ loadError || storageNotice }}</span>
      </div>
    </Transition>

    <!-- Init error overlay -->
    <div v-if="initError" class="error-overlay">
      <div class="error-card">
        <h2>DuckDB failed to load</h2>
        <pre>{{ initError }}</pre>
        <p class="error-hint">
          This app requires <a href="https://webassembly.org/" target="_blank">WebAssembly</a> support.
          Make sure you're using a modern browser and the dev server is running with the correct headers.
        </p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.toolbar-views { flex-direction: row; align-items: center; padding: 0; width: 280px; }
.app-shell {
  height: 100vh;
  height: 100dvh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.update-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 16px;
  background: rgba(240, 168, 0, 0.12);
  border-bottom: 1px solid rgba(240, 168, 0, 0.3);
  font-size: 12px;
  color: var(--text-secondary);
  flex-shrink: 0;
}
.update-progress {
  width: 160px;
  height: 6px;
  accent-color: #f0a800;
}
.update-banner-settings {
  font-size: 12px;
  font-weight: 500;
  color: #f0a800;
  background: none;
  border: none;
  padding: 0;
  text-decoration: underline;
}
.update-banner-settings:hover { opacity: 0.8; }
.update-banner-error { color: var(--error, #e5534b); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
.update-banner-close {
  margin-left: auto;
  font-size: 11px;
  color: var(--text-muted);
  background: none;
  border: none;
  padding: 0 4px;
}
.update-banner-close:hover { color: var(--text-primary); }
.reload-banner {
  background: rgba(56, 139, 253, 0.10);
  border-bottom-color: rgba(56, 139, 253, 0.3);
}
.disk-banner {
  background: rgba(220, 80, 60, 0.12);
  border-bottom-color: rgba(220, 80, 60, 0.35);
}
.workspace-chip {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-left: 12px;
  padding: 2px 8px;
  border: 1px solid var(--border);
  border-radius: 10px;
  font-size: 11px;
  color: var(--text-secondary);
  max-width: 220px;
  white-space: nowrap;
}
.workspace-chip svg { width: 12px; height: 12px; flex-shrink: 0; }
.workspace-chip span { overflow: hidden; text-overflow: ellipsis; }

.toolbar {
  height: 44px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  padding: 0 12px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border);
  gap: 12px;
  z-index: 10;
  /* Allow dragging the window from the toolbar */
  --wails-draggable: drag;
}

/* Non-interactive toolbar regions — explicitly draggable so the full bar height works */
.macos-inset,
.toolbar-center,
.toolbar-divider {
  --wails-draggable: drag;
}

/* Interactive elements opt out of drag */
.toolbar button,
.toolbar a,
.toolbar input {
  --wails-draggable: no-drag;
}

/* Spacer that matches the macOS traffic-light inset width */
.macos-inset {
  width: 80px;
  flex-shrink: 0;
  height: 100%;
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  justify-content: flex-end;
}

.toolbar-center {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  height: 100%;
}

.db-status {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--text-muted);
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--text-muted);
  transition: background 0.3s;
}

.db-status.loading .status-dot {
  background: var(--warning);
  animation: pulse 1s ease-in-out infinite;
}

.db-status.ready .status-dot {
  background: var(--success);
}

.db-status.ready .status-text {
  color: var(--success);
}

.db-status.error .status-dot {
  background: var(--error);
}

@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.3; }
}

.toolbar-btn {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  font-size: 12px;
  white-space: nowrap;
  color: var(--text-secondary);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 5px;
  transition: color 0.15s, border-color 0.15s, background 0.15s;
  /* Buttons keep their size; the status text gives way when space is short. */
  flex-shrink: 0;
}

.toolbar-btn svg {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.toolbar-btn:hover {
  color: var(--text-primary);
  background: var(--surface-2);
  border-color: var(--border);
}

.toolbar-divider {
  width: 1px;
  height: 18px;
  background: var(--border);
  flex-shrink: 0;
}

.toolbar-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

/* ── Alignment tools ── */
.align-group {
  display: flex;
  align-items: center;
  gap: 1px;
}

.align-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 4px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
  flex-shrink: 0;
  transition: color 0.12s, background 0.12s, border-color 0.12s;
  -webkit-app-region: no-drag;
}

.align-btn svg { width: 14px; height: 14px; }
.align-btn:hover { color: var(--text-primary); background: var(--surface-2); border-color: var(--border); }

.align-sep {
  width: 1px;
  height: 14px;
  background: var(--border);
  margin: 0 2px;
  flex-shrink: 0;
}

.main-area {
  flex: 1;
  display: flex;
  overflow: hidden;
  position: relative;
}

/* ── Floating action bar ─────────────────────────────────────────────────── */
.fab {
  position: absolute;
  bottom: 24px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 5px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.45), 0 1px 0 rgba(255, 255, 255, 0.04) inset;
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  pointer-events: auto;
}

.fab-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 9px 16px;
  color: var(--text-secondary);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 7px;
  cursor: pointer;
  transition: color 0.15s, background 0.15s, border-color 0.15s;

}

.fab-btn svg {
  width: 18px;
  height: 18px;
  flex-shrink: 0;
}

.fab-badge {
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.05em;
  line-height: 1;
}

.fab-btn:hover:not(:disabled) {
  color: var(--text-primary);
  background: var(--surface-2);
  border-color: var(--border);
}

.fab-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.fab-divider {
  width: 1px;
  height: 36px;
  background: var(--border);
  flex-shrink: 0;
  margin: 0 1px;
}

.fab-btn.active {
  color: var(--text-primary);
  background: var(--surface-2);
}

.fab-more {
  position: relative;
}

.fab-menu {
  position: absolute;
  bottom: calc(100% + 12px);
  right: -6px;
  min-width: 150px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 10px;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.35);
}

.fab-menu button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 7px 10px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
  text-align: left;
}

.fab-menu button:hover {
  background: var(--surface-2);
}

.fab-menu kbd {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-muted);
}

/* ── Help button ─────────────────────────────────────────────────────────── */
.help-btn {
  position: absolute;
  bottom: 52px;
  right: 24px;
  z-index: 20;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: var(--surface-1);
  border: 1px solid var(--border);
  color: var(--text-muted);
  font-size: 14px;
  font-weight: 700;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.35);
  transition: color 0.15s, background 0.15s, border-color 0.15s;

}
.help-btn:hover, .help-btn.active {
  color: var(--text-primary);
  background: var(--surface-2);
  border-color: var(--accent);
}

/* Left rail — sits below the macOS traffic lights */
.left-rail {
  width: 44px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding-top: 10px;
  background: var(--surface-1);
  border-right: 1px solid var(--border);
  z-index: 5;
}

.rail-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  color: var(--text-muted);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  transition: color 0.15s, border-color 0.15s, background 0.15s;
}

.rail-btn svg {
  width: 16px;
  height: 16px;
}

.rail-btn:hover {
  color: var(--text-primary);
  background: var(--surface-2);
  border-color: var(--border);
}

.rail-btn.active {
  color: var(--accent);
  background: rgba(88, 166, 255, 0.08);
  border-color: rgba(88, 166, 255, 0.25);
}

.rail-spacer {
  flex: 1;
}


.error-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.7);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}

.error-card {
  background: var(--surface-1);
  border: 1px solid var(--error);
  border-radius: 8px;
  padding: 28px 32px;
  max-width: 480px;
  width: 90%;
}

.error-card h2 {
  font-size: 16px;
  color: var(--error);
  margin-bottom: 12px;
}

.error-card pre {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--text-secondary);
  white-space: pre-wrap;
  margin-bottom: 16px;
}

.error-hint {
  font-size: 13px;
  color: var(--text-muted);
  line-height: 1.5;
}

.error-hint a {
  color: var(--accent);
}

/* ── Deep-link import confirm ───────────────────────────────────────────────── */
.pack-import-backdrop {
  position: fixed;
  inset: 0;
  z-index: 9100;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
}
.pack-import-dialog {
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 24px;
  width: 480px;
  max-width: calc(100vw - 40px);
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pack-import-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--text-primary);
  margin: 0;
}
.pack-import-body {
  font-size: 13px;
  color: var(--text-secondary);
  margin: 0;
  line-height: 1.5;
}
.pack-import-url {
  display: block;
  font-size: 11px;
  font-family: var(--font-mono);
  color: var(--accent);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 5px;
  padding: 8px 10px;
  word-break: break-all;
}
.pack-import-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}
.pack-btn-cancel {
  padding: 6px 16px;
  font-size: 13px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 6px;
  color: var(--text-primary);
  cursor: pointer;
}
.pack-btn-cancel:hover:not(:disabled) { border-color: var(--text-muted); }
.pack-btn-import {
  padding: 6px 16px;
  font-size: 13px;
  font-weight: 600;
  background: var(--accent);
  border: none;
  border-radius: 6px;
  color: white;
  cursor: pointer;
  transition: opacity 0.1s;
}
.pack-btn-import:hover:not(:disabled) { opacity: 0.85; }
.pack-btn-cancel:disabled,
.pack-btn-import:disabled { opacity: 0.5; cursor: not-allowed; }

.load-error-toast {
  position: fixed;
  bottom: 20px;
  left: 50%;
  transform: translateX(-50%);
  background: #c0392b;
  color: #fff;
  font-size: 12.5px;
  padding: 9px 18px;
  border-radius: 8px;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.4);
  z-index: 2000;
  white-space: nowrap;
  max-width: 90vw;
  overflow: hidden;
  text-overflow: ellipsis;
}

.toast-enter-active, .toast-leave-active { transition: opacity 0.25s, transform 0.25s; }
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translateX(-50%) translateY(8px); }



/* ── Phones ──────────────────────────────────────────────────────────────── */
@media (max-width: 700px) {
  .toolbar { gap: 4px; padding: 0 4px; }
  .toolbar-center { flex: 0 1 auto; margin-left: auto; }
  .status-text, .workspace-chip, .toolbar-divider,
  .toolbar-views { display: none; } /* it's in the sidebar */
  .toolbar-right { flex: 0 0 auto; gap: 0; }
  .toolbar-btn { font-size: 0; gap: 0; padding: 6px 7px; }
  /* The side panels lie over the canvas instead of squeezing it. */
  .main-area :deep(.sidebar), .main-area :deep(.query-panel) {
    position: absolute;
    top: 0;
    bottom: 0;
    z-index: 30;
    max-width: calc(100% - 44px);
    box-shadow: var(--shadow-card);
  }
  .main-area :deep(.sidebar) { left: 44px; }
  .main-area :deep(.query-panel) { right: 0; width: calc(100% - 44px) !important; }
  .main-area :deep(.sidebar-resize-handle), .main-area :deep(.panel-resize-handle) { display: none; }
  .help-btn { display: none; }
  .fab { bottom: calc(10px + env(safe-area-inset-bottom)); }
  .fab-btn { padding: 9px 12px; }
}
</style>
