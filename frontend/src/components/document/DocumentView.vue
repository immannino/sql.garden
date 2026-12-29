<script setup lang="ts">
// Vertical, runnable Document view of the active canvas. Shows the exact same
// cards in reading order (sections + loose nodes), editable in place, with
// nothing run on open until the user clicks Run or "Run all in order".
import { computed, nextTick, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import DocumentItems from './DocumentItems.vue'
import { documentContext, type InsertKind } from './context'
import { useTwoStep } from '../../composables/useTwoStep'
import { useViewRename } from '../../composables/useViewRename'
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
import { useSchemaStore } from '../../stores/schema'

const emit = defineEmits<{
  'switch-canvas': []
  duplicate: [id: string]
}>()

const schemaStore = useSchemaStore()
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

// ── The view's own name and actions ───────────────────────────────────────────
const { renamingViewId } = useViewRename()
const viewName = ref('')
const nameInput = ref<HTMLInputElement | null>(null)
const naming = computed(() => !!view.value && renamingViewId.value === view.value.id)
watch(naming, (on) => {
  if (!on) return
  viewName.value = view.value!.name
  nextTick(() => nameInput.value?.select())
}, { immediate: true })

function commitViewName() {
  if (naming.value) schemaStore.renameView(view.value!.id, viewName.value)
  renamingViewId.value = null
}

// The same menu from the ⋯ beside the name and from a right-click on the bar.
const viewMenu = ref<{ x: number; y: number } | null>(null)
const viewDeletion = useTwoStep(() => {
  if (view.value) schemaStore.removeView(view.value.id)
  closeViewMenu()
})

function openViewMenu(e: MouseEvent) {
  if (!view.value) return
  e.preventDefault()
  viewDeletion.disarm()
  const from = e.type === 'contextmenu' ? null : (e.currentTarget as HTMLElement).getBoundingClientRect()
  const x = from ? from.left : e.clientX
  viewMenu.value = { x: Math.min(x, window.innerWidth - 150), y: from ? from.bottom + 4 : e.clientY }
}

function closeViewMenu() {
  viewMenu.value = null
  viewDeletion.disarm()
}

function actOnView(action: (id: string) => void) {
  const id = view.value?.id
  closeViewMenu()
  if (id) action(id)
}

function onPressElsewhere(e: Event) {
  if (viewMenu.value && !(e.target as Element).closest?.('.doc-view-menu, .doc-view-more')) closeViewMenu()
}
const onEscape = (e: KeyboardEvent) => { if (e.key === 'Escape') closeViewMenu() }
onMounted(() => {
  document.addEventListener('pointerdown', onPressElsewhere, true)
  document.addEventListener('keydown', onEscape, true)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', onPressElsewhere, true)
  document.removeEventListener('keydown', onEscape, true)
})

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
  else if (kind === 'query') schemaStore.addQueryNode({ ...at, name: `query_${n}`, sql: 'SHOW TABLES' })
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

function onDrop(e: DragEvent) {
  if (dragId.value === null) return
  e.preventDefault()
  e.stopPropagation()
  if (dropAt.value) move(dragId.value, dropAt.value)
  onDragEnd()
}

function onDragEnd() {
  dragId.value = null
  dropAt.value = null
}

provide(documentContext, {
  highlightedId,
  skippedWriteIds,
  ready: computed(() => isReady.value),
  dragId,
  dropAt,
  view,
  removeFromView,
  insert,
  addChart: (sourceId) => append('chart', sourceId),
})

defineExpose({ runAllInOrder, focusNode })
</script>

<template>
  <div class="document-view">
    <div class="doc-topbar" @contextmenu="openViewMenu">
      <div class="doc-topbar-left">
        <h1 class="doc-title">
          {{ view ? `${canvasName}:` : canvasName }}
          <template v-if="view">
            <input
              v-if="naming"
              ref="nameInput"
              v-model="viewName"
              class="doc-view-name"
              aria-label="View name"
              @keydown.stop
              @keydown.enter.prevent="commitViewName"
              @keydown.escape.prevent="renamingViewId = null"
              @blur="commitViewName"
            />
            <span v-else class="doc-view-title" title="Double-click to rename" @dblclick="renamingViewId = view.id">{{ view.name }}</span>
          </template>
        </h1>
        <button v-if="view" type="button" class="doc-view-more" title="View options" aria-label="View options" aria-haspopup="true" :aria-expanded="!!viewMenu" @click="viewMenu ? closeViewMenu() : openViewMenu($event)">
          <svg viewBox="0 0 14 14" width="14" height="14" fill="currentColor"><circle cx="3" cy="7" r="1.3" /><circle cx="7" cy="7" r="1.3" /><circle cx="11" cy="7" r="1.3" /></svg>
        </button>
        <span class="doc-count">{{ cardCount }} {{ cardCount === 1 ? 'card' : 'cards' }}<template v-if="hiddenCards"> · {{ hiddenCards }} hidden</template></span>
      </div>
      <div class="doc-topbar-right">
        <span v-if="runProgress" class="doc-status" role="status">{{ runProgress }}</span>
        <span v-else-if="runSummary" class="doc-status" role="status">{{ runSummary }}</span>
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

    <Teleport to="body">
      <div v-if="viewMenu" class="doc-view-menu" :style="{ left: viewMenu.x + 'px', top: viewMenu.y + 'px' }" @contextmenu.prevent>
        <button type="button" @click="actOnView((id) => (renamingViewId = id))">Rename</button>
        <button type="button" @click="actOnView((id) => emit('duplicate', id))">Duplicate</button>
        <button type="button" class="danger" title="Its cards stay on the canvas" @click="viewDeletion.press">{{ viewDeletion.armed.value ? 'Delete?' : 'Delete view' }}</button>
      </div>
    </Teleport>

    <div ref="scrollRef" class="doc-scroll" @scroll.passive="onScroll" @pointerdown.self="clearSelection" @drop.capture="onDrop" @dragover.prevent @dragend="onDragEnd">
      <div class="doc-column">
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

        <div v-if="outline.length" class="doc-append-bar">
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
.doc-view-name { width: 180px; font: inherit; color: var(--text-primary); background: var(--surface-1); border: 1px solid var(--accent); border-radius: 4px; padding: 0 5px; outline: none; }
.doc-view-more { display: flex; align-self: center; padding: 2px 4px; border: none; border-radius: 4px; background: none; color: var(--text-muted); cursor: pointer; }
.doc-view-more:hover, .doc-view-more[aria-expanded="true"] { background: var(--surface-2); color: var(--text-primary); }
.doc-view-menu { position: fixed; z-index: 2000; display: flex; flex-direction: column; min-width: 140px; padding: 4px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-1); box-shadow: 0 8px 24px rgb(0 0 0 / 0.25); }
.doc-view-menu button { padding: 5px 10px; font-size: 12px; text-align: left; border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; }
.doc-view-menu button:hover { background: var(--surface-2); }
.doc-view-menu button.danger { color: var(--error, #f85149); }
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

.doc-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
</style>
