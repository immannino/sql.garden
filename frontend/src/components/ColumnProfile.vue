<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useDuckDB } from '../composables/useDuckDB'
import {
  buildProfileQueries,
  formatBinEdge,
  formatBinRange,
  formatNumber,
  formatPercent,
  parseHistogram,
  parseSummary,
  parseTopValues,
  type ColumnProfileData,
  type HistogramBin,
} from '../lib/columnProfile'

const props = defineProps<{
  table: string
  column: string
  type?: string
  x: number
  y: number
}>()

const emit = defineEmits<{ close: [] }>()

const { query, getTableInfo } = useDuckDB()

const POP_W = 304
const POP_H = 420
const PAD = 8

const pos = computed(() => ({
  left: Math.max(PAD, Math.min(props.x, window.innerWidth - POP_W - PAD)),
  top: Math.max(PAD, Math.min(props.y, window.innerHeight - POP_H - PAD)),
}))

const root = ref<HTMLElement | null>(null)
const loading = ref(true)
const error = ref('')
const resolvedType = ref(props.type ?? '')
const profile = ref<ColumnProfileData | null>(null)

let seq = 0
let unmounted = false

async function load() {
  const run = ++seq
  loading.value = true
  error.value = ''
  profile.value = null
  try {
    let colType = props.type ?? ''
    if (!colType && typeof getTableInfo === 'function') {
      const cols = await getTableInfo(props.table)
      if (unmounted || run !== seq) return
      const match = cols.find((c) => c.name.toLowerCase() === props.column.toLowerCase())
      colType = match?.type ?? ''
    }
    resolvedType.value = colType

    const queries = buildProfileQueries(props.table, props.column, colType)
    const [summaryRes, topRes, histRes] = await Promise.all([
      query(queries.summarySql),
      query(queries.topValuesSql),
      queries.histogramSql ? query(queries.histogramSql) : Promise.resolve(null),
    ])
    if (unmounted || run !== seq) return

    profile.value = {
      kind: queries.kind,
      isTimestamp: queries.isTimestamp,
      summary: parseSummary(summaryRes.rows, queries.kind),
      topValues: parseTopValues(topRes.rows),
      histogram: histRes ? parseHistogram(histRes.rows) : [],
    }
  } catch (e) {
    if (unmounted || run !== seq) return
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (!unmounted && run === seq) loading.value = false
  }
}

watch(() => [props.table, props.column, props.type] as const, () => { void load() }, { immediate: true })

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    e.preventDefault()
    emit('close')
  }
}

function onOutside(e: MouseEvent) {
  if (root.value?.contains(e.target as Node)) return
  emit('close')
}

onMounted(() => {
  window.addEventListener('keydown', onKey, true)
  window.addEventListener('mousedown', onOutside, true)
})

onBeforeUnmount(() => {
  unmounted = true
  ++seq
  window.removeEventListener('keydown', onKey, true)
  window.removeEventListener('mousedown', onOutside, true)
})

const histMax = computed(() => Math.max(1, ...(profile.value?.histogram.map((b) => b.count) ?? [0])))
const histSpan = computed(() => {
  const h = profile.value?.histogram
  return h && h.length ? h[h.length - 1].hi - h[0].lo : 0
})
const histMinLabel = computed(() => {
  const p = profile.value
  if (!p || !p.histogram.length) return ''
  return formatBinEdge(p.histogram[0].lo, p.kind, p.isTimestamp, histSpan.value)
})
const histMaxLabel = computed(() => {
  const p = profile.value
  if (!p || !p.histogram.length) return ''
  return formatBinEdge(p.histogram[p.histogram.length - 1].hi, p.kind, p.isTimestamp, histSpan.value)
})
const topMax = computed(() => Math.max(1, ...(profile.value?.topValues.map((v) => v.count) ?? [0])))

const meanText = computed(() => {
  const m = profile.value?.summary.mean
  return m === null || m === undefined ? '—' : formatNumber(m)
})

function barHeight(count: number): string {
  if (count <= 0) return '0%'
  return `${Math.max(4, Math.round((count / histMax.value) * 100))}%`
}

function binTitle(bin: HistogramBin): string {
  const p = profile.value
  if (!p) return ''
  const range = formatBinRange(bin, p.kind, p.isTimestamp, histSpan.value)
  const unit = bin.count === 1 ? 'row' : 'rows'
  return `${range}: ${bin.count.toLocaleString()} ${unit}`
}

function topBarWidth(count: number): string {
  if (count <= 0) return '0%'
  return `${Math.max(2, Math.round((count / topMax.value) * 100))}%`
}
</script>

<template>
  <Teleport to="body">
    <div
      ref="root"
      class="column-profile"
      role="dialog"
      :aria-label="`Profile for ${column}`"
      :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
      @mousedown.stop
      @click.stop
      @dblclick.stop
      @contextmenu.prevent.stop
      @wheel.stop
    >
      <div class="cp-header">
        <div class="cp-title-wrap">
          <span class="cp-col" :title="column">{{ column }}</span>
          <span v-if="resolvedType" class="cp-type">{{ resolvedType }}</span>
        </div>
        <button class="cp-close" type="button" aria-label="Close profile" title="Close (Esc)" @click="emit('close')">×</button>
      </div>

      <div v-if="loading" class="cp-status" role="status">Profiling column…</div>
      <div v-else-if="error" class="cp-error" role="alert">{{ error }}</div>
      <div v-else-if="profile" class="cp-body">
        <dl class="cp-stats">
          <div class="cp-stat">
            <dt>Rows</dt>
            <dd>{{ profile.summary.totalRows.toLocaleString() }}</dd>
          </div>
          <div class="cp-stat">
            <dt>Nulls</dt>
            <dd>
              {{ profile.summary.nullCount.toLocaleString() }}
              <span class="cp-muted">({{ formatPercent(profile.summary.nullCount, profile.summary.totalRows) }})</span>
            </dd>
          </div>
          <div class="cp-stat">
            <dt>Distinct</dt>
            <dd>{{ profile.summary.distinctCount.toLocaleString() }}</dd>
          </div>
          <div class="cp-stat">
            <dt>Min</dt>
            <dd class="cp-mono" :title="profile.summary.min ?? undefined">{{ profile.summary.min ?? '—' }}</dd>
          </div>
          <div class="cp-stat">
            <dt>Max</dt>
            <dd class="cp-mono" :title="profile.summary.max ?? undefined">{{ profile.summary.max ?? '—' }}</dd>
          </div>
          <div v-if="profile.kind === 'number'" class="cp-stat">
            <dt>Mean</dt>
            <dd class="cp-mono" :title="profile.summary.mean !== null ? String(profile.summary.mean) : undefined">{{ meanText }}</dd>
          </div>
        </dl>

        <section v-if="profile.histogram.length" class="cp-section">
          <div class="cp-section-title">Distribution</div>
          <div class="cp-hist" role="img" :aria-label="`Histogram for ${column}`">
            <div
              v-for="bin in profile.histogram"
              :key="bin.bucket"
              class="cp-bar-slot"
              :title="binTitle(bin)"
            >
              <div class="cp-bar" :style="{ height: barHeight(bin.count) }" />
            </div>
          </div>
          <div class="cp-hist-axis">
            <span :title="histMinLabel">{{ histMinLabel }}</span>
            <span :title="histMaxLabel">{{ histMaxLabel }}</span>
          </div>
        </section>

        <section class="cp-section">
          <div class="cp-section-title">Top values</div>
          <ul v-if="profile.topValues.length" class="cp-top">
            <li v-for="(item, idx) in profile.topValues" :key="idx" class="cp-top-row">
              <div class="cp-top-fill" :style="{ width: topBarWidth(item.count) }" />
              <span class="cp-top-val" :class="{ 'cp-empty': item.value === '' }" :title="item.value">
                {{ item.value === '' ? '(empty)' : item.value }}
              </span>
              <span class="cp-top-count">{{ item.count.toLocaleString() }}</span>
            </li>
          </ul>
          <p v-else class="cp-empty-note">No non-null values</p>
        </section>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.column-profile {
  position: fixed;
  z-index: 1000;
  width: 304px;
  max-height: min(460px, calc(100vh - 16px));
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.35);
  font-family: var(--font-sans);
  font-size: 12px;
  color: var(--text-primary);
  overflow: hidden;
  user-select: text;
}

.cp-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
  flex-shrink: 0;
}

.cp-title-wrap {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.cp-col {
  font-family: var(--font-mono);
  font-weight: 600;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cp-type {
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-muted);
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 0 4px;
  flex-shrink: 0;
}

.cp-close {
  border: none;
  background: none;
  color: var(--text-muted);
  font-size: 16px;
  line-height: 1;
  padding: 0 4px;
  border-radius: 4px;
  cursor: pointer;
  flex-shrink: 0;
}
.cp-close:hover { background: var(--surface-3); color: var(--text-primary); }

.cp-status {
  padding: 16px 12px;
  color: var(--text-muted);
  font-size: 11.5px;
}

.cp-error {
  padding: 10px 12px;
  color: var(--error, #f85149);
  font-size: 11.5px;
  white-space: pre-wrap;
  word-break: break-word;
}

.cp-body {
  overflow-y: auto;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.cp-stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 10px;
  margin: 0;
}

.cp-stat {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.cp-stat dt {
  font-size: 10px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--text-muted);
}

.cp-stat dd {
  margin: 0;
  font-size: 12px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cp-mono { font-family: var(--font-mono); font-size: 11.5px; }
.cp-muted { color: var(--text-muted); font-weight: 400; font-size: 11px; }

.cp-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.cp-section-title {
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--text-muted);
}

.cp-hist {
  display: flex;
  align-items: flex-end;
  gap: 2px;
  height: 56px;
  padding: 4px 2px 0;
  border-bottom: 1px solid var(--border);
}

.cp-bar-slot {
  flex: 1;
  height: 100%;
  display: flex;
  align-items: flex-end;
  min-width: 0;
}

.cp-bar {
  width: 100%;
  background: var(--accent);
  border-radius: 2px 2px 0 0;
  opacity: 0.85;
  transition: opacity 0.1s;
}
.cp-bar-slot:hover .cp-bar { opacity: 1; }

.cp-hist-axis {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-muted);
}
.cp-hist-axis span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cp-top {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.cp-top-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 2px 6px;
  border-radius: 4px;
  overflow: hidden;
}

.cp-top-fill {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--accent);
  opacity: 0.14;
  pointer-events: none;
}

.cp-top-val {
  position: relative;
  font-family: var(--font-mono);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

.cp-top-val.cp-empty {
  font-style: italic;
  color: var(--text-muted);
}

.cp-top-count {
  position: relative;
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-secondary);
  flex-shrink: 0;
}

.cp-empty-note {
  margin: 0;
  font-size: 11px;
  color: var(--text-muted);
  font-style: italic;
}
</style>
