<script setup lang="ts">
import { paneParams } from '../../composables/useParams'
import type { Connection } from '../../lib/connection'
import AppSelect from '../AppSelect.vue'
import * as Plot from '@observablehq/plot'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { bandAxisFit, withDateColumn } from '../../lib/chartData'
import { paneState, useExplore } from '../../composables/useExplore'

const props = defineProps<{ id: string; sources: { id: string; label: string }[]; readonly?: boolean }>()
const emit = defineEmits<{ create: [chart: { sql: string; connection?: Connection; paramsFrom?: string; chartType: string; xColumn: string; yColumn: string }] }>()

const { results } = useExplore()
const state = computed(() => paneState(props.id))
const TYPES = [['barY', 'Bar'], ['lineY', 'Line'], ['dot', 'Scatter'], ['areaY', 'Area']] as const

const source = computed(() => props.sources.find((s) => s.id === state.value.source)?.id ?? props.sources[0]?.id ?? '')
const result = computed(() => results[source.value])
const chartType = computed(() => state.value.chartType ?? 'barY')
// Until columns are chosen, the first two of the result.
const x = computed(() => (result.value?.columns.includes(state.value.x ?? '') ? state.value.x! : result.value?.columns[0] ?? ''))
const y = computed(() => (result.value?.columns.includes(state.value.y ?? '') ? state.value.y! : result.value?.columns[1] ?? ''))

// A query run against a connection has bare table names a canvas card can't use.

const host = ref<HTMLElement | null>(null)

function draw() {
  const el = host.value
  if (!el) return
  el.replaceChildren()
  const data = result.value
  if (!data?.rows.length || !x.value || !y.value) return
  const { clientWidth: width, clientHeight: height } = el
  if (width < 80 || height < 60) return
  try {
    const continuous = chartType.value !== 'barY'
    const rows = continuous ? withDateColumn(data.rows as Record<string, unknown>[], x.value) : (data.rows as Record<string, unknown>[])
    const fit = continuous ? null : bandAxisFit(rows.map((r) => r[x.value]), width - 50)
    const channels = { x: x.value, y: y.value }
    const mark = chartType.value === 'lineY' ? Plot.lineY(rows, { ...channels, stroke: '#18b569' })
      : chartType.value === 'areaY' ? Plot.areaY(rows, { ...channels, fill: '#18b569', fillOpacity: 0.4 })
      : chartType.value === 'dot' ? Plot.dot(rows, { ...channels, fill: '#18b569' })
      : Plot.barY(rows, { ...channels, fill: '#18b569' })
    el.append(Plot.plot({
      width, height, marginLeft: 50, marginBottom: fit?.marginBottom ?? 46,
      style: { background: 'none', color: '#8b949e', fontSize: '10px', overflow: 'visible' },
      ...(fit ? { x: { type: 'band' as const, tickRotate: fit.tickRotate, tickFormat: fit.tickFormat } } : {}),
      marks: [mark],
    }))
  } catch {
    el.textContent = 'These columns can’t be charted this way.'
  }
}

let observer: ResizeObserver | null = null
onMounted(() => {
  if (typeof ResizeObserver !== 'undefined' && host.value) {
    observer = new ResizeObserver(draw)
    observer.observe(host.value)
  }
  draw()
})
onUnmounted(() => observer?.disconnect())
watch([result, chartType, x, y], () => nextTick(draw))

function addToCanvas() {
  const sql = paneState(source.value).sql ?? ''
  emit('create', { sql, connection: paneState(source.value).target, paramsFrom: paneParams(source.value), chartType: chartType.value, xColumn: x.value, yColumn: y.value })
}
</script>

<template>
  <div class="chart-pane">
    <div v-if="!readonly" class="bar">
      <AppSelect :value="source" aria-label="Data from" @change="state.source = ($event.target as HTMLSelectElement).value">
        <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.label }}</option>
      </AppSelect>
      <AppSelect :value="chartType" aria-label="Chart type" @change="state.chartType = ($event.target as HTMLSelectElement).value">
        <option v-for="[value, label] in TYPES" :key="value" :value="value">{{ label }}</option>
      </AppSelect>
      <template v-if="result">
        <AppSelect :value="x" aria-label="X column" @change="state.x = ($event.target as HTMLSelectElement).value">
          <option v-for="c in result.columns" :key="c" :value="c">x: {{ c }}</option>
        </AppSelect>
        <AppSelect :value="y" aria-label="Y column" @change="state.y = ($event.target as HTMLSelectElement).value">
          <option v-for="c in result.columns" :key="c" :value="c">y: {{ c }}</option>
        </AppSelect>
      </template>
      <span class="spacer" />
      <button class="pane-btn" :disabled="!result" @click="addToCanvas">Add to canvas</button>
    </div>
    <p v-if="!sources.length" class="hint">Add a query pane to chart its results.</p>
    <p v-else-if="!result" class="hint">Run {{ sources.find((s) => s.id === source)?.label }} to chart its results.</p>
    <div ref="host" class="plot" />
  </div>
</template>

<style scoped>
.chart-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; padding: 4px 8px; border-bottom: 1px solid var(--border); }
.app-select { max-width: 140px; font-size: 11.5px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; padding: 2px 4px; }
.spacer { flex: 1; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
.plot { flex: 1; min-height: 0; margin: 8px; overflow: hidden; font-size: 12px; color: var(--text-muted); }
</style>
