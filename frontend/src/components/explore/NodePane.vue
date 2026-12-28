<script setup lang="ts">
import { rowCountLabel } from '../../lib/rows'
import { formatDuration } from '../../lib/duration'
// A canvas card in a pane. It is the same card, not a copy: results are shared
// with the canvas, and editing it here edits it there.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import AppSelect from '../AppSelect.vue'
import ChartCard from '../ChartCard.vue'
import ChartDrilldown from './ChartDrilldown.vue'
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
import { useSchemaStore, type ChartNode, type QueryNode } from '../../stores/schema'
import type { Connection } from '../../lib/connection'

const props = defineProps<{ id: string; readonly?: boolean; tabFilters?: TabFilter[] }>()
const emit = defineEmits<{ 'filter-tab': [values: Record<string, string>] }>()

const schemaStore = useSchemaStore()
const { results } = useQueryResults()
const { openPreview } = useChartPanel()
const { isAppReady } = useAppReady()
const { every, tabEvery, nodeResults, runNodePane, tabOf } = useExplore()

const choices = computed(() => schemaStore.nodes.filter((n): n is QueryNode | ChartNode => n.kind === 'query' || n.kind === 'chart'))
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

const cell = (v: unknown) => (v === null || v === undefined ? 'NULL' : typeof v === 'object' ? JSON.stringify(v) : String(v))
</script>

<template>
  <div class="node-pane">
    <div class="bar">
      <AppSelect v-if="!readonly" :value="nodeId ?? ''" aria-label="Canvas card" @change="paneState(id).nodeId = ($event.target as HTMLSelectElement).value">
        <option value="" disabled>Choose a card…</option>
        <option v-for="n in choices" :key="n.id" :value="n.id">{{ n.name }} ({{ n.kind }})</option>
      </AppSelect>
      <button v-if="node" class="pane-btn" @click="refresh">Refresh</button>
      <button v-if="!readonly && node?.kind === 'chart'" class="pane-btn" @click="openPreview(node.id)">Edit chart</button>
      <span v-if="result && !result.error && !result.isRunning" class="meta">{{ rowCountLabel(result.totalRows ?? result.rows.length, result.more) }} {{ (result.totalRows ?? result.rows.length) === 1 ? 'row' : 'rows' }}<template v-if="result.durationMs !== undefined"> · {{ formatDuration(result.durationMs) }}</template></span>
    </div>

    <p v-if="elsewhere" class="hint">This card is on the canvas “{{ elsewhere }}”. Switch to that tab, then come back.</p>
    <p v-else-if="nodeId && !node" class="hint">That card was deleted.</p>
    <p v-else-if="!node" class="hint">{{ choices.length ? 'Choose a query or chart card from this canvas.' : 'This canvas has no query or chart cards yet.' }}</p>

    <template v-else-if="query">
      <div v-if="!readonly" class="editor"><SqlEditor :key="query.id" v-model="sql" :schema="sqlSchema" :postgres="onServer" @run="runQuery" /></div>
      <div class="results">
        <pre v-if="result?.error" class="error">{{ result.error }}</pre>
        <p v-else-if="result?.isRunning" class="hint">Running…</p>
        <table v-else-if="result?.columns.length">
          <thead><tr><th v-for="c in result.columns" :key="c">{{ c }}</th></tr></thead>
          <tbody>
            <tr v-for="(row, i) in result.rows.slice(0, SHOWN)" :key="i">
              <td v-for="c in result.columns" :key="c">{{ cell(row[c]) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <ChartDrilldown
      v-else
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
.results { flex: 1; overflow: auto; min-height: 0; }
.stage { flex: 1; min-height: 0; overflow: hidden; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
.error { margin: 0; padding: 8px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; }
table { border-collapse: collapse; font-size: 11.5px; font-family: var(--font-mono, ui-monospace, monospace); }
th, td { padding: 3px 10px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
th { position: sticky; top: 0; background: var(--surface-1); }
</style>
