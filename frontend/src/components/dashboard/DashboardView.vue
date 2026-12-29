<script setup lang="ts">
// A named view as a dashboard: the canvas's cards in a grid, with filters from
// their query variables and a timer that re-runs the reads.
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import AppSelect from '../AppSelect.vue'
import ViewTitle from '../ViewTitle.vue'
import ExploreFilterBar from '../explore/ExploreFilterBar.vue'
import DashboardTile from './DashboardTile.vue'
import { useAppReady } from '../../composables/useAppReady'
import { useCardRun } from '../../composables/useCardRun'
import type { ChartResult } from '../../composables/useChartResults'
import { useChartResults } from '../../composables/useChartResults'
import { useDuckDB } from '../../composables/useDuckDB'
import { nodePaneSource } from '../../composables/useExplore'
import { boundSql, paramValues, tabParams } from '../../composables/useParams'
import { useQueryResults } from '../../composables/useQueryResults'
import { useSelection } from '../../composables/useSelection'
import { defaultWidth, ON_DASHBOARD, REFRESH_SECONDS, TILE_WIDTHS } from '../../lib/dashboard'
import { collectTabFilters } from '../../lib/exploreFilters'
import { listParams } from '../../lib/params'
import { outlineTree, type OutlineItem } from '../../lib/report'
import { isReadOnly } from '../../lib/sqlText'
import { moveInView, viewCards } from '../../lib/views'
import { useSchemaStore, type CanvasNode, type CanvasView, type TileWidth } from '../../stores/schema'

const props = defineProps<{ view: CanvasView; workspaceKey: string }>()
const emit = defineEmits<{ 'switch-canvas': []; duplicate: [id: string] }>()

const schemaStore = useSchemaStore()
const { results } = useQueryResults()
const { chartResults } = useChartResults()
const { runQueryCard, runChartCard, runTestCard } = useCardRun()
const { queryPreview } = useDuckDB()
const { isAppReady } = useAppReady()
const { selectedIds, selectNode } = useSelection()

const titleRef = ref<InstanceType<typeof ViewTitle> | null>(null)
const canvasName = computed(() => schemaStore.canvases.find((c) => c.id === schemaStore.activeCanvasId)?.name ?? 'Canvas')

const cards = computed(() => {
  const flat = (items: OutlineItem[]): CanvasNode[] => items.flatMap((i) => [i.node, ...flat(i.children)])
  return flat(outlineTree(viewCards(schemaStore.nodes, props.view), true)).filter((n) => ON_DASHBOARD.has(n.kind))
})
const addable = computed(() => schemaStore.nodes.filter((n) => ON_DASHBOARD.has(n.kind) && !props.view.cards.includes(n.id)))
const widthOf = (n: CanvasNode): TileWidth => (n.kind === 'section' ? 'full' : props.view.widths?.[n.id] ?? defaultWidth(n))

// ── Running ─────────────────────────────────────────────────────────────────
const sourceOf = (n: CanvasNode) =>
  n.kind === 'query' || n.kind === 'chart' ? nodePaneSource(n.id, schemaStore.nodes) : undefined

const filters = computed(() => collectTabFilters(cards.value.flatMap((n) => {
  const src = sourceOf(n)
  return src ? [{ paneId: n.id, sql: src.sql }] : []
})))
const values = () => paramValues(tabParams(props.view.id))
/** Whether a filter with a value applies to this SQL. */
const isFiltered = (sql: string) => listParams(sql).some((p) => (values()[p.name] ?? '') !== '')

const filtered = reactive<Record<string, ChartResult>>({})

async function runFiltered(id: string, sql: string, connection: Parameters<typeof queryPreview>[2], cardId: string) {
  filtered[id] = { columns: [], rows: [], error: null, isRunning: true }
  try {
    const r = await queryPreview(boundSql({ id: cardId, sql, connection }, sql, values()), undefined, connection)
    filtered[id] = { columns: r.columns, rows: r.rows, totalRows: r.rowCount, more: r.more, durationMs: r.durationMs, truncated: r.truncated, error: null, isRunning: false }
  } catch (e) {
    filtered[id] = { columns: [], rows: [], error: e instanceof Error ? e.message : String(e), isRunning: false }
  }
}

/** Runs one card. `asked` is a press on the card itself, which may write. */
async function runCard(n: CanvasNode, asked = false) {
  if (n.kind === 'test') {
    if (asked || isReadOnly(n.sql)) await runTestCard(n)
    return
  }
  const src = sourceOf(n)
  if (!src?.sql.trim() || (!asked && !isReadOnly(src.sql))) return
  if (filtered[n.id]?.isRunning) return
  // A filtered result stays on the dashboard rather than replacing the card's.
  if (isReadOnly(src.sql) && isFiltered(src.sql)) return runFiltered(n.id, src.sql, src.connection, src.id)
  delete filtered[n.id]
  if (n.kind === 'query') {
    if (!results[n.id]?.isRunning) await runQueryCard(n)
  } else if (n.kind === 'chart') {
    const running = n.sourceId ? results[n.sourceId]?.isRunning : chartResults[n.id]?.isRunning
    if (!running) await runChartCard(n)
  }
}

const hasResult = (n: CanvasNode) =>
  !!filtered[n.id] || (n.kind === 'query' ? !!results[n.id] : n.kind === 'chart' ? !!(n.sourceId ? results[n.sourceId] : chartResults[n.id]) : true)

/** What may run without being asked: reads, but not a query file that hasn't been run. */
function mayRunAlone(n: CanvasNode) {
  const src = sourceOf(n)
  return !!src && isReadOnly(src.sql) && !(src.file && !hasResult(n))
}

let lastRun = Date.now()
async function refresh(list = cards.value.filter(mayRunAlone)) {
  lastRun = Date.now()
  // One at a time: cards can share a source, and the engine takes one query at once.
  for (const n of list) await runCard(n)
}

/** A filter typed earlier this session still applies, so its result is fetched again. */
const needsFilter = (n: CanvasNode) => !filtered[n.id] && isFiltered(sourceOf(n)?.sql ?? '')

// Cards show their results on opening.
watch([() => props.view.id, isAppReady, () => cards.value.length], () => {
  if (isAppReady.value) void refresh(cards.value.filter((n) => (!hasResult(n) || needsFilter(n)) && mayRunAlone(n)))
}, { immediate: true })

const clock = setInterval(() => {
  const seconds = props.view.every
  if (seconds && !document.hidden && Date.now() - lastRun >= seconds * 1000) void refresh()
}, 1000)

function onFilters(ids: string[]) {
  void refresh(cards.value.filter((n) => ids.includes(n.id) && mayRunAlone(n)))
}

// ── Arranging ───────────────────────────────────────────────────────────────
function cycleWidth(n: CanvasNode) {
  const next = TILE_WIDTHS[(TILE_WIDTHS.indexOf(widthOf(n)) + 1) % TILE_WIDTHS.length]
  schemaStore.setViewWidth(props.view.id, n.id, next)
}

const dragging = ref<string | null>(null)
const over = ref<string | null>(null)
function onDrop(target: CanvasNode) {
  const id = dragging.value
  dragging.value = over.value = null
  if (!id || id === target.id) return
  const order = cards.value.map((n) => n.id)
  const place = order.indexOf(id) < order.indexOf(target.id) ? 'after' : 'before'
  schemaStore.setViewCards(props.view.id, moveInView(schemaStore.nodes, props.view, [id], { id: target.id, place }))
}

function remove(id: string) {
  schemaStore.setViewCards(props.view.id, props.view.cards.filter((c) => c !== id))
}

function add(e: Event) {
  const select = e.target as HTMLSelectElement
  if (select.value) schemaStore.setViewCards(props.view.id, [...props.view.cards, select.value])
  select.value = ''
}

const root = ref<HTMLElement | null>(null)
function focusNode(id: string) {
  selectNode(id, false)
  nextTick(() => root.value?.querySelector(`[data-doc-node-id="${CSS.escape(id)}"]`)?.scrollIntoView?.({ block: 'start', behavior: 'smooth' }))
}

const runAllInOrder = () => refresh(cards.value.filter((n) => {
  const sql = n.kind === 'test' ? n.sql : sourceOf(n)?.sql
  return !!sql && isReadOnly(sql)
}))

onMounted(() => { lastRun = Date.now() })
onUnmounted(() => clearInterval(clock))
defineExpose({ focusNode, runAllInOrder })
</script>

<template>
  <div ref="root" class="dashboard-view">
    <div class="dash-topbar" @contextmenu="titleRef?.openMenu($event)">
      <ViewTitle ref="titleRef" :canvas-name="canvasName" :view="view" @duplicate="emit('duplicate', $event)" />
      <span class="dash-spacer" />
      <AppSelect v-if="addable.length" class="dash-add" aria-label="Add a card to this dashboard" value="" @change="add">
        <option value="">Add card…</option>
        <option v-for="n in addable" :key="n.id" :value="n.id">{{ n.name }} ({{ n.kind === 'markdown' ? 'note' : n.kind }})</option>
      </AppSelect>
      <label class="dash-every">Refresh
        <AppSelect :value="view.every ?? 0" aria-label="Refresh every" @change="schemaStore.setViewEvery(view.id, Number(($event.target as HTMLSelectElement).value))">
          <option v-for="s in REFRESH_SECONDS" :key="s" :value="s">{{ s === 0 ? 'Off' : s < 60 ? `${s}s` : `${s / 60}m` }}</option>
        </AppSelect>
      </label>
      <button type="button" class="dash-btn primary" title="Run every read-only query, chart and test" @click="runAllInOrder">Run all</button>
      <button type="button" class="dash-btn" title="Switch to 2D canvas view" @click="emit('switch-canvas')">Canvas</button>
    </div>

    <ExploreFilterBar
      v-if="filters.length"
      :key="view.id"
      :tab-id="view.id"
      :workspace-key="workspaceKey"
      :filters="filters"
      @apply="onFilters"
      @reset="onFilters"
    />

    <div class="dash-scroll">
      <p v-if="!cards.length" class="dash-empty">Nothing on this dashboard yet. Add a card with “Add card…”, or with the eye beside it in Layers.</p>
      <div class="dash-grid">
        <section
          v-for="n in cards"
          :key="n.id"
          class="dash-tile"
          :class="[widthOf(n), { heading: n.kind === 'section', selected: selectedIds.has(n.id), over: over === n.id }]"
          :data-doc-node-id="n.id"
          @click="selectNode(n.id, false)"
          @dragover.prevent="dragging && (over = n.id)"
          @drop.prevent="onDrop(n)"
        >
          <header draggable="true" @dragstart="dragging = n.id" @dragend="dragging = over = null">
            <span class="dash-dot" :style="{ background: n.color }" />
            <h3>{{ n.name }}</h3>
            <span class="dash-spacer" />
            <span class="dash-tools">
              <button v-if="n.kind === 'query' || n.kind === 'chart' || n.kind === 'test'" type="button" title="Run" aria-label="Run" @click.stop="runCard(n, true)">▶</button>
              <button v-if="n.kind !== 'section'" type="button" class="dash-width" :title="`Width: ${widthOf(n)}. Click to change.`" @click.stop="cycleWidth(n)">{{ { third: '⅓', half: '½', full: '1' }[widthOf(n)] }}</button>
              <button type="button" title="Remove from this dashboard" aria-label="Remove from this dashboard" @click.stop="remove(n.id)">✕</button>
            </span>
          </header>
          <DashboardTile v-if="n.kind !== 'section'" :node="n" :filtered="filtered[n.id]" @run="runCard(n, true)" />
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dashboard-view { flex: 1; display: flex; flex-direction: column; min-width: 0; min-height: 0; background: var(--surface-0); }
.dash-topbar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 8px 20px; border-bottom: 1px solid var(--border); background: var(--surface-1); flex-shrink: 0; }
.dash-spacer { flex: 1; }
.dash-add { font-size: 12px; max-width: 200px; }
.dash-every { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-muted); }
.dash-btn { padding: 3px 12px; font-size: 12px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 5px; cursor: pointer; }
.dash-btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
.dashboard-view :deep(.pane-btn) { font-size: 11.5px; padding: 3px 9px; border-radius: 5px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text-primary); cursor: pointer; white-space: nowrap; }
.dashboard-view :deep(.pane-btn.primary) { background: var(--accent); border-color: var(--accent); color: #fff; }
.dashboard-view :deep(.pane-btn:disabled) { opacity: 0.45; cursor: default; }
.dash-scroll { flex: 1; overflow: auto; padding: 16px 20px; container-type: inline-size; }
.dash-empty { margin: 40px auto; max-width: 420px; text-align: center; font-size: 13px; color: var(--text-muted); }
.dash-grid { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 12px; align-items: start; }
.dash-tile { grid-column: span 6; border: 1px solid var(--border); border-radius: 8px; background: var(--surface-1); overflow: hidden; }
.dash-tile.third { grid-column: span 2; }
.dash-tile.half { grid-column: span 3; }
.dash-tile.selected { border-color: var(--accent); }
.dash-tile.over { outline: 2px dashed var(--accent); }
.dash-tile header { display: flex; align-items: center; gap: 7px; padding: 6px 10px; border-bottom: 1px solid var(--border); cursor: grab; }
.dash-tile.heading { border: 0; border-radius: 0; background: none; border-bottom: 1px solid var(--border); }
.dash-tile.heading header { border: 0; padding: 6px 2px; }
.dash-tile.heading h3 { font-size: 15px; }
.dash-dot { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
h3 { margin: 0; font-size: 12.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dash-tools { display: flex; gap: 2px; opacity: 0; transition: opacity 0.12s; }
.dash-tile:hover .dash-tools, .dash-tools:focus-within { opacity: 1; }
.dash-tools button { min-width: 20px; padding: 0 5px; font-size: 11px; line-height: 18px; color: var(--text-muted); background: none; border: 1px solid transparent; border-radius: 4px; cursor: pointer; }
.dash-tools button:hover { color: var(--text-primary); border-color: var(--border); background: var(--surface-2); }
@container (max-width: 560px) {
  .dash-tile.third, .dash-tile.half { grid-column: span 6; }
}
</style>
