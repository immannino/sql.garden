<script setup lang="ts">
import { rowCountLabel } from '../../lib/rows'
import { formatDuration } from '../../lib/duration'
// A canvas card in a pane. It is the same card, not a copy: results are shared
// with the canvas, and editing it here edits it there.
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import DocumentNoteBlock from '../document/DocumentNoteBlock.vue'
import DocumentTestBlock from '../document/DocumentTestBlock.vue'
import PracticePage from '../practice/PracticePage.vue'
import { useDuckDB } from '../../composables/useDuckDB'
import type { QueryResult } from '../../composables/useDuckDB'
import { renderMarkdown } from '../../lib/markdown'
import { orderedExercises } from '../../lib/exerciseOrder'
import AppSelect from '../AppSelect.vue'
import ChartCard from '../ChartCard.vue'
import ChartDrilldown from './ChartDrilldown.vue'
import ResultsTable from '../ResultsTable.vue'
import SqlEditor from '../SqlEditor.vue'
import { useAppReady } from '../../composables/useAppReady'
import type { ChartResult } from '../../composables/useChartResults'
import { useChartPanel } from '../../composables/useChartPanel'
import { nodePaneSource, paneState, useExplore } from '../../composables/useExplore'
import { boundSql, paramValues, tabParams } from '../../composables/useParams'
import { useQueryResults } from '../../composables/useQueryResults'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { isReadOnly } from '../../lib/sqlText'
import type { TabFilter } from '../../lib/exploreFilters'
import { useSchemaStore, type CanvasNode, type ChartNode } from '../../stores/schema'
import type { Connection } from '../../lib/connection'

const props = defineProps<{ id: string; readonly?: boolean; tabFilters?: TabFilter[] }>()
const emit = defineEmits<{ 'filter-tab': [values: Record<string, string>]; practice: [id: string] }>()

const schemaStore = useSchemaStore()
const { results } = useQueryResults()
const { openPreview } = useChartPanel()
const { isAppReady } = useAppReady()
const { every, tabEvery, nodeResults, runNodePane, tabOf } = useExplore()

// A section only holds other cards, so it has nothing to show by itself.
const choices = computed(() => schemaStore.nodes.filter((n): n is Exclude<CanvasNode, { kind: 'section' }> => n.kind !== 'section'))
const KIND_NAMES: Partial<Record<CanvasNode['kind'], string>> = { markdown: 'note', data: 'table', ingest: 'import' }
const nodeId = computed(() => paneState(props.id).nodeId)
const node = computed(() => choices.value.find((n) => n.id === nodeId.value))
const elsewhere = computed(() =>
  node.value ? '' : schemaStore.canvases.find((c) => c.nodes.some((n) => n.id === nodeId.value))?.name ?? '')

watch(nodeId, () => { delete nodeResults[props.id] })

// ── Query cards ─────────────────────────────────────────────────────────────
const query = computed(() => (node.value?.kind === 'query' ? node.value : undefined))
const paneRes = computed(() => nodeResults[props.id])
const result = computed(() => paneRes.value ?? (query.value ? results[query.value.id] : undefined))
const { sqlSchema, onServer } = useSchemaCompletions(() => query.value?.connection)
const sql = computed({
  get: () => query.value?.sql ?? '',
  set: (v: string) => { if (query.value) schemaStore.updateQuerySql(query.value.id, v) },
})
const SHOWN = 500
let lastRun = 0

// What a card reads from: its own SQL, or that of the card it charts. This runs
// it here because a canvas card that's off screen isn't mounted to do it.
const source = computed(() => nodePaneSource(nodeId.value, schemaStore.nodes))

const runQuery = () => {
  if (!query.value) return
  lastRun = Date.now()
  return runNodePane(props.id, { id: query.value.id, sql: query.value.sql, connection: query.value.connection, file: query.value.file })
}

// A query card shows its result without being asked, as it does on the canvas.
// A query file's card waits for Run. Never auto-runs tab-filtered SQL on open.
watch([() => query.value?.id, isAppReady], () => {
  if (query.value && !query.value.file && isReadOnly(query.value.sql) && isAppReady.value && !results[query.value.id]) {
    lastRun = Date.now()
    void runNodePane(
      props.id,
      { id: query.value.id, sql: query.value.sql, connection: query.value.connection, file: query.value.file },
      { useTabOverrides: false },
    )
  }
}, { immediate: true })

/** Runs the card again. */
async function refresh() {
  const src = source.value
  if (!src) return
  lastRun = Date.now()
  await runNodePane(props.id, src)
}

// The tab's re-run setting applies to cards too, for reads.
let clock: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  lastRun = Date.now()
  clock = setInterval(() => {
    const seconds = every[props.id] ?? tabEvery.value
    const src = source.value
    const waiting = src?.file && !results[src.id] && !nodeResults[props.id] // not run yet, so not ours to start
    if (seconds && !waiting && !document.hidden && Date.now() - lastRun >= seconds * 1000 && isReadOnly(src?.sql ?? '')) refresh()
  }, 1000)
})

// ── Table cards ─────────────────────────────────────────────────────────────
const table = computed(() => (node.value?.kind === 'table' || node.value?.kind === 'data' ? node.value : undefined))
const tableResult = shallowRef<QueryResult>()
const tableError = ref('')
async function loadTable() {
  const name = table.value?.name
  tableError.value = ''
  if (!name || !isAppReady.value) { tableResult.value = undefined; return }
  try {
    const r = await useDuckDB().queryPreview(`SELECT * FROM "${name.replace(/"/g, '""')}"`)
    if (table.value?.name === name) tableResult.value = r
  } catch (e) {
    tableResult.value = undefined
    tableError.value = e instanceof Error ? e.message : String(e)
  }
}
watch([() => table.value?.name, isAppReady, () => schemaStore.reloadGeneration], loadTable, { immediate: true })

const exercisePosition = computed(() => {
  const all = orderedExercises(schemaStore.nodes)
  return `${all.findIndex((n) => n.id === nodeId.value) + 1} of ${all.length}`
})

// ── Chart cards ─────────────────────────────────────────────────────────────
// The real chart card, drawn read-only at the pane's size.
// The chart areas add up to this much padding to the height they're given.
const AREA_PADDING = 36
const stage = ref<HTMLElement | null>(null)
const size = ref({ w: 0, h: 0 })
let observer: ResizeObserver | null = null
watch(stage, (el) => {
  observer?.disconnect()
  if (!el || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(([entry]) => { size.value = { w: entry.contentRect.width, h: entry.contentRect.height } })
  observer.observe(el)
})
const chart = computed<ChartNode | undefined>(() =>
  node.value?.kind === 'chart' && size.value.w
    ? { ...node.value, x: 0, y: 0, viewMode: 'default', w: Math.max(240, size.value.w), h: Math.max(100, size.value.h - AREA_PADDING) }
    : undefined)
const paneChartData = computed<ChartResult | undefined>(() => {
  const r = paneRes.value
  return r ? { columns: r.columns, rows: r.rows, totalRows: r.totalRows, more: r.more, durationMs: r.durationMs, truncated: r.truncated, error: r.error, isRunning: r.isRunning } : undefined
})

onUnmounted(() => { clearInterval(clock); observer?.disconnect() })

const drill = ref<InstanceType<typeof ChartDrilldown> | null>(null)
function resolveDrillSource(): { sql: string; connection?: Connection } | null {
  const src = source.value
  if (!src || !src.sql.trim()) return null
  // A filtered chart's rows come from the same filtered SQL.
  const overrides = paneRes.value ? paramValues(tabParams(tabOf(props.id))) : undefined
  return { sql: boundSql(src, src.sql, overrides), connection: src.connection }
}

/** The card's SQL with its variables filled in, for copying a pivot of it. */
const copySql = computed(() => {
  const src = source.value
  if (!src) return ''
  try { return boundSql(src, src.sql) } catch { return src.sql }
})
</script>

<template>
  <div class="node-pane">
    <div class="bar">
      <AppSelect v-if="!readonly" :value="nodeId ?? ''" aria-label="Canvas card" @change="paneState(id).nodeId = ($event.target as HTMLSelectElement).value">
        <option value="" disabled>Choose a card…</option>
        <option v-for="n in choices" :key="n.id" :value="n.id">{{ n.name }} ({{ KIND_NAMES[n.kind] ?? n.kind }})</option>
      </AppSelect>
      <button v-if="query || node?.kind === 'chart' || table" class="pane-btn" @click="table ? loadTable() : refresh()">Refresh</button>
      <button v-if="!readonly && node?.kind === 'chart'" class="pane-btn" @click="openPreview(node.id)">Edit chart</button>
      <span v-if="result && !result.error && !result.isRunning" class="meta">{{ rowCountLabel(result.totalRows ?? result.rows.length, result.more) }} {{ (result.totalRows ?? result.rows.length) === 1 ? 'row' : 'rows' }}<template v-if="result.durationMs !== undefined"> · {{ formatDuration(result.durationMs) }}</template></span>
    </div>

    <p v-if="elsewhere" class="hint">This card is on the canvas “{{ elsewhere }}”. Switch to that tab, then come back.</p>
    <p v-else-if="nodeId && !node" class="hint">That card was deleted.</p>
    <p v-else-if="!node" class="hint">{{ choices.length ? 'Choose a card from this canvas.' : 'This canvas has no cards yet.' }}</p>

    <template v-else-if="query">
      <div v-if="!readonly" class="editor"><SqlEditor :key="query.id" v-model="sql" :schema="sqlSchema" :postgres="onServer" @run="runQuery" /></div>
      <div class="results">
        <pre v-if="result?.error" class="error">{{ result.error }}</pre>
        <p v-else-if="result?.isRunning" class="hint">Running…</p>
        <ResultsTable
          v-else-if="result?.columns.length"
          :state-key="`explore-node:${id}`"
          :columns="result.columns"
          :column-types="result.columnTypes"
          :rows="result.rows"
          :total-rows="result.totalRows"
          :more="result.more"
          :truncated="result.truncated"
          :max-display-rows="SHOWN"
          :sql="copySql"
        />
      </div>
    </template>

    <div v-else-if="node.kind === 'markdown'" class="card">
      <div v-if="readonly" class="note" v-html="renderMarkdown(node.content)" />
      <DocumentNoteBlock v-else :key="node.id" :node="node" />
    </div>

    <div v-else-if="node.kind === 'test'" class="card">
      <DocumentTestBlock :key="node.id" :node="node" />
    </div>

    <div v-else-if="node.kind === 'exercise'" class="card">
      <PracticePage :key="node.id" :node="node" :position="exercisePosition" embedded @expand="emit('practice', node.id)" />
    </div>

    <div v-else-if="table" class="results">
      <pre v-if="tableError" class="error">{{ tableError }}</pre>
      <ResultsTable
        v-else-if="tableResult"
        :state-key="`explore-node:${id}`"
        :columns="tableResult.columns"
        :column-types="tableResult.columnTypes"
        :rows="tableResult.rows"
        :total-rows="tableResult.rowCount"
        :more="tableResult.more"
        :truncated="tableResult.truncated"
        :max-display-rows="SHOWN"
      />
      <p v-else class="hint">Loading…</p>
    </div>

    <div v-else-if="node.kind === 'ingest'" class="card ingest">
      <p class="hint">Import ({{ node.mode }}) into <code>{{ node.targetTable || 'no table yet' }}</code>. Run it from its card on the canvas.</p>
      <pre>{{ node.mode === 'ingestion' ? node.url : node.sql }}</pre>
    </div>

    <ChartDrilldown
      v-else-if="node.kind === 'chart'"
      ref="drill"
      :resolve-source="resolveDrillSource"
      :tab-filters="tabFilters"
      :reset-key="`${nodeId ?? ''}:${chart?.chartType ?? ''}`"
      :state-key="`explore-node-drill:${id}`"
      @filter-tab="emit('filter-tab', $event)"
    >
      <div ref="stage" class="stage">
        <pre v-if="paneRes?.error" class="error">{{ paneRes.error }}</pre>
        <p v-else-if="paneRes?.isRunning" class="hint">Running…</p>
        <ChartCard v-else-if="chart" :key="`${chart.id}:${paneChartData ? 'f' : ''}`" :node="chart" :data="paneChartData" preview bare drillable @mark-click="drill?.open($event)" />
      </div>
    </ChartDrilldown>
  </div>
</template>

<style scoped>
.node-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 4px 8px; border-bottom: 1px solid var(--border); font-size: 12px; }
.meta { font-size: 11px; color: var(--text-muted); }
.editor { flex: 0 0 35%; min-height: 60px; overflow: hidden; border-bottom: 1px solid var(--border); }
.results { flex: 1; overflow: hidden; min-height: 0; display: flex; flex-direction: column; }
.card { flex: 1; min-height: 0; overflow: auto; padding: 8px; }
/* The pane has its own close button; a card isn't deleted from here. */
.card :deep(.doc-btn.danger) { display: none; }
.note { padding: 4px 8px; font-size: 13px; line-height: 1.55; overflow-wrap: break-word; }
.ingest pre { margin: 0; padding: 0 12px; font-size: 12px; white-space: pre-wrap; }
.stage { flex: 1; min-height: 0; overflow: hidden; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
.error { margin: 0; padding: 8px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; overflow: auto; }
</style>
