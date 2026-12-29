<script setup lang="ts">
// One card of a dashboard. It is the card itself, not a copy: what it shows is
// the canvas card's result, unless the dashboard's filters narrow it here.
import { computed, markRaw, onUnmounted, ref, watch } from 'vue'
import ChartCard from '../ChartCard.vue'
import SqlEditor from '../SqlEditor.vue'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import type { ChartResult } from '../../composables/useChartResults'
import { useChartResults } from '../../composables/useChartResults'
import { useQueryResults } from '../../composables/useQueryResults'
import { renderMarkdown } from '../../lib/markdown'
import { rowCountLabel } from '../../lib/rows'
import { useSchemaStore, type CanvasNode, type ChartNode } from '../../stores/schema'

const props = defineProps<{
  node: CanvasNode
  /** Its SQL or text can be changed here. */
  editing?: boolean
  /** This dashboard's own result, while a filter applies to the card. */
  filtered?: ChartResult
}>()
const emit = defineEmits<{ run: [] }>()

const SHOWN = 200
const schemaStore = useSchemaStore()
const { sqlSchema, onServer } = useSchemaCompletions(() => (props.node.kind === 'query' ? props.node.connection : undefined))
const { results } = useQueryResults()
const { chartResults } = useChartResults()

const result = computed<ChartResult | undefined>(() => {
  if (props.filtered) return props.filtered
  const n = props.node
  if (n.kind === 'query') return results[n.id] as ChartResult | undefined
  if (n.kind === 'chart') return (n.sourceId ? results[n.sourceId] : chartResults[n.id]) as ChartResult | undefined
  return undefined
})
// Given data (or null) so the chart never runs its own SQL.
const chartData = computed<ChartResult | null>(() => {
  const r = result.value
  return r && !r.isRunning && !r.error ? { ...r, rows: markRaw(r.rows) } : null
})

const passed = computed(() => (props.node.kind === 'test' ? props.node.history.at(-1)?.passed : undefined))
const html = computed(() => (props.node.kind === 'markdown' ? renderMarkdown(props.node.content) : ''))

const stage = ref<HTMLElement | null>(null)
const size = ref({ w: 0, h: 0 })
let observer: ResizeObserver | null = null
watch(stage, (el) => {
  observer?.disconnect()
  if (!el || typeof ResizeObserver === 'undefined') return
  size.value = { w: el.clientWidth || 320, h: el.clientHeight || 240 }
  observer = new ResizeObserver(([entry]) => { size.value = { w: entry.contentRect.width, h: entry.contentRect.height } })
  observer.observe(el)
})
onUnmounted(() => observer?.disconnect())

// The chart areas add up to this much padding to the height they're given.
const AREA_PADDING = 36
const chart = computed<ChartNode | undefined>(() =>
  props.node.kind === 'chart'
    ? { ...props.node, x: 0, y: 0, viewMode: 'default', w: Math.max(200, size.value.w || 320), h: Math.max(100, (size.value.h || 240) - AREA_PADDING) }
    : undefined)

const cell = (v: unknown) => (v === null || v === undefined ? 'NULL' : typeof v === 'object' ? JSON.stringify(v) : String(v))
</script>

<template>
  <textarea
    v-if="editing && node.kind === 'markdown'"
    class="tile-note-editor"
    :aria-label="`Text of ${node.name}`"
    :value="node.content"
    @input="schemaStore.updateMarkdownContent(node.id, ($event.target as HTMLTextAreaElement).value, true)"
    @keydown.stop
  />

  <div v-else-if="node.kind === 'markdown'" class="tile-note" v-html="html" />

  <div v-else-if="node.kind === 'test'" class="tile-test" :class="passed === undefined ? '' : passed ? 'pass' : 'fail'">
    {{ passed === undefined ? 'Not run yet' : passed ? 'Passing' : 'Failing' }}
  </div>

  <template v-else-if="node.kind === 'query'">
  <div v-if="editing" class="tile-sql" @keydown.stop>
    <SqlEditor :key="node.id" :model-value="node.sql" :schema="sqlSchema" :postgres="onServer" @update:model-value="schemaStore.updateQuerySql(node.id, $event)" @run="emit('run')" />
  </div>
  <div class="tile-table">
    <pre v-if="result?.error" class="tile-error">{{ result.error }}</pre>
    <p v-else-if="result?.isRunning" class="tile-hint">Running…</p>
    <template v-else-if="result?.columns.length">
      <table>
        <thead><tr><th v-for="c in result.columns" :key="c">{{ c }}</th></tr></thead>
        <tbody>
          <tr v-for="(row, i) in result.rows.slice(0, SHOWN)" :key="i">
            <td v-for="c in result.columns" :key="c">{{ cell(row[c]) }}</td>
          </tr>
        </tbody>
      </table>
      <p class="tile-count">{{ rowCountLabel(result.totalRows ?? result.rows.length, result.more) }} {{ (result.totalRows ?? result.rows.length) === 1 ? 'row' : 'rows' }}</p>
    </template>
    <p v-else class="tile-hint">Not run yet. <button type="button" @click="emit('run')">Run</button></p>
  </div>
  </template>

  <div v-else-if="chart" ref="stage" class="tile-chart">
    <pre v-if="result?.error" class="tile-error">{{ result.error }}</pre>
    <p v-else-if="result?.isRunning" class="tile-hint">Running…</p>
    <ChartCard v-else-if="chartData || chart.chartType === 'mermaid'" :key="chart.id" :node="chart" :data="chartData" preview bare capture />
    <p v-else class="tile-hint">Not run yet. <button type="button" @click="emit('run')">Run</button></p>
  </div>
</template>

<style scoped>
.tile-note-editor { display: block; width: 100%; min-height: 110px; box-sizing: border-box; padding: 10px 14px; font: 12.5px/1.5 var(--font-mono, ui-monospace, monospace); color: var(--text-primary); background: var(--surface-0); border: 0; outline: none; resize: vertical; }
.tile-sql { height: 120px; overflow: auto; border-bottom: 1px solid var(--border); }
.tile-note { padding: 10px 14px; font-size: 13px; line-height: 1.55; overflow-wrap: break-word; }
.tile-note :deep(h1) { font-size: 19px; margin: 0 0 8px; }
.tile-note :deep(h2) { font-size: 16px; margin: 4px 0 8px; }
.tile-note :deep(p) { margin: 0 0 6px; }
.tile-note :deep(img) { max-width: 100%; }
.tile-test { display: flex; align-items: center; justify-content: center; height: 90px; font-size: 20px; font-weight: 600; color: var(--text-muted); }
.tile-test.pass { color: var(--success, #18b569); }
.tile-test.fail { color: var(--error, #f85149); }
.tile-table { max-height: 320px; overflow: auto; }
.tile-chart { height: 260px; overflow: hidden; }
table { width: 100%; border-collapse: collapse; font-size: 11.5px; font-family: var(--font-mono, ui-monospace, monospace); }
th, td { padding: 4px 10px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
th { position: sticky; top: 0; background: var(--surface-1); }
.tile-count, .tile-hint { margin: 0; padding: 8px 12px; font-size: 11.5px; color: var(--text-muted); }
.tile-hint button { margin-left: 4px; padding: 1px 9px; font-size: 11.5px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 4px; cursor: pointer; }
.tile-error { margin: 0; padding: 10px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; }
</style>
