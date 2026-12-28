<script setup lang="ts">
// Vertical, runnable Document view of the active canvas. Shows the exact same
// cards in reading order (sections + loose nodes), editable in place, with
// nothing run on open until the user clicks Run or "Run all in order".
import { computed, nextTick, ref } from 'vue'
import DocumentNoteBlock from './DocumentNoteBlock.vue'
import DocumentQueryBlock from './DocumentQueryBlock.vue'
import DocumentChartBlock from './DocumentChartBlock.vue'
import DocumentTestBlock from './DocumentTestBlock.vue'
import { appendPosition, documentOutline, partitionReadOnly } from '../../lib/documentOrder'
import { useDuckDB } from '../../composables/useDuckDB'
import { useCardRun } from '../../composables/useCardRun'
import { useChartPanel } from '../../composables/useChartPanel'
import { useSchemaStore, type CanvasNode, type SectionNode } from '../../stores/schema'

const emit = defineEmits<{
  'switch-canvas': []
}>()

const schemaStore = useSchemaStore()
const { isReady } = useDuckDB()
const { runQueryCard, runChartCard, runTestCard } = useCardRun()
const { openPanel } = useChartPanel()

const scrollRef = ref<HTMLElement | null>(null)
const canvasName = computed(() =>
  schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas',
)

const outline = computed(() => documentOutline(schemaStore.nodes, schemaStore.manualOrder))
const cardCount = computed(() => schemaStore.nodes.filter((n) => n.kind !== 'section').length)

// ── Run all in order ──────────────────────────────────────────────────────────
const runningAll = ref(false)
const runProgress = ref('')
const runSummary = ref('')
const skippedWriteIds = ref<Set<string>>(new Set())
let cancelRequested = false

const runnableStats = computed(() => partitionReadOnly(schemaStore.nodes, schemaStore.manualOrder))

async function runAllInOrder() {
  if (!isReady.value || runningAll.value) return
  const { toRun, skipped } = partitionReadOnly(schemaStore.nodes, schemaStore.manualOrder)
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
    el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    highlightedId.value = id
    if (highlightTimer) clearTimeout(highlightTimer)
    highlightTimer = setTimeout(() => { highlightedId.value = null }, 1400)
  })
}

function appendNote() {
  const pos = appendPosition(schemaStore.nodes)
  const n = schemaStore.nodes.filter((x) => x.kind === 'markdown').length + 1
  const id = `md_${Date.now()}`
  schemaStore.addMarkdownNode({ id, name: `note_${n}`, x: pos.x, y: pos.y, content: '' })
  focusNode(id)
}

function appendQuery() {
  const pos = appendPosition(schemaStore.nodes)
  const n = schemaStore.nodes.filter((x) => x.kind === 'query').length + 1
  const id = `query_${Date.now()}`
  schemaStore.addQueryNode({ id, name: `query_${n}`, x: pos.x, y: pos.y, sql: 'SHOW TABLES' })
  focusNode(id)
}

function appendChart(sourceId: string | null = null) {
  const pos = appendPosition(schemaStore.nodes)
  const n = schemaStore.nodes.filter((x) => x.kind === 'chart').length + 1
  const id = `chart_${Date.now()}`
  schemaStore.addChartNode({
    id,
    name: `chart_${n}`,
    x: pos.x,
    y: pos.y,
    sourceId,
    sql: '',
    chartType: 'barY',
    xColumn: '',
    yColumn: '',
  })
  openPanel(id)
  focusNode(id)
}

function appendSection() {
  const pos = appendPosition(schemaStore.nodes)
  const id = `section_${Date.now()}`
  schemaStore.addSection({ id, name: 'Section', x: pos.x, y: pos.y, w: 600, h: 300 })
  focusNode(id)
}

// ── Section inline rename ─────────────────────────────────────────────────────
const renamingSectionId = ref<string | null>(null)
const sectionNameDraft = ref('')

function startSectionRename(sec: SectionNode) {
  renamingSectionId.value = sec.id
  sectionNameDraft.value = sec.name
  nextTick(() => {
    const input = scrollRef.value?.querySelector<HTMLInputElement>('.doc-section-rename')
    input?.focus()
    input?.select()
  })
}

function commitSectionRename(sec: SectionNode) {
  if (renamingSectionId.value !== sec.id) return
  const next = sectionNameDraft.value.trim()
  renamingSectionId.value = null
  if (next && next !== sec.name) schemaStore.renameNode(sec.id, next)
}

// ── Table / data / misc summary helpers ───────────────────────────────────────
const expandedTables = ref<Set<string>>(new Set())
function toggleTable(id: string) {
  const next = new Set(expandedTables.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedTables.value = next
}

function isOtherCard(n: CanvasNode): boolean {
  return n.kind === 'table' || n.kind === 'data' || n.kind === 'ingest' || n.kind === 'exercise'
}

defineExpose({ runAllInOrder, focusNode })
</script>

<template>
  <div class="document-view">
    <div class="doc-topbar">
      <div class="doc-topbar-left">
        <h1 class="doc-title">{{ canvasName }}</h1>
        <span class="doc-count">{{ cardCount }} {{ cardCount === 1 ? 'card' : 'cards' }}</span>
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

    <div ref="scrollRef" class="doc-scroll">
      <div class="doc-column">
        <div v-if="!outline.length" class="doc-empty">
          <h2>Empty document</h2>
          <p>Start a runnable log with a question note, a SQL query, a chart, and a conclusion. Nothing runs until you ask.</p>
          <div class="doc-empty-actions">
            <button type="button" class="doc-add-btn" @click="appendNote">+ Note</button>
            <button type="button" class="doc-add-btn" :disabled="!isReady" @click="appendQuery">+ Query</button>
            <button type="button" class="doc-add-btn" :disabled="!isReady" @click="appendChart(null)">+ Chart</button>
          </div>
        </div>

        <template v-for="(block, bIdx) in outline" :key="block.section?.id ?? `loose-${bIdx}`">
          <section
            class="doc-section"
            :class="{ loose: !block.section && !block.depth, nested: block.depth }"
            :style="{ marginLeft: `${Math.max(0, block.section ? block.depth : block.depth - 1) * 20}px` }"
          >
            <header v-if="block.section" class="doc-section-header" :data-doc-node-id="block.section.id">
              <span class="doc-section-bar" :style="{ background: block.section.color }" />
              <input
                v-if="renamingSectionId === block.section.id"
                v-model="sectionNameDraft"
                class="doc-section-rename"
                aria-label="Section name"
                @keydown.enter.prevent="commitSectionRename(block.section)"
                @keydown.escape="renamingSectionId = null"
                @blur="commitSectionRename(block.section)"
              />
              <h2 v-else class="doc-section-title" title="Double-click to rename" @dblclick="startSectionRename(block.section)">
                {{ block.section.name }}
              </h2>
            </header>

            <div class="doc-blocks">
              <div
                v-for="node in block.nodes"
                :key="node.id"
                class="doc-block-wrap"
                :class="{ highlighted: highlightedId === node.id }"
              >
                <DocumentNoteBlock v-if="node.kind === 'markdown'" :node="node" />
                <DocumentQueryBlock
                  v-else-if="node.kind === 'query'"
                  :node="node"
                  :skipped-write="skippedWriteIds.has(node.id)"
                  @add-chart="appendChart"
                />
                <DocumentChartBlock
                  v-else-if="node.kind === 'chart'"
                  :node="node"
                  :skipped-write="skippedWriteIds.has(node.id)"
                />
                <DocumentTestBlock
                  v-else-if="node.kind === 'test'"
                  :node="node"
                  :skipped-write="skippedWriteIds.has(node.id)"
                />
                <article
                  v-else-if="isOtherCard(node)"
                  class="doc-summary-card"
                  :data-doc-node-id="node.id"
                >
                  <div class="doc-summary-head">
                    <span class="doc-accent" :style="{ background: node.color }" />
                    <span class="doc-kind-badge">{{ node.kind.toUpperCase() }}</span>
                    <span class="doc-summary-name">{{ node.name }}</span>
                    <span v-if="(node.kind === 'table' || node.kind === 'data') && node.rowCount != null" class="doc-summary-meta">
                      {{ node.rowCount.toLocaleString() }} rows · {{ node.columns.length }} cols
                    </span>
                    <span v-else-if="node.kind === 'ingest'" class="doc-summary-meta">
                      Not run automatically ({{ node.mode }})
                    </span>
                    <span class="doc-spacer" />
                    <button
                      v-if="node.kind === 'table' || node.kind === 'data'"
                      type="button"
                      class="doc-mini-btn"
                      @click="toggleTable(node.id)"
                    >
                      {{ expandedTables.has(node.id) ? 'Hide columns' : 'Columns' }}
                    </button>
                  </div>
                  <div
                    v-if="(node.kind === 'table' || node.kind === 'data') && expandedTables.has(node.id)"
                    class="doc-summary-cols"
                  >
                    <span v-for="col in node.columns" :key="col.name" class="doc-col-chip">
                      <strong>{{ col.name }}</strong> <em>{{ col.type }}</em>
                    </span>
                  </div>
                </article>
              </div>
            </div>
          </section>
        </template>

        <div v-if="outline.length" class="doc-append-bar">
          <button type="button" class="doc-add-btn" @click="appendNote">+ Note</button>
          <button type="button" class="doc-add-btn" :disabled="!isReady" @click="appendQuery">+ Query</button>
          <button type="button" class="doc-add-btn" :disabled="!isReady" @click="appendChart(null)">+ Chart</button>
          <button type="button" class="doc-add-btn" @click="appendSection">+ Section</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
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
  gap: 20px;
}

.doc-section {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.doc-section.nested .doc-section-title { font-size: 15px; }

.doc-section.loose:not(:first-child) {
  border-top: 1px solid var(--border);
  padding-top: 20px;
}

.doc-section-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--border);
  margin-top: 8px;
}

.doc-section-bar {
  width: 4px;
  height: 18px;
  border-radius: 2px;
  flex-shrink: 0;
}

.doc-section-title {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  color: var(--text-primary);
  cursor: text;
}

.doc-section-rename {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--accent);
  border-radius: 4px;
  padding: 1px 6px;
  outline: none;
}

.doc-blocks {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.doc-block-wrap {
  border-radius: 9px;
  transition: box-shadow 0.25s;
}
.doc-block-wrap.highlighted {
  box-shadow: 0 0 0 2px var(--accent);
}

.doc-summary-card {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  overflow: hidden;
}

.doc-summary-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
}

.doc-accent { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
.doc-kind-badge {
  font-size: 9.5px;
  font-weight: 700;
  letter-spacing: 0.04em;
  padding: 1px 5px;
  border-radius: 3px;
  background: var(--surface-0);
  color: var(--text-muted);
  border: 1px solid var(--border);
}
.doc-summary-name { font-size: 12.5px; font-weight: 600; color: var(--text-primary); }
.doc-summary-meta { font-size: 11.5px; color: var(--text-muted); }
.doc-spacer { flex: 1; }

.doc-mini-btn {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-secondary);
  cursor: pointer;
}
.doc-mini-btn:hover { color: var(--text-primary); }

.doc-summary-cols {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 12px;
  border-top: 1px solid var(--border);
  background: var(--surface-0);
}

.doc-col-chip {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 4px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  color: var(--text-primary);
}
.doc-col-chip em {
  font-style: normal;
  color: var(--text-muted);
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
