<script setup lang="ts">
import type { Connection } from '../../lib/connection'
import AppSelect from '../AppSelect.vue'
// The Explore tab: queries, schema and charts in tiled panes. Panes
// take Rex's keys (lib/exploreKeys), and Ctrl+B then a key works as in tmux.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { close, layout, neighbor, pane, setRatio, setView, split, spotOf, swap, type Direction, type Divider, type PaneView, type SplitDir } from '../../lib/paneTree'
import { paneChord, type PaneChord } from '../../lib/exploreKeys'
import { IS_MAC } from '../../lib/menus'
import { newId, nodePaneSource, paneState, useExplore } from '../../composables/useExplore'
import { useQueryResults } from '../../composables/useQueryResults'
import { useChartResults } from '../../composables/useChartResults'
import { paneParams, paramValues } from '../../composables/useParams'
import { canBind, collectTabFilters, type FilterSource } from '../../lib/exploreFilters'
import { isReadOnly } from '../../lib/sqlText'
import ExploreFilterBar from './ExploreFilterBar.vue'
import QueryPane from './QueryPane.vue'
import SchemaPane from './SchemaPane.vue'
import ChartPane from './ChartPane.vue'
import type { ChartDisplay } from '../../lib/chartConfig'
import NodePane from './NodePane.vue'
import FilesPane from './FilesPane.vue'
import { canReplace, showFile } from '../../lib/queryFile'
import { IS_DESKTOP } from '../../lib/env'
import type { QueryFileEntry } from '../../../bindings/sql.garden/models'
import { useSchemaStore } from '../../stores/schema'

const props = defineProps<{ workspaceKey: string }>()
const emit = defineEmits<{
  'add-query': [sql: string, connection?: Connection, paramsFrom?: string]
  'add-to-log': [sql: string, connection?: Connection, paramsFrom?: string]
  practice: [id: string]
  'layout-step': [step: { undo: () => void; redo: () => void }]
  'add-chart': [chart: { sql: string; connection?: Connection; paramsFrom?: string; display: ChartDisplay }]
}>()

const schemaStore = useSchemaStore()
const { results: queryResults } = useQueryResults()
const { chartResults } = useChartResults()
const { activeId, addTab, stepTab, tree, focused, dashboard, runSaved, load, runs, run, runNodePane, nodeResults, cancel, tabEvery, tick, noteClosed, reopenPane, layoutStep, reset } = useExplore()
watch(() => props.workspaceKey, load, { immediate: true })

const mod = IS_MAC ? '⌘' : 'Ctrl+'
const VIEWS: [PaneView, string][] = [['query', 'Query'], ['chart', 'Chart'], ['schema', 'Schema'], ['node', 'Canvas card'],
  // Folders, and so query files, are desktop only.
  ...(IS_DESKTOP ? [['files', 'Query files'] as [PaneView, string]] : [])]

const geometry = computed(() => layout(tree.value))
const queries = computed(() => geometry.value.panes.filter((p) => p.view === 'query').map((p, i) => ({ id: p.id, label: `Query ${i + 1}` })))
const title = (id: string) => queries.value.find((q) => q.id === id)?.label ?? ''

const filterSources = computed<FilterSource[]>(() => {
  const out: FilterSource[] = []
  for (const p of geometry.value.panes) {
    if (p.view === 'query') {
      const sql = paneState(p.id).sql ?? ''
      if (sql.trim()) out.push({ paneId: p.id, sql })
    } else if (p.view === 'node') {
      const src = nodePaneSource(paneState(p.id).nodeId, schemaStore.nodes)
      if (src?.sql.trim()) out.push({ paneId: p.id, sql: src.sql })
    }
  }
  return out
})
const tabFilters = computed(() => collectTabFilters(filterSources.value))
const filterBar = ref<InstanceType<typeof ExploreFilterBar> | null>(null)

function onFilterTab(values: Record<string, string>) {
  filterBar.value?.applyValues(values)
}

function onApplyFilters(paneIds: string[]) {
  for (const id of paneIds) {
    const p = geometry.value.panes.find((x) => x.id === id)
    if (!p) continue
    if (p.view === 'query') {
      const st = paneState(p.id)
      if (!st.sql?.trim() || !isReadOnly(st.sql)) continue
      // An unrun query file waits for its own Run button first.
      if (st.file && !runs[p.id]?.last) continue
      void run(p.id, st.sql, IS_DESKTOP ? st.target : undefined)
    } else if (p.view === 'node') {
      const src = nodePaneSource(paneState(p.id).nodeId, schemaStore.nodes)
      if (!src?.sql.trim() || !isReadOnly(src.sql)) continue
      const hasRun = src.inline ? !!chartResults[src.id] : !!queryResults[src.id]
      if (src.file && !hasRun && !nodeResults[p.id]) continue
      void runNodePane(p.id, src)
    }
  }
}

function onResetFilters(paneIds: string[]) {
  for (const id of paneIds) {
    const p = geometry.value.panes.find((x) => x.id === id)
    if (!p) continue
    if (p.view === 'query') {
      const st = paneState(p.id)
      if (!st.sql?.trim() || !runs[p.id]?.last || !isReadOnly(st.sql)) continue
      if (!canBind(st.sql, paramValues(paneParams(p.id)))) continue
      void run(p.id, st.sql, IS_DESKTOP ? st.target : undefined)
    } else if (p.view === 'node') {
      const hadScoped = !!nodeResults[p.id]
      delete nodeResults[p.id]
      const src = nodePaneSource(paneState(p.id).nodeId, schemaStore.nodes)
      if (!src?.sql.trim() || !isReadOnly(src.sql)) continue
      const hasShared = src.inline ? !!chartResults[src.id] : !!queryResults[src.id]
      if (hadScoped && !hasShared && canBind(src.sql, paramValues(src.id))) {
        void runNodePane(p.id, src)
      }
    }
  }
}

const zoomed = ref(false)
const viewName = (view: PaneView) => VIEWS.find(([v]) => v === view)?.[1] ?? (view === 'files' ? 'Query files' : view)
const cardName = (id: string) => schemaStore.nodes.find((n) => n.id === paneState(id).nodeId)?.name ?? 'Canvas card'
// Another tab: nothing is zoomed, and focus starts on its query.
watch(activeId, () => {
  zoomed.value = false
  focused.value = queries.value[0]?.id ?? geometry.value.panes[0].id
}, { immediate: true })

function setDashboard(on: boolean) {
  dashboard.value = on
  zoomed.value = false
  disarm()
}
const current = computed(() => geometry.value.panes.find((p) => p.id === focused.value) ?? geometry.value.panes[0])

const pct = (n: number) => `${n * 100}%`
const paneStyle = (p: { id: string; x: number; y: number; w: number; h: number }) => {
  if (zoomed.value) return p.id === current.value.id ? { left: 0, top: 0, width: '100%', height: '100%' } : { display: 'none' }
  return { left: pct(p.x), top: pct(p.y), width: pct(p.w), height: pct(p.h) }
}

function changeLayout(change: () => void) {
  const step = layoutStep(change)
  if (step) emit('layout-step', step)
}

function splitPane(dir: SplitDir, id = current.value.id) {
  const added = pane(newId('query'), 'query')
  changeLayout(() => { tree.value = split(tree.value, id, dir, added, newId('split')) })
  focused.value = added.id
  zoomed.value = false
}

function closePane(id = current.value.id) {
  const panes = geometry.value.panes
  if (panes.length < 2) return
  const index = panes.findIndex((p) => p.id === id)
  cancel(id)
  const spot = spotOf(tree.value, id)
  if (spot) noteClosed(spot)
  changeLayout(() => { tree.value = close(tree.value, id) })
  focused.value = geometry.value.panes[Math.max(0, index - 1)].id
  zoomed.value = false
}

function reopen() {
  let id: string | undefined
  changeLayout(() => { id = reopenPane(current.value.id) })
  if (!id) return
  zoomed.value = false
  focusPane(id)
}

function move(dir: Direction) {
  const next = neighbor(geometry.value.panes, current.value.id, dir)
  if (next) focusPane(next)
}

const root = ref<HTMLElement | null>(null)
function focusPane(id: string) {
  focused.value = id
  // Put the cursor where typing should go.
  requestAnimationFrame(() => {
    const el = root.value?.querySelector<HTMLElement>(`[data-pane="${id}"]`)
    const target = el?.querySelector<HTMLElement>('.cm-content') ?? el
    target?.focus({ preventScroll: true })
  })
}

// Picking a table writes a query into the query pane last used, or a new one.
let lastQuery = ''
watch(current, (p) => { if (p.view === 'query') lastQuery = p.id }, { immediate: true })
function pick(table: string, from: string, query?: string) {
  // A pane showing a file is left alone: this isn't part of it.
  const scratch = queries.value.filter((q) => !paneState(q.id).file)
  let target = scratch.find((q) => q.id === lastQuery)?.id ?? scratch[0]?.id
  if (!target) {
    splitPane('row', from)
    target = focused.value
  }
  const state = paneState(target)
  const sql = query ?? `SELECT * FROM ${table} LIMIT 100;`
  // Never write over what the user typed.
  state.sql = state.sql?.trim() ? `${state.sql.trimEnd()}\n\n-- ${table}\n-- ${sql}` : sql
  focusPane(target)
}

// Show a query file: where it's already open, else in a query pane with
// nothing to lose, else in a new one.
function openFile(file: QueryFileEntry, from: string) {
  const ids = queries.value.map((q) => q.id)
  const there = ids.find((id) => paneState(id).file === file.path)
  if (there) return focusPane(there)
  let target = [lastQuery, ...ids].find((id) => ids.includes(id) && canReplace(paneState(id)))
  if (!target) {
    // Beside a query pane, which has room; the list is often narrow.
    splitPane('row', ids.includes(lastQuery) ? lastQuery : ids[0] ?? from)
    target = focused.value
  }
  reset(target)
  showFile(paneState(target), file)
  focusPane(target)
}

// ── Keys ────────────────────────────────────────────────────────────────────
const armed = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
const ARROWS: Record<string, Direction> = { ArrowLeft: 'left', ArrowRight: 'right', ArrowUp: 'up', ArrowDown: 'down' }

function disarm() {
  armed.value = false
  clearTimeout(timer)
}

/** Does a chord; false leaves the key to whatever else wants it. */
function act(chord: PaneChord): boolean {
  switch (chord.do) {
    case 'focus': move(chord.to); break
    case 'cycle': {
      const panes = geometry.value.panes
      const at = panes.findIndex((p) => p.id === current.value.id)
      focusPane(panes[(at + chord.by + panes.length) % panes.length].id)
      zoomed.value = false
      break
    }
    case 'zoom': zoomed.value = !zoomed.value; break
    case 'new-tab': addTab(); break
    case 'reopen': if (!dashboard.value) reopen(); break
    case 'tab': stepTab(chord.by); break
    case 'split': if (!dashboard.value) splitPane(chord.dir); break
    case 'close':
      // With one pane left there's nothing to close.
      if (dashboard.value || geometry.value.panes.length < 2) return false
      closePane()
      focusPane(focused.value)
      break
    case 'move': {
      const next = neighbor(geometry.value.panes, current.value.id, chord.to)
      if (next && !dashboard.value) {
        tree.value = swap(tree.value, current.value.id, next)
        focusPane(current.value.id)
      }
    }
  }
  return true
}

function onKey(e: KeyboardEvent) {
  const chord = paneChord(e, IS_MAC)
  if (chord) {
    disarm()
    if (act(chord)) { e.preventDefault(); e.stopPropagation() }
    return
  }
  if (!armed.value) {
    if (e.ctrlKey && !e.metaKey && !e.altKey && e.code === 'KeyB') {
      e.preventDefault(); e.stopPropagation()
      armed.value = true
      timer = setTimeout(disarm, 3000)
    }
    return
  }
  if (['Shift', 'Control', 'Alt', 'Meta'].includes(e.key)) return
  e.preventDefault(); e.stopPropagation()
  disarm()
  if (e.key in ARROWS) move(ARROWS[e.key])
  else if (e.code === 'KeyZ') zoomed.value = !zoomed.value
  else if (e.code === 'KeyD') setDashboard(!dashboard.value)
  else if (e.code === 'KeyC') addTab()
  else if (e.code === 'KeyN') stepTab(1)
  else if (e.code === 'KeyP') stepTab(-1)
  else if (dashboard.value) return // nothing else rearranges a dashboard
  else if (e.key === '\\' || e.key === '|' || e.key === '%') splitPane('row')
  else if (e.key === '-' || e.key === '"') splitPane('column')
  else if (e.code === 'KeyX') closePane()
  else if (e.code === 'KeyU') reopen()
  else if (/^[12345]$/.test(e.key) && Number(e.key) <= VIEWS.length) tree.value = setView(tree.value, current.value.id, VIEWS[Number(e.key) - 1][0])
}

// Timed re-runs happen only while the tab is on screen.
let clock: ReturnType<typeof setInterval> | undefined
let stopDrag: (() => void) | null = null
onMounted(() => {
  window.addEventListener('keydown', onKey, true)
  clock = setInterval(() => { if (!document.hidden) tick(queries.value.map((q) => q.id)) }, 1000)
})
onUnmounted(() => { window.removeEventListener('keydown', onKey, true); disarm(); clearInterval(clock); stopDrag?.() })

// ── Dividers ────────────────────────────────────────────────────────────────
function drag(d: Divider, e: PointerEvent) {
  if (dashboard.value) return
  e.preventDefault()
  stopDrag?.()
  const box = root.value!.getBoundingClientRect()
  const moveTo = (ev: PointerEvent) => {
    const at = d.dir === 'row'
      ? ((ev.clientX - box.left) / box.width - d.within.x) / d.within.w
      : ((ev.clientY - box.top) / box.height - d.within.y) / d.within.h
    tree.value = setRatio(tree.value, d.id, at)
  }
  const up = () => {
    window.removeEventListener('pointermove', moveTo)
    window.removeEventListener('pointerup', up)
    window.removeEventListener('pointercancel', up)
    stopDrag = null
  }
  stopDrag = up
  window.addEventListener('pointermove', moveTo)
  window.addEventListener('pointerup', up)
  window.addEventListener('pointercancel', up)
}
</script>

<template>
  <div class="explore">
    <ExploreFilterBar
      ref="filterBar"
      :tab-id="activeId"
      :workspace-key="workspaceKey"
      :filters="tabFilters"
      @apply="onApplyFilters"
      @reset="onResetFilters"
    />
    <div ref="root" class="panes">
      <section
        v-for="p in geometry.panes"
        :key="p.id"
        class="pane"
        :class="{ focused: p.id === current.id }"
        :style="paneStyle(p)"
        :data-pane="p.id"
        tabindex="-1"
        @pointerdown="focused = p.id"
        @focusin="focused = p.id"
      >
        <header v-if="dashboard">
          <span class="title">{{ p.view === 'query' ? title(p.id) : p.view === 'node' ? cardName(p.id) : viewName(p.view) }}</span>
          <button :title="`Zoom (${mod}Shift+Enter)`" aria-label="Zoom pane" @click="focused = p.id; zoomed = !zoomed">⤢</button>
        </header>
        <header v-else>
          <AppSelect :value="p.view" aria-label="Pane type" @change="tree = setView(tree, p.id, ($event.target as HTMLSelectElement).value as PaneView)">
            <option v-for="[value, label] in VIEWS" :key="value" :value="value">{{ label }}</option>
          </AppSelect>
          <span class="title">{{ title(p.id) }}</span>
          <button :title="`Split right (${mod}D)`" aria-label="Split right" @click="splitPane('row', p.id)">◫</button>
          <button :title="`Split down (${mod}Shift+D)`" aria-label="Split down" @click="splitPane('column', p.id)">⊟</button>
          <button :title="`Close pane (${mod}W)`" aria-label="Close pane" :disabled="geometry.panes.length < 2" @click="closePane(p.id)">✕</button>
        </header>
        <div class="body">
          <QueryPane v-if="p.view === 'query'" :id="p.id" :readonly="dashboard" @create="(sql, connection, from) => emit('add-query', sql, connection, from)" @add-to-log="(sql, connection, from) => emit('add-to-log', sql, connection, from)" />
          <NodePane @practice="emit('practice', $event)" v-else-if="p.view === 'node'" :id="p.id" :readonly="dashboard" :tab-filters="tabFilters" @filter-tab="onFilterTab" />
          <SchemaPane v-else-if="p.view === 'schema'" :readonly="dashboard" @pick="(table, query) => pick(table, p.id, query)" />
          <FilesPane v-else-if="p.view === 'files'" :readonly="dashboard" @open="(file) => openFile(file, p.id)" />
          <ChartPane v-else :id="p.id" :readonly="dashboard" :sources="queries" :tab-filters="tabFilters" @create="emit('add-chart', $event)" @filter-tab="onFilterTab" />
        </div>
      </section>
      <template v-if="!zoomed && !dashboard">
        <div
          v-for="d in geometry.dividers"
          :key="d.id"
          class="divider"
          :class="d.dir"
          :style="{ left: pct(d.at.x), top: pct(d.at.y), width: d.dir === 'column' ? pct(d.at.w) : undefined, height: d.dir === 'row' ? pct(d.at.h) : undefined }"
          @pointerdown="drag(d, $event)"
        />
      </template>
    </div>
    <footer :class="{ armed }">
      <span class="mode" role="group" aria-label="Mode">
        <button :class="{ on: !dashboard }" :aria-pressed="!dashboard" @click="setDashboard(false)">Explore</button>
        <button :class="{ on: dashboard }" :aria-pressed="dashboard" title="View only (Ctrl+B d)" @click="setDashboard(true)">Dashboard</button>
      </span>
      <button v-if="dashboard" class="pane-btn" @click="runSaved(queries.map((q) => q.id))">Run all</button>
      <label class="every">Re-run all
        <AppSelect v-model.number="tabEvery" title="For every query pane without its own setting">
          <option :value="0">Off</option>
          <option :value="5">5s</option>
          <option :value="30">30s</option>
          <option :value="60">1m</option>
          <option :value="300">5m</option>
        </AppSelect>
      </label>
      <span v-if="armed"><strong>Ctrl+B</strong> then: <kbd>←↑↓→</kbd> move · <kbd>z</kbd> zoom · <kbd>d</kbd> {{ dashboard ? 'explore' : 'dashboard' }} · <kbd>c</kbd> new tab · <kbd>n</kbd>/<kbd>p</kbd> next/previous tab<template v-if="!dashboard"> · <kbd>\</kbd> split right · <kbd>-</kbd> split down · <kbd>x</kbd> close · <kbd>u</kbd> reopen · <kbd>1</kbd> query <kbd>2</kbd> chart <kbd>3</kbd> schema <kbd>4</kbd> canvas card</template></span>
      <span v-else><template v-if="dashboard">View only · </template><kbd>Ctrl+B</kbd> for pane keys</span>
    </footer>
  </div>
</template>

<style scoped>
.explore { flex: 1; display: flex; flex-direction: column; min-height: 0; background: var(--canvas-bg); }
.panes { flex: 1; position: relative; min-height: 0; }
.pane { position: absolute; display: flex; flex-direction: column; box-sizing: border-box; border: 1px solid var(--border); background: var(--surface-1); overflow: hidden; outline: none; }
.pane.focused { border-color: var(--accent); }
header { display: flex; align-items: center; gap: 4px; padding: 2px 6px; border-bottom: 1px solid var(--border); background: var(--surface-2); }
header .app-select { font-size: 11.5px; background: transparent; color: var(--text-primary); border: none; }
.title { flex: 1; font-size: 11px; color: var(--text-muted); }
header button { background: none; border: none; color: var(--text-muted); cursor: pointer; font-size: 12px; padding: 0 4px; }
header button:hover:not(:disabled) { color: var(--text-primary); }
header button:disabled { opacity: 0.35; cursor: default; }
.body { flex: 1; min-height: 0; }
.divider { position: absolute; z-index: 5; }
.divider.row { width: 7px; margin-left: -3px; cursor: col-resize; }
.divider.column { height: 7px; margin-top: -3px; cursor: row-resize; }
.divider:hover { background: var(--accent); opacity: 0.4; }
footer { padding: 3px 10px; font-size: 11px; color: var(--text-muted); border-top: 1px solid var(--border); }
.mode { display: inline-flex; margin-right: 8px; border: 1px solid var(--border); border-radius: 5px; overflow: hidden; }
.mode button { font-size: 11px; padding: 2px 10px; background: none; border: none; color: var(--text-muted); cursor: pointer; }
.mode button.on { background: var(--accent); color: #fff; }
footer { display: flex; align-items: center; gap: 8px; }
.every { margin-left: auto; order: 1; display: flex; gap: 6px; align-items: center; }
.every .app-select { font-size: 11px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 4px; }
footer.armed { color: var(--text-primary); background: var(--surface-2); }
/* macOS hides scrollbars until you scroll, so a wide result gave no sign of
   more columns. A styled scrollbar stays on screen while there's overflow. */
.explore :deep(.rt-scroll)::-webkit-scrollbar { width: 10px; height: 10px; }
.explore :deep(.rt-scroll)::-webkit-scrollbar-thumb { background: var(--text-muted); background-clip: content-box; border: 2px solid transparent; border-radius: 5px; }
.explore :deep(.pane-btn) { font-size: 11.5px; padding: 3px 9px; border-radius: 5px; border: 1px solid var(--border); background: var(--surface-2); color: var(--text-primary); cursor: pointer; white-space: nowrap; }
.explore :deep(.pane-btn.primary) { background: var(--accent); border-color: var(--accent); color: #fff; }
.explore :deep(.pane-btn:disabled) { opacity: 0.45; cursor: default; }
/* On a phone the panes are a column to scroll, whatever the split. */
@media (max-width: 700px) {
  .panes { display: flex; flex-direction: column; overflow-y: auto; }
  .pane { position: static; flex-shrink: 0; width: auto !important; height: 75% !important; }
  .pane:has(.query-pane) { order: -1; } /* the editor first */
  .divider, header button[aria-label="Split right"], footer > span:last-child { display: none; }
}
</style>
