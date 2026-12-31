<script setup lang="ts">
import { focusEditorOf } from '../../composables/useEditorFocus'
// Vertical, runnable Document view of the active canvas. Shows the exact same
// cards in reading order (sections + loose nodes), editable in place, with
// nothing run on open until the user clicks Run or "Run all in order".
import { computed, nextTick, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import DocumentItems from './DocumentItems.vue'
import { documentContext, type InsertKind } from './context'
import ViewTitle from '../ViewTitle.vue'
import EditSwitch from '../EditSwitch.vue'
import ViewCards from '../ViewCards.vue'
import { useViewEditing } from '../../composables/useViewEditing'
import { useRowResize } from '../../composables/useRowResize'
import { besideOf, placeBeside, rowsOf, type Side } from '../../lib/tileRows'
import DropLine from '../DropLine.vue'
import type { DropLine as Line } from '../../lib/dropLine'
import { useActiveView } from '../../composables/useActiveView'
import { moveInView, viewCards } from '../../lib/views'
import { useDocumentPosition } from '../../composables/useDocumentPosition'
import { useSelection } from '../../composables/useSelection'
import { appendPosition, partitionReadOnly } from '../../lib/documentOrder'
import type { OutlineTarget } from '../../lib/outline'
import { outlineTree, type OutlineItem } from '../../lib/report'
import { hiddenIds } from '../../lib/presentation'
import { useDuckDB } from '../../composables/useDuckDB'
import { useCardRun } from '../../composables/useCardRun'
import { useChartPanel } from '../../composables/useChartPanel'
import { useSchemaStore, type CanvasView } from '../../stores/schema'

const emit = defineEmits<{
  'switch-canvas': []
  duplicate: [id: string]
  practice: [id: string]
}>()

const schemaStore = useSchemaStore()
const titleRef = ref<InstanceType<typeof ViewTitle> | null>(null)
const { isReady } = useDuckDB()
const { runQueryCard, runChartCard, runTestCard } = useCardRun()
const { openPanel } = useChartPanel()

const scrollRef = ref<HTMLElement | null>(null)
const canvasName = computed(() =>
  schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas',
)

// A named view has its own cards and order; the canvas's document follows the
// canvas and leaves out what's hidden.
const view = useActiveView()
const inView = computed(() => (view.value ? viewCards(schemaStore.nodes, view.value) : schemaStore.nodes))
const ordered = computed(() => !!view.value || schemaStore.manualOrder)
const hidden = computed(() => (view.value ? new Set<string>() : hiddenIds(schemaStore.nodes, 'document')))
const outline = computed(() => shown(outlineTree(inView.value, ordered.value)))
function shown(items: OutlineItem[]): OutlineItem[] {
  return items.filter((i) => !hidden.value.has(i.node.id)).map((i) => ({ node: i.node, children: shown(i.children) }))
}
const hiddenCards = computed(() => schemaStore.nodes.filter((n) => n.kind !== 'section' && hidden.value.has(n.id)).length)
const cardCount = computed(() => inView.value.filter((n) => n.kind !== 'section').length)

// ── Run all in order ──────────────────────────────────────────────────────────
const runningAll = ref(false)
const runProgress = ref('')
const runSummary = ref('')
const skippedWriteIds = ref<Set<string>>(new Set())
let cancelRequested = false

const runnableStats = computed(() => partitionReadOnly(inView.value, ordered.value))

async function runAllInOrder() {
  if (!isReady.value || runningAll.value) return
  const { toRun, skipped } = partitionReadOnly(inView.value, ordered.value)
  skippedWriteIds.value = new Set(skipped.map((n) => n.id))
  runSummary.value = ''

  if (!toRun.length) {
    runSummary.value = skipped.length
      ? `Skipped ${skipped.length} write ${skipped.length === 1 ? 'query' : 'queries'}`
      : 'Nothing to run'
    return
  }

  runningAll.value = true
  cancelRequested = false
  let ran = 0
  let failed = 0

  try {
    for (let i = 0; i < toRun.length; i++) {
      if (cancelRequested) break
      const snapshotNode = toRun[i]
      // Re-fetch live node from store in case SQL or params changed mid-run.
      const live = schemaStore.nodes.find((n) => n.id === snapshotNode.id)
      if (!live) continue
      runProgress.value = `Running ${i + 1}/${toRun.length}: ${live.name}…`

      let outcome: { ok: boolean } = { ok: true }
      if (live.kind === 'query') outcome = await runQueryCard(live)
      else if (live.kind === 'chart') outcome = await runChartCard(live)
      else if (live.kind === 'test') outcome = await runTestCard(live)

      ran++
      if (!outcome.ok) failed++
    }
  } finally {
    runningAll.value = false
    runProgress.value = ''
    const parts: string[] = []
    if (cancelRequested) parts.push(`Stopped after ${ran}/${toRun.length}`)
    else parts.push(`Ran ${ran} ${ran === 1 ? 'card' : 'cards'}`)
    if (failed) parts.push(`${failed} failed`)
    if (skipped.length) parts.push(`skipped ${skipped.length} write ${skipped.length === 1 ? 'query' : 'queries'}`)
    runSummary.value = parts.join(' · ')
  }
}

function stopRunAll() {
  cancelRequested = true
}

// ── Append cards at the end of the log ────────────────────────────────────────
const highlightedId = ref<string | null>(null)
let highlightTimer: ReturnType<typeof setTimeout> | null = null

function focusNode(id: string) {
  nextTick(() => {
    const el = scrollRef.value?.querySelector<HTMLElement>(`[data-doc-node-id="${CSS.escape(id)}"]`)
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    highlightedId.value = id
    if (highlightTimer) clearTimeout(highlightTimer)
    highlightTimer = setTimeout(() => { highlightedId.value = null }, 1400)
  })
}

/** Makes an empty card or section below everything else, and returns its id. */
function create(kind: InsertKind, sourceId: string | null = null): string {
  const pos = appendPosition(schemaStore.nodes)
  const n = schemaStore.nodes.filter((x) => x.kind === kind).length + 1
  const id = `${kind === 'markdown' ? 'md' : kind}_${Date.now()}`
  const at = { id, x: pos.x, y: pos.y }
  if (kind === 'markdown') schemaStore.addMarkdownNode({ ...at, name: `note_${n}`, content: '' })
  else if (kind === 'query') {
    schemaStore.addQueryNode({ ...at, name: `query_${n}`, sql: '' })
    focusEditorOf(id)
  }
  else if (kind === 'section') schemaStore.addSection({ ...at, name: 'Section', w: 600, h: 300 })
  else schemaStore.addChartNode({ ...at, name: `chart_${n}`, sourceId, sql: '', chartType: 'barY', xColumn: '', yColumn: '' })
  return id
}

function reveal(kind: InsertKind, id: string) {
  if (kind === 'chart') openPanel(id)
  focusNode(id)
}

/** Makes a card, on the canvas and in the view it was added from, at `target`. */
function add(kind: InsertKind, sourceId: string | null, target: OutlineTarget | null) {
  let id = ''
  schemaStore.asOneStep(() => {
    id = create(kind, sourceId)
    if (view.value) {
      schemaStore.setViewCards(view.value.id, [...view.value.cards, id])
      if (target) move(id, target)
    } else if (target) {
      schemaStore.arrange(id, target)
    }
  })
  reveal(kind, id)
}

/** Reorders: within a named view only the view changes. */
function move(id: string, target: OutlineTarget) {
  const v = view.value
  if (v) schemaStore.setViewCards(v.id, moveInView(schemaStore.nodes, v, [id], target))
  else schemaStore.arrange(id, target)
}

function removeFromView(id: string) {
  const v = view.value
  if (v) schemaStore.setViewCards(v.id, v.cards.filter((c) => c !== id))
}

const append = (kind: InsertKind, sourceId: string | null = null) => add(kind, sourceId, null)
const insert = (kind: InsertKind, target: OutlineTarget) => add(kind, null, target)

// ── Where you are ─────────────────────────────────────────────────────────────
const { currentCardId } = useDocumentPosition()
const { selectedIds, clearSelection } = useSelection()
let frame = 0

/** The last card or heading that starts above a line near the top. */
function findCurrent() {
  frame = 0
  const scroller = scrollRef.value
  if (!scroller) return
  const line = scroller.getBoundingClientRect().top + 120
  let current: string | null = null
  for (const el of scroller.querySelectorAll<HTMLElement>('[data-doc-node-id]')) {
    if (current !== null && el.getBoundingClientRect().top > line) break
    current = el.dataset.docNodeId ?? null
  }
  // The last cards can't be scrolled up to that line.
  if (scroller.scrollTop > 0 && scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 2) {
    const cards = [...scroller.querySelectorAll<HTMLElement>('[data-doc-node-id]')]
    const chosen = cards.find((el) => selectedIds.value.has(el.dataset.docNodeId!) && el.getBoundingClientRect().top >= line)
    current = (chosen ?? cards[cards.length - 1])?.dataset.docNodeId ?? current
  }
  currentCardId.value = current
}

function onScroll() {
  if (!frame) frame = requestAnimationFrame(findCurrent)
}

watch(outline, () => nextTick(findCurrent))
onMounted(() => {
  findCurrent()
  if (selectedIds.value.size === 1) focusNode([...selectedIds.value][0])
})
onUnmounted(() => {
  cancelAnimationFrame(frame)
  currentCardId.value = null
})

// ── Drag to reorder ───────────────────────────────────────────────────────────
const dragId = ref<string | null>(null)
const dropAt = ref<OutlineTarget | null>(null)

const dropSide = ref<{ id: string; side: Side; line: Line } | null>(null)
const column = ref<HTMLElement | null>(null)
const resize = useRowResize((widths) => {
  const v = view.value
  if (v) schemaStore.setViewLayout(v.id, { widths: { ...v.widths, ...widths } })
})

/** The view's rows as they're shown, with a card that isn't one to a row. */
function viewRows(v: CanvasView): string[][] {
  const beside = new Set(v.beside)
  const level = (items: typeof outline.value, section: string): { id: string; group: string | null }[] =>
    items.flatMap((i) => [{ id: i.node.id, group: i.node.kind === 'section' ? null : section }, ...level(i.children, i.node.id)])
  return rowsOf(level(outline.value, ''), (c) => beside.has(c.id), (c) => c.group).map((row) => row.map((c) => c.id))
}

function placeSide(id: string, to: { id: string; side: Side }) {
  const v = view.value
  if (!v) return
  const placed = placeBeside(viewRows(v), v.widths ?? {}, id, to.id, to.side)
  if (!placed) return
  const shown = placed.rows.flat()
  schemaStore.setViewLayout(v.id, {
    cards: [...shown, ...v.cards.filter((c) => !shown.includes(c))],
    beside: besideOf(placed.rows),
    widths: placed.widths,
  })
}

function onDrop(e: DragEvent) {
  if (dragId.value === null) return
  e.preventDefault()
  e.stopPropagation()
  if (dropSide.value) placeSide(dragId.value, dropSide.value)
  else if (dropAt.value) {
    // Dropped above or below, it takes a row of its own.
    const v = view.value
    const id = dragId.value
    move(id, dropAt.value)
    if (v?.beside?.includes(id)) schemaStore.setViewLayout(v.id, { beside: v.beside.filter((c) => c !== id) })
  }
  onDragEnd()
}

function onDragEnd() {
  dragId.value = null
  dropAt.value = null
  dropSide.value = null
}

const editing = useViewEditing(() => view.value?.id ?? `doc:${schemaStore.activeCanvasId}`, true)

provide(documentContext, {
  practice: (id) => emit('practice', id),
  editing,
  highlightedId,
  skippedWriteIds,
  ready: computed(() => isReady.value),
  dragId,
  dropAt,
  view,
  dropSide,
  column,
  draftWidths: resize.draft,
  startResize: resize.start,
  nudgeResize: resize.nudge,
  removeFromView,
  insert,
  addChart: (sourceId) => append('chart', sourceId),
})

defineExpose({ runAllInOrder, focusNode })
</script>

<template>
  <div class="document-view" :class="{ reading: !editing }">
    <div class="doc-topbar" @contextmenu="titleRef?.openMenu($event)">
      <div class="doc-topbar-left">
        <ViewTitle ref="titleRef" :canvas-name="canvasName" :view="view" @duplicate="emit('duplicate', $event)" />
        <span class="doc-count">{{ cardCount }} {{ cardCount === 1 ? 'card' : 'cards' }}<template v-if="hiddenCards"> · {{ hiddenCards }} hidden</template></span>
      </div>
      <div class="doc-topbar-right">
        <span v-if="runProgress" class="doc-status" role="status">{{ runProgress }}</span>
        <span v-else-if="runSummary" class="doc-status" role="status">{{ runSummary }}</span>
        <EditSwitch v-model="editing" />
        <ViewCards v-if="editing && view" :view="view" />
        <button v-if="runningAll" type="button" class="doc-top-btn" @click="stopRunAll">Stop</button>
        <button
          v-else
          type="button"
          class="doc-top-btn primary"
          :disabled="!isReady || (!runnableStats.toRun.length && !runnableStats.skipped.length)"
          title="Run every read-only query, chart and test top to bottom"
          @click="runAllInOrder"
        >
          Run all in order
        </button>
        <button type="button" class="doc-top-btn" title="Switch to 2D canvas view" @click="emit('switch-canvas')">
          Canvas
        </button>
      </div>
    </div>


    <div ref="scrollRef" class="doc-scroll" @scroll.passive="onScroll" @pointerdown.self="clearSelection" @drop.capture="onDrop" @dragover.prevent @dragend="onDragEnd">
      <div ref="column" class="doc-column">
        <DropLine v-if="dropSide" :line="dropSide.line" />
        <div v-if="!outline.length" class="doc-empty">
          <h2>Empty document</h2>
          <p>Start a runnable log with a question note, a SQL query, a chart, and a conclusion. Nothing runs until you ask.</p>
          <div class="doc-empty-actions">
            <button type="button" class="doc-add-btn" @click="append('markdown')">+ Note</button>
            <button type="button" class="doc-add-btn" :disabled="!isReady" @click="append('query')">+ Query</button>
            <button type="button" class="doc-add-btn" :disabled="!isReady" @click="append('chart')">+ Chart</button>
          </div>
        </div>

        <DocumentItems v-if="outline.length" :items="outline" />

        <div v-if="outline.length && editing" class="doc-append-bar">
          <button type="button" class="doc-add-btn" @click="append('markdown')">+ Note</button>
          <button type="button" class="doc-add-btn" :disabled="!isReady" @click="append('query')">+ Query</button>
          <button type="button" class="doc-add-btn" :disabled="!isReady" @click="append('chart')">+ Chart</button>
          <button type="button" class="doc-add-btn" @click="append('section')">+ Section</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Reading leaves only what runs a card or fills in its values. */
.reading :deep(.doc-block-header .doc-btn:not(.primary)),
.reading :deep(.doc-note-bar .doc-btn),
.reading :deep(.doc-block-header select) { display: none; }
.reading :deep(.doc-block-title),
.reading :deep(.doc-note-label),
.reading :deep(.doc-section-title) { pointer-events: none; }
/* A card jumped to lands just under the top of the page. */
.doc-scroll :deep([data-doc-node-id]) { scroll-margin-top: 72px; }
.document-view {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--canvas-bg, var(--surface-0));
}

.doc-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 20px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-1);
  flex-shrink: 0;
}

.doc-topbar-left {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}


.doc-count {
  font-size: 11.5px;
  color: var(--text-muted);
  white-space: nowrap;
}

.doc-topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.doc-status {
  font-size: 11.5px;
  color: var(--text-muted);
  max-width: 320px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.doc-top-btn {
  font-size: 11.5px;
  padding: 4px 10px;
  border-radius: 5px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-primary);
  cursor: pointer;
  white-space: nowrap;
}
.doc-top-btn:hover:not(:disabled) { border-color: var(--text-muted); }
.doc-top-btn:disabled { opacity: 0.45; cursor: default; }
.doc-top-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  font-weight: 600;
}

.doc-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 24px 20px 64px;
}

.doc-column {
  position: relative;
  max-width: 880px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
}

.doc-empty {
  text-align: center;
  padding: 48px 24px;
  border: 1px dashed var(--border);
  border-radius: 10px;
  background: var(--surface-1);
}
.doc-empty h2 { margin: 0 0 8px; font-size: 16px; color: var(--text-primary); }
.doc-empty p { margin: 0 0 18px; font-size: 13px; color: var(--text-muted); }
.doc-empty-actions { display: flex; justify-content: center; gap: 8px; }

.doc-append-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 0 4px;
  border-top: 1px dashed var(--border);
}

.doc-add-btn {
  font-size: 12px;
  padding: 5px 12px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
}
.doc-add-btn:hover:not(:disabled) {
  color: var(--text-primary);
  border-color: var(--accent);
  background: var(--surface-2);
}
.doc-add-btn:disabled { opacity: 0.45; cursor: default; }

@media (max-width: 700px) {
  .doc-topbar, .doc-topbar-right { flex-wrap: wrap; }
  .doc-topbar-right { flex-shrink: 1; }
  .doc-topbar { height: auto; row-gap: 6px; }
}
</style>
