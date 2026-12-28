<script setup lang="ts">
// A query pane's result as a chart: the canvas's own card and settings, on a
// draft kept with the pane.
import { computed, markRaw, onUnmounted, ref, watch } from 'vue'
import AppSelect from '../AppSelect.vue'
import ChartCard from '../ChartCard.vue'
import ChartPropertiesPanel from '../ChartPropertiesPanel.vue'
import ChartDrilldown from './ChartDrilldown.vue'
import { boundSql, paneParams } from '../../composables/useParams'
import { paneState, useExplore } from '../../composables/useExplore'
import type { ChartResult } from '../../composables/useChartResults'
import type { Connection } from '../../lib/connection'
import { displayOf, type ChartDisplay } from '../../lib/chartConfig'
import type { TabFilter } from '../../lib/exploreFilters'
import type { ChartNode } from '../../stores/schema'

const props = defineProps<{
  id: string
  sources: { id: string; label: string }[]
  readonly?: boolean
  tabFilters?: TabFilter[]
}>()
const emit = defineEmits<{
  create: [chart: { sql: string; connection?: Connection; paramsFrom?: string; display: ChartDisplay }]
  'filter-tab': [values: Record<string, string>]
}>()

const { results, runs } = useExplore()
const state = computed(() => paneState(props.id))
const source = computed(() => props.sources.find((s) => s.id === state.value.source)?.id ?? props.sources[0]?.id ?? '')
const sourceLabel = computed(() => props.sources.find((s) => s.id === source.value)?.label ?? '')

const data = computed<ChartResult | null>(() => {
  const r = results[source.value]
  return r ? { columns: r.columns, rows: markRaw(r.rows as Record<string, unknown>[]), totalRows: r.rowCount, more: r.more, durationMs: r.durationMs, truncated: r.truncated, error: null, isRunning: false } : null
})

watch(state, (s) => {
  s.chart ??= {
    kind: 'chart', id: `explore_${props.id}`, name: 'chart', x: 0, y: 0, sourceId: null, sql: '', color: '#18b569',
    chartType: (s.chartType ?? 'barY') as ChartNode['chartType'], xColumn: s.x ?? '', yColumn: s.y ?? '',
  }
}, { immediate: true })
const chart = computed(() => state.value.chart!)

// Until columns are chosen, or when a new result lacks them, the first two.
watch([() => data.value?.columns, chart], ([columns, c]) => {
  if (!columns?.length) return
  if (!columns.includes(c.xColumn)) c.xColumn = columns[0]
  if (!columns.includes(c.yColumn)) c.yColumn = columns[1] ?? columns[0]
}, { immediate: true })

// The types drawn from an x and a y column, which get pickers in the bar.
const XY = ['barY', 'barX', 'lineY', 'areaY', 'dot', 'cell', 'boxplot', 'waterfall', 'heatmap']
const TYPES: [ChartNode['chartType'], string][] = [
  ['barY', 'Bar'], ['barX', 'Bar (horizontal)'], ['lineY', 'Line'], ['areaY', 'Area'], ['dot', 'Scatter'], ['cell', 'Cell'],
  ['pie', 'Pie'], ['donut', 'Donut'], ['histogram', 'Histogram'], ['boxplot', 'Box plot'], ['sankey', 'Sankey'],
  ['waterfall', 'Waterfall'], ['heatmap', 'Heatmap'], ['scatter-matrix', 'Matrix'], ['number', 'Number'],
  ['boolean', 'Badge'], ['conditional', 'Status'], ['mermaid', 'Mermaid'], ['table', 'Table'],
]

// The card is drawn at the size of the space left for it. Its chart areas add
// up to this much padding to the height they're given.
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
onUnmounted(() => observer?.disconnect())

const shown = computed<ChartNode>(() => ({
  ...chart.value,
  name: sourceLabel.value,
  viewMode: 'default',
  w: Math.max(240, size.value.w),
  h: Math.max(100, size.value.h - AREA_PADDING),
}))

const settings = ref(false)
const drill = ref<InstanceType<typeof ChartDrilldown> | null>(null)

function resolveDrillSource(): { sql: string; connection?: Connection } | null {
  const srcId = source.value
  if (!srcId) return null
  const last = runs[srcId]?.last
  if (last?.sql) return { sql: last.sql, connection: last.target }
  const s = paneState(srcId)
  const raw = s.sql?.trim() ?? ''
  if (!raw) return null
  return { sql: boundSql({ id: paneParams(srcId), sql: raw, connection: s.target }), connection: s.target }
}

function addToCanvas() {
  const sql = paneState(source.value).sql ?? ''
  emit('create', { sql, connection: paneState(source.value).target, paramsFrom: paneParams(source.value), display: displayOf(chart.value) })
}
</script>

<template>
  <div class="chart-pane">
    <div v-if="!readonly" class="bar">
      <AppSelect :value="source" aria-label="Data from" @change="state.source = ($event.target as HTMLSelectElement).value">
        <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.label }}</option>
      </AppSelect>
      <AppSelect :value="chart.chartType" aria-label="Chart type" @change="chart.chartType = ($event.target as HTMLSelectElement).value as ChartNode['chartType']">
        <option v-for="[value, label] in TYPES" :key="value" :value="value">{{ label }}</option>
      </AppSelect>
      <template v-if="data && XY.includes(chart.chartType)">
        <AppSelect :value="chart.xColumn" aria-label="X column" @change="chart.xColumn = ($event.target as HTMLSelectElement).value">
          <option v-for="c in data.columns" :key="c" :value="c">x: {{ c }}</option>
        </AppSelect>
        <AppSelect :value="chart.yColumn" aria-label="Y column" @change="chart.yColumn = ($event.target as HTMLSelectElement).value">
          <option v-for="c in data.columns" :key="c" :value="c">y: {{ c }}</option>
        </AppSelect>
      </template>
      <span class="spacer" />
      <button class="pane-btn" :aria-pressed="settings" @click="settings = !settings">Settings</button>
      <button class="pane-btn" :disabled="!data" @click="addToCanvas">Add to canvas</button>
    </div>
    <p v-if="!sources.length" class="hint">Add a query pane to chart its results.</p>
    <p v-else-if="!data && chart.chartType !== 'mermaid'" class="hint">Run {{ sourceLabel }} to chart its results.</p>
    <div class="body">
      <aside v-if="settings && !readonly" class="settings">
        <ChartPropertiesPanel :draft="chart" :data="data" embedded />
      </aside>
      <ChartDrilldown
        ref="drill"
        :resolve-source="resolveDrillSource"
        :tab-filters="tabFilters"
        :reset-key="`${source}:${chart.chartType}`"
        :state-key="`explore-drill:${id}`"
        @filter-tab="emit('filter-tab', $event)"
      >
        <div ref="stage" class="stage">
          <ChartCard
            v-if="size.w && (data || chart.chartType === 'mermaid')"
            :node="shown"
            :data="data"
            preview
            bare
            drillable
            @mark-click="drill?.open($event)"
          />
        </div>
      </ChartDrilldown>
    </div>
  </div>
</template>

<style scoped>
.chart-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; padding: 4px 8px; border-bottom: 1px solid var(--border); }
.app-select { max-width: 140px; font-size: 11.5px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; padding: 2px 4px; }
.spacer { flex: 1; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
.body { flex: 1; min-height: 0; display: flex; }
.settings { width: 290px; max-width: 55%; flex-shrink: 0; overflow: auto; border-right: 1px solid var(--border); }
.stage { flex: 1; min-width: 0; min-height: 0; overflow: auto; }
</style>
