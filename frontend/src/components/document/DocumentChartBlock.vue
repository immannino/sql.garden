<script setup lang="ts">
import { documentContext } from './context'
import { computed, markRaw, nextTick, onUnmounted, ref, watch, inject } from 'vue'
import ChartCard from '../ChartCard.vue'
import SqlEditor from '../SqlEditor.vue'
import ParamInputs from '../ParamInputs.vue'
import ConnectionSelect from '../ConnectionSelect.vue'
import { useSchemaStore, type ChartNode } from '../../stores/schema'
import { useQueryResults } from '../../composables/useQueryResults'
import { useChartResults, type ChartResult } from '../../composables/useChartResults'
import { useChartPanel } from '../../composables/useChartPanel'
import { useDuckDB } from '../../composables/useDuckDB'
import { useCardRun } from '../../composables/useCardRun'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { setParamValue } from '../../composables/useParams'
import { IS_DESKTOP } from '../../lib/env'
import { isReadOnly } from '../../lib/sqlText'
import type { Connection } from '../../lib/connection'

const props = defineProps<{
  node: ChartNode
  skippedWrite?: boolean
}>()

const schemaStore = useSchemaStore()
const context = inject(documentContext, null)
const { isReady } = useDuckDB()
const { results: queryResults } = useQueryResults()
const { chartResults } = useChartResults()
const { openPanel, openPreview } = useChartPanel()
const { runChartCard } = useCardRun()
const { sqlSchema, onServer } = useSchemaCompletions(() => props.node.connection)

const sourceNode = computed(() =>
  props.node.sourceId ? schemaStore.nodes.find((n) => n.id === props.node.sourceId) ?? null : null,
)
const isInline = computed(() => !props.node.sourceId)
const showSql = ref(false)
const localSql = ref(props.node.sql)
let sqlTimer: ReturnType<typeof setTimeout> | null = null

function clearSqlTimer() {
  if (sqlTimer) { clearTimeout(sqlTimer); sqlTimer = null }
}

watch(() => props.node.sql, (v) => {
  if (v !== localSql.value) {
    clearSqlTimer()
    localSql.value = v
  }
})

function onSqlChange(v: string) {
  localSql.value = v
  clearSqlTimer()
  sqlTimer = setTimeout(() => {
    sqlTimer = null
    schemaStore.updateChartConfig(props.node.id, { sql: localSql.value })
  }, 300)
}

function flushSql() {
  clearSqlTimer()
  if (localSql.value !== props.node.sql) {
    schemaStore.updateChartConfig(props.node.id, { sql: localSql.value })
  }
}

// Always supply data (or null) to ChartCard so it never auto-runs SQL on mount.
const rawResult = computed(() => {
  if (props.node.sourceId) return queryResults[props.node.sourceId] ?? null
  return chartResults[props.node.id] ?? null
})

const chartData = computed<ChartResult | null>(() => {
  const r = rawResult.value
  if (!r || r.isRunning || r.error) return null
  return {
    columns: r.columns,
    rows: markRaw(r.rows),
    totalRows: r.totalRows,
    more: r.more,
    durationMs: r.durationMs,
    truncated: r.truncated,
    error: null,
    isRunning: false,
  }
})

const isRunning = computed(() => !!rawResult.value?.isRunning)
const error = computed(() => rawResult.value?.error ?? null)
const writes = computed(() => isInline.value && !!localSql.value.trim() && !isReadOnly(localSql.value))

async function run() {
  if (!isReady.value || isRunning.value) return
  if (isInline.value) flushSql()
  await runChartCard(props.node)
}

function setConnection(c: Connection | undefined) {
  schemaStore.setConnection(props.node.id, c)
}

// Track container width so ChartCard draws crisply at the document column width.
const stage = ref<HTMLElement | null>(null)
const stageWidth = ref(640)
let observer: ResizeObserver | null = null

watch(stage, (el) => {
  observer?.disconnect()
  if (!el || typeof ResizeObserver === 'undefined') return
  stageWidth.value = Math.max(280, Math.round(el.clientWidth || 640))
  observer = new ResizeObserver(([entry]) => {
    const w = Math.round(entry.contentRect.width)
    if (w > 0) stageWidth.value = Math.max(280, w)
  })
  observer.observe(el)
})

const sizedChart = computed<ChartNode>(() => ({
  ...props.node,
  x: 0,
  y: 0,
  viewMode: 'default',
  w: stageWidth.value,
  h: Math.max(200, Math.min(props.node.h ?? 240, 420)),
}))

const hasChartContent = computed(() => !!chartData.value || props.node.chartType === 'mermaid')

// ── Rename ────────────────────────────────────────────────────────────────────
const isRenaming = ref(false)
const renameValue = ref('')
const renameInputRef = ref<HTMLInputElement | null>(null)

function startRename() {
  isRenaming.value = true
  renameValue.value = props.node.name
  nextTick(() => renameInputRef.value?.select())
}

function commitRename() {
  if (!isRenaming.value) return
  const next = renameValue.value.trim()
  isRenaming.value = false
  if (next && next !== props.node.name) schemaStore.renameNode(props.node.id, next)
}

function onRenameKey(e: KeyboardEvent) {
  if (e.key === 'Enter') { e.preventDefault(); commitRename() }
  if (e.key === 'Escape') { isRenaming.value = false }
}

// ── Delete (two-click confirm) ────────────────────────────────────────────────
const deleteConfirm = ref(false)
let deleteTimer: ReturnType<typeof setTimeout> | null = null

function onDelete(e: MouseEvent) {
  if (!deleteConfirm.value) {
    deleteConfirm.value = true
    ;(e?.currentTarget as HTMLElement | null)?.focus()
    deleteTimer = setTimeout(() => { deleteConfirm.value = false }, 3000)
    return
  }
  if (deleteTimer) clearTimeout(deleteTimer)
  if (context?.view.value) context.removeFromView(props.node.id)
  else schemaStore.removeNode(props.node.id)
}

onUnmounted(() => {
  flushSql()
  observer?.disconnect()
  if (deleteTimer) clearTimeout(deleteTimer)
})
</script>

<template>
  <article class="doc-block doc-chart" :data-doc-node-id="node.id">
    <header class="doc-block-header">
      <span class="doc-accent" :style="{ background: node.color }" />
      <span class="doc-kind-badge">CHART</span>
      <input
        v-if="isRenaming"
        ref="renameInputRef"
        v-model="renameValue"
        class="doc-rename-input"
        aria-label="Chart name"
        @keydown="onRenameKey"
        @blur="commitRename"
      />
      <h3 v-else class="doc-block-title" title="Double-click to rename" @dblclick="startRename">{{ node.name }}</h3>
      <span v-if="sourceNode" class="doc-meta-chip">from {{ sourceNode.name }}</span>
      <span v-else-if="node.chartType !== 'mermaid'" class="doc-meta-chip">Inline SQL</span>
      <span class="doc-spacer" />
      <ConnectionSelect v-if="IS_DESKTOP && isInline && node.chartType !== 'mermaid'" :value="node.connection" @change="setConnection" />
      <button v-if="isInline && node.chartType !== 'mermaid'" type="button" class="doc-btn" @click="showSql = !showSql">
        {{ showSql ? 'Hide SQL' : 'SQL' }}
      </button>
      <button type="button" class="doc-btn" @click="openPanel(node.id)">Edit chart</button>
      <button type="button" class="doc-btn" @click="openPreview(node.id)">Preview</button>
      <button
        v-if="node.chartType !== 'mermaid'"
        type="button"
        class="doc-btn primary"
        :disabled="!isReady || isRunning || (isInline && !localSql.trim())"
        @click="run"
      >
        {{ isRunning ? 'Running…' : 'Run' }}
      </button>
      <button
        type="button"
        class="doc-btn danger"
        :class="{ confirming: deleteConfirm }"
        :title="deleteConfirm ? 'Click again to delete' : context?.view.value ? 'Remove from this view' : 'Delete chart'"
        @keydown.escape.stop="deleteConfirm = false"
        @click="onDelete"
      >
        {{ deleteConfirm ? (context?.view.value ? 'Remove?' : 'Delete?') : '✕' }}
      </button>
    </header>

    <div v-if="isInline && showSql && node.chartType !== 'mermaid'" class="doc-sql-editor" :inert="context?.editing.value === false">
      <SqlEditor
        :model-value="localSql"
        :schema="sqlSchema"
        :postgres="onServer"
        @update:model-value="onSqlChange"
        @run="run"
      />
    </div>

    <ParamInputs
      v-if="isInline && node.chartType !== 'mermaid'"
      :sql="localSql"
      :card-id="node.id"
      @change="(n, v) => setParamValue(node.id, n, v)"
      @run="run"
    />

    <div v-if="skippedWrite && writes" class="doc-notice" role="status">
      Skipped by Run all in order because this chart's SQL writes data. Use Run above to execute it explicitly.
    </div>

    <div ref="stage" class="doc-chart-stage">
      <pre v-if="error" class="doc-error">{{ error }}</pre>
      <p v-else-if="isRunning" class="doc-hint">Running…</p>
      <ChartCard
        v-else-if="hasChartContent"
        :key="node.id"
        :node="sizedChart"
        :data="chartData"
        preview
        bare
        capture
      />
      <p v-else class="doc-hint">
        {{ sourceNode ? `Not run yet — run "${sourceNode.name}" or press Run above.` : 'Not run yet — press Run or Edit chart to configure.' }}
      </p>
    </div>
  </article>
</template>

<style scoped>
.doc-chart {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  overflow: hidden;
}

.doc-block-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border);
}

.doc-accent {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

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

.doc-block-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  cursor: text;
}

.doc-rename-input {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--accent);
  border-radius: 4px;
  padding: 1px 6px;
  outline: none;
}

.doc-meta-chip {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 10px;
  color: var(--text-muted);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 1px 5px;
}

.doc-spacer { flex: 1; min-width: 8px; }

.doc-btn {
  font-size: 11px;
  padding: 3px 8px;
  border-radius: 5px;
  border: 1px solid var(--border);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
  white-space: nowrap;
}
.doc-btn:hover:not(:disabled) { color: var(--text-primary); border-color: var(--text-muted); }
.doc-btn:disabled { opacity: 0.45; cursor: default; }
.doc-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  font-weight: 600;
}
.doc-btn.danger.confirming {
  background: rgba(248, 81, 73, 0.16);
  border-color: var(--error, #f85149);
  color: var(--error, #f85149);
}

.doc-sql-editor {
  min-height: 64px;
  max-height: 220px;
  overflow: auto;
  border-bottom: 1px solid var(--border);
  background: var(--surface-0);
}

.doc-notice {
  padding: 6px 10px;
  font-size: 11.5px;
  color: var(--warning, #d29922);
  background: rgba(210, 153, 34, 0.08);
  border-bottom: 1px solid rgba(210, 153, 34, 0.25);
}

.doc-chart-stage {
  background: var(--surface-0);
  position: relative;
  min-height: 60px;
}

.doc-chart-stage :deep(.chart-card.bare) {
  position: relative !important;
  left: 0 !important;
  top: 0 !important;
  width: 100% !important;
  box-shadow: none;
  border: none;
  border-radius: 0;
}

.doc-error {
  margin: 0;
  padding: 10px 12px;
  font-size: 12px;
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--error, #f85149);
  white-space: pre-wrap;
}

.doc-hint {
  margin: 0;
  padding: 16px 12px;
  font-size: 12px;
  color: var(--text-muted);
}
</style>
