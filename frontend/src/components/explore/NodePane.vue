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
import { useChartResults } from '../../composables/useChartResults'
import { useChartPanel } from '../../composables/useChartPanel'
import { useDuckDB } from '../../composables/useDuckDB'
import { paneState, useExplore } from '../../composables/useExplore'
import { useQueryResults } from '../../composables/useQueryResults'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { boundSql } from '../../composables/useParams'
import { connectionKey, type Connection } from '../../lib/connection'
import { isReadOnly } from '../../lib/sqlText'
import { useSchemaStore, type ChartNode, type QueryNode } from '../../stores/schema'

const props = defineProps<{ id: string; readonly?: boolean }>()

const schemaStore = useSchemaStore()
const { queryPreview } = useDuckDB()
const { results, setResult } = useQueryResults()
const { openPreview } = useChartPanel()
const { setChartResult } = useChartResults()
const { isAppReady } = useAppReady()
const { every, tabEvery } = useExplore()

const choices = computed(() => schemaStore.nodes.filter((n): n is QueryNode | ChartNode => n.kind === 'query' || n.kind === 'chart'))
const nodeId = computed(() => paneState(props.id).nodeId)
const node = computed(() => choices.value.find((n) => n.id === nodeId.value))
const elsewhere = computed(() =>
  node.value ? '' : schemaStore.canvases.find((c) => c.nodes.some((n) => n.id === nodeId.value))?.name ?? '')

// ── Query cards ─────────────────────────────────────────────────────────────
const query = computed(() => (node.value?.kind === 'query' ? node.value : undefined))
const result = computed(() => (query.value ? results[query.value.id] : undefined))
const { sqlSchema, onServer } = useSchemaCompletions(() => query.value?.connection)
const sql = computed({
  get: () => query.value?.sql ?? '',
  set: (v: string) => { if (query.value) schemaStore.updateQuerySql(query.value.id, v) },
})
const SHOWN = 500
let lastRun = 0

type Runnable = { id: string; sql: string; connection?: Connection }

/** Runs a card's SQL where the card says, and shares the result under its id, as the canvas does. */
async function load(card: Runnable) {
  const { id } = card
  if (!card.sql.trim() || results[id]?.isRunning) return
  lastRun = Date.now()
  setResult(id, { columns: [], rows: [], error: null, isRunning: true })
  try {
    const r = await queryPreview(boundSql(card), undefined, card.connection)
    setResult(id, { columns: r.columns, columnTypes: r.columnTypes, rows: r.rows, totalRows: r.rowCount, more: r.more, durationMs: r.durationMs, truncated: r.truncated, error: null, isRunning: false })
  } catch (e) {
    setResult(id, { columns: [], rows: [], error: e instanceof Error ? e.message : String(e), isRunning: false })
  }
}
const runQuery = () => (query.value ? load(query.value) : undefined)

// A query card shows its result without being asked, as it does on the canvas.
// A query file's card waits for Run.
watch([() => query.value?.id, isAppReady], () => {
  if (query.value && !query.value.file && isAppReady.value && !results[query.value.id]) runQuery()
}, { immediate: true })

// What a card reads from: its own SQL, or that of the card it charts. This runs
// it here because a canvas card that's off screen isn't mounted to do it.
const source = computed<(Runnable & { inline?: boolean; file?: string }) | undefined>(() => {
  const n = node.value
  if (!n) return
  if (n.kind === 'query') return n
  if (!n.sourceId) return { id: n.id, sql: n.sql, connection: n.connection, inline: true }
  const s = schemaStore.nodes.find((x) => x.id === n.sourceId)
  if (s?.kind === 'query') return s
  if (s?.kind === 'data') return { id: s.id, sql: `SELECT * FROM "${s.name.replace(/"/g, '""')}"` }
})

/** Runs the card again. */
async function refresh() {
  const src = source.value
  if (!src) return
  if (!src.inline) return load(src)
  if (!src.sql.trim()) return
  lastRun = Date.now()
  try {
    const r = await queryPreview(boundSql(src), undefined, src.connection)
    setChartResult(src.id, { columns: r.columns, rows: r.rows, totalRows: r.rowCount, more: r.more, durationMs: r.durationMs, truncated: r.truncated, error: null, isRunning: false, sql: `${connectionKey(src.connection)}\n${src.sql.trim()}` })
  } catch (e) {
    setChartResult(src.id, { columns: [], rows: [], error: e instanceof Error ? e.message : String(e), isRunning: false })
  }
}

// The tab's re-run setting applies to cards too, for reads.
let clock: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  lastRun = Date.now()
  clock = setInterval(() => {
    const seconds = every[props.id] ?? tabEvery.value
    const src = source.value
    const waiting = src?.file && !results[src.id] // not run yet, so not ours to start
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

onUnmounted(() => { clearInterval(clock); observer?.disconnect() })

const drill = ref<InstanceType<typeof ChartDrilldown> | null>(null)
function resolveDrillSource(): { sql: string; connection?: Connection } | null {
  const src = source.value
  if (!src || !src.sql.trim()) return null
  return { sql: boundSql(src), connection: src.connection }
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
      :reset-key="`${nodeId ?? ''}:${chart?.chartType ?? ''}`"
      :state-key="`explore-node-drill:${id}`"
    >
      <div ref="stage" class="stage">
        <ChartCard v-if="chart" :key="chart.id" :node="chart" preview bare drillable @mark-click="drill?.open($event)" />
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
