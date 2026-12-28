<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ClipboardSet } from '../../bindings/sql.garden/app'
import { classifyColumnType } from '../lib/columnType'
import { IS_DESKTOP } from '../lib/env'
import { rowCountLabel } from '../lib/rows'
import {
  createResultsTableState,
  filterAndSortRows,
  formatCellText,
  getResultsTableState,
  nextSortState,
  type ResultsTableState,
} from '../lib/resultsTable'

const props = withDefaults(defineProps<{
  columns: string[]
  columnTypes?: string[]
  rows: Record<string, unknown>[]
  /** True total row count; may exceed rows.length when truncated. */
  totalRows?: number
  /** True when the server stopped reading and more rows exist beyond totalRows. */
  more?: boolean
  /** True when rows only contains a prefix of the query's rows. */
  truncated?: boolean
  /** Max rows rendered in the DOM at once. */
  maxDisplayRows?: number
  /** Optional key to persist ephemeral view state per card/pane in memory. */
  stateKey?: string
  /** Show "— export for full data" on the row-cap notice (QueryCard). */
  exportHint?: boolean
}>(), {
  maxDisplayRows: 500,
  exportHint: false,
})

const localState = reactive(createResultsTableState()) as ResultsTableState
const state = computed<ResultsTableState>(() =>
  props.stateKey ? getResultsTableState(props.stateKey) : localState,
)

// ── Columns & visibility ─────────────────────────────────────────────────────
const columnMeta = computed(() =>
  props.columns.map((name, index) => ({
    name,
    index,
    badge: classifyColumnType(props.columnTypes?.[index]),
  })),
)

const visibleColumns = computed(() =>
  columnMeta.value.filter((c) => !state.value.hidden.has(c.name)),
)

const hiddenCount = computed(() =>
  props.columns.reduce((n, col) => n + (state.value.hidden.has(col) ? 1 : 0), 0),
)

function toggleColumn(col: string) {
  const hidden = state.value.hidden
  if (hidden.has(col)) hidden.delete(col)
  else hidden.add(col)
}

function showAllColumns() {
  state.value.hidden.clear()
}

// ── Sorting & filtering ──────────────────────────────────────────────────────
const activeSort = computed(() => {
  const s = state.value.sort
  return s && props.columns.includes(s.column) ? s : null
})

const activeFilterCount = computed(() => {
  const colSet = new Set(props.columns)
  let count = 0
  for (const [col, val] of Object.entries(state.value.filters)) {
    if (val && colSet.has(col)) count++
  }
  return count
})

const isFiltered = computed(() => activeFilterCount.value > 0)
const isSorted = computed(() => activeSort.value !== null)

function toggleSort(col: string) {
  state.value.sort = nextSortState(activeSort.value, col)
}

function ariaSort(col: string): 'ascending' | 'descending' | 'none' {
  if (!activeSort.value || activeSort.value.column !== col) return 'none'
  return activeSort.value.dir === 'asc' ? 'ascending' : 'descending'
}

function setFilter(col: string, val: string) {
  if (val) state.value.filters[col] = val
  else delete state.value.filters[col]
}

function clearFilters() {
  for (const k of Object.keys(state.value.filters)) delete state.value.filters[k]
}

const tableEl = ref<HTMLTableElement | null>(null)
const filterBtnRef = ref<HTMLButtonElement | null>(null)

async function toggleFiltersRow() {
  state.value.showFilters = !state.value.showFilters
  if (state.value.showFilters) {
    await nextTick()
    const firstInput = tableEl.value?.querySelector<HTMLInputElement>('.rt-filter-input')
    firstInput?.focus()
  }
}

function onFilterEsc(col: string, e: KeyboardEvent) {
  e.stopPropagation()
  if (state.value.filters[col]) {
    delete state.value.filters[col]
  } else {
    state.value.showFilters = false
    nextTick(() => filterBtnRef.value?.focus())
  }
}

const processedRows = computed(() =>
  filterAndSortRows(props.rows, props.columns, props.columnTypes, state.value.filters, activeSort.value),
)

const displayRows = computed(() => processedRows.value.slice(0, props.maxDisplayRows))

// ── Row caps & truncation notices ────────────────────────────────────────────
const effectiveTotal = computed(() => props.totalRows ?? props.rows.length)
const totalLabel = computed(() => rowCountLabel(effectiveTotal.value, props.more))

const isLoadedTruncated = computed(() =>
  Boolean(props.truncated || props.more || effectiveTotal.value > props.rows.length),
)

const truncationScopeNotice = computed(() => {
  if (!isLoadedTruncated.value || (!isSorted.value && !isFiltered.value)) return ''
  const loaded = props.rows.length.toLocaleString()
  const unit = props.rows.length === 1 ? 'row' : 'rows'
  const verb = isFiltered.value && isSorted.value
    ? 'Filtering & sorting'
    : isSorted.value
      ? 'Sorting'
      : 'Filtering'
  const suffix = props.totalRows !== undefined || props.more ? ` of ${totalLabel.value}` : ''
  return `${verb} the first ${loaded} ${unit}${suffix}`
})

const capNotice = computed(() => {
  if (isFiltered.value) {
    if (processedRows.value.length > props.maxDisplayRows) {
      return `Showing ${props.maxDisplayRows.toLocaleString()} of ${processedRows.value.length.toLocaleString()} matching rows`
    }
    return ''
  }
  if (effectiveTotal.value > props.maxDisplayRows) {
    return `Showing ${props.maxDisplayRows.toLocaleString()} of ${totalLabel.value} rows${props.exportHint ? ' — export for full data' : ''}`
  }
  return ''
})

// ── Eye button & columns popover menu ────────────────────────────────────────
const eyeBtnRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)
const menuOpen = ref(false)
const menuPos = ref({ left: 0, top: 0 })

const MENU_W = 220
const MENU_MAX_H = 300

function positionMenu() {
  const btn = eyeBtnRef.value
  if (!btn) return
  const r = btn.getBoundingClientRect()
  const vw = window.innerWidth || 800
  const vh = window.innerHeight || 600
  const left = Math.max(6, Math.min(r.right - MENU_W, vw - MENU_W - 6))
  const spaceBelow = vh - r.bottom - 8
  const top = spaceBelow >= 140 ? r.bottom + 4 : Math.max(6, r.top - Math.min(MENU_MAX_H, vh - 12) - 4)
  menuPos.value = { left, top }
}

async function toggleMenu() {
  menuOpen.value = !menuOpen.value
  if (menuOpen.value) {
    positionMenu()
    await nextTick()
    const first = menuRef.value?.querySelector<HTMLInputElement>('input[type="checkbox"]')
    first?.focus()
  }
}

function closeMenu(restoreFocus = false) {
  if (!menuOpen.value) return
  menuOpen.value = false
  if (restoreFocus) nextTick(() => eyeBtnRef.value?.focus())
}

function onWindowMousedown(e: MouseEvent) {
  if (!menuOpen.value) return
  const target = e.target as Node | null
  if (target && (menuRef.value?.contains(target) || eyeBtnRef.value?.contains(target))) return
  closeMenu(false)
}

function onWindowKeydown(e: KeyboardEvent) {
  if (menuOpen.value && e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    closeMenu(true)
  }
}

function onWindowScroll(e: Event) {
  if (!menuOpen.value) return
  const target = e.target as Node | null
  if (target && menuRef.value?.contains(target)) return
  closeMenu(false)
}

function onWindowResize() {
  closeMenu(false)
}

onMounted(() => {
  window.addEventListener('mousedown', onWindowMousedown)
  window.addEventListener('keydown', onWindowKeydown)
  window.addEventListener('scroll', onWindowScroll, true)
  window.addEventListener('resize', onWindowResize)
})

// ── Click / keyboard cell copy & grid navigation ─────────────────────────────
const copiedCell = ref<{ row: number; colIndex: number } | null>(null)
const liveStatus = ref('')
let copyTimer: ReturnType<typeof setTimeout> | null = null

const activeCell = ref<{ row: number; col: number }>({ row: 0, col: 0 })

watch([() => displayRows.value.length, () => visibleColumns.value.length], ([rowsLen, colsLen]) => {
  if (activeCell.value.row >= rowsLen) activeCell.value.row = Math.max(0, rowsLen - 1)
  if (activeCell.value.col >= colsLen) activeCell.value.col = Math.max(0, colsLen - 1)
})

async function writeClipboard(text: string): Promise<boolean> {
  try {
    if (IS_DESKTOP) {
      await ClipboardSet(text)
      return true
    }
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch { /* clipboard denied */ }
  return false
}

async function copyCell(rowIdx: number, colIdx: number, value: unknown) {
  const text = formatCellText(value)
  const ok = await writeClipboard(text)
  if (!ok) return
  copiedCell.value = { row: rowIdx, colIndex: colIdx }
  liveStatus.value = `Copied ${text.length > 40 ? `${text.slice(0, 40)}…` : text}`
  if (copyTimer) clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    copiedCell.value = null
    liveStatus.value = ''
  }, 1200)
}

function onCellClick(rowIdx: number, colIdx: number, value: unknown) {
  activeCell.value = { row: rowIdx, col: colIdx }
  // Respect manual text selection if the user dragged across part of a cell.
  const sel = typeof window !== 'undefined' ? window.getSelection()?.toString() : ''
  if (sel) return
  void copyCell(rowIdx, colIdx, value)
}

function focusCell(row: number, col: number) {
  activeCell.value = { row, col }
  nextTick(() => {
    const td = tableEl.value?.querySelector<HTMLElement>(`td[data-row="${row}"][data-col="${col}"]`)
    td?.focus()
  })
}

function onCellKeydown(e: KeyboardEvent, rowIdx: number, colIdx: number, value: unknown) {
  const maxRow = displayRows.value.length - 1
  const maxCol = visibleColumns.value.length - 1
  if (e.key === 'Enter' || e.key === ' ') {
    e.preventDefault()
    void copyCell(rowIdx, colIdx, value)
    return
  }
  if (e.key === 'ArrowRight' && colIdx < maxCol) { e.preventDefault(); focusCell(rowIdx, colIdx + 1) }
  else if (e.key === 'ArrowLeft' && colIdx > 0) { e.preventDefault(); focusCell(rowIdx, colIdx - 1) }
  else if (e.key === 'ArrowDown' && rowIdx < maxRow) { e.preventDefault(); focusCell(rowIdx + 1, colIdx) }
  else if (e.key === 'ArrowUp' && rowIdx > 0) { e.preventDefault(); focusCell(rowIdx - 1, colIdx) }
  else if (e.key === 'Home') { e.preventDefault(); focusCell(rowIdx, 0) }
  else if (e.key === 'End') { e.preventDefault(); focusCell(rowIdx, maxCol) }
}

onBeforeUnmount(() => {
  window.removeEventListener('mousedown', onWindowMousedown)
  window.removeEventListener('keydown', onWindowKeydown)
  window.removeEventListener('scroll', onWindowScroll, true)
  window.removeEventListener('resize', onWindowResize)
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<template>
  <div class="rt-root">
    <!-- Compact toolbar -->
    <div class="rt-toolbar">
      <slot name="toolbar-left" />

      <span v-if="isFiltered" class="rt-match-count">
        {{ processedRows.length.toLocaleString() }} / {{ rows.length.toLocaleString() }} matched
      </span>
      <button
        v-if="isFiltered"
        type="button"
        class="rt-tool-btn rt-clear-btn"
        title="Clear all column filters"
        @click.stop="clearFilters"
      >
        Clear filters
      </button>
      <span v-if="copiedCell" class="rt-copied-badge">Copied</span>

      <span class="rt-spacer" />

      <button
        ref="filterBtnRef"
        type="button"
        class="rt-tool-btn"
        :class="{ active: state.showFilters || isFiltered }"
        :aria-pressed="state.showFilters"
        aria-label="Filter columns"
        title="Filter rows by column"
        @click.stop="toggleFiltersRow"
      >
        <svg viewBox="0 0 14 14" fill="none" aria-hidden="true">
          <path d="M1.5 2.5h11L8.2 7.4v3.8l-2.4 1V7.4L1.5 2.5z" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/>
        </svg>
        <span v-if="activeFilterCount" class="rt-btn-badge">{{ activeFilterCount }}</span>
      </button>

      <button
        ref="eyeBtnRef"
        type="button"
        class="rt-tool-btn rt-eye-btn"
        :class="{ active: hiddenCount > 0 || menuOpen }"
        aria-label="Show or hide columns"
        aria-haspopup="dialog"
        :aria-expanded="menuOpen"
        title="Show or hide columns"
        @mousedown.stop
        @click.stop="toggleMenu"
      >
        <svg viewBox="0 0 14 14" fill="none" aria-hidden="true">
          <path d="M1.2 7s2.2-4 5.8-4 5.8 4 5.8 4-2.2 4-5.8 4-5.8-4-5.8-4z" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/>
          <circle cx="7" cy="7" r="1.7" stroke="currentColor" stroke-width="1.2"/>
        </svg>
        <span v-if="hiddenCount" class="rt-btn-badge">{{ visibleColumns.length }}/{{ columns.length }}</span>
      </button>

      <slot name="toolbar-right" />
    </div>

    <slot name="below-toolbar" />

    <!-- Truncated sort/filter scope warning -->
    <div v-if="truncationScopeNotice" class="rt-trunc-notice" role="status">
      {{ truncationScopeNotice }}
    </div>

    <!-- All columns hidden fallback -->
    <div v-if="!visibleColumns.length && columns.length" class="rt-empty-state">
      <span>All columns are hidden.</span>
      <button type="button" class="rt-reset-link" @click.stop="showAllColumns">Show all columns</button>
    </div>

    <!-- Results table -->
    <div v-else class="rt-scroll">
      <table ref="tableEl" class="rt-table" role="grid">
        <thead>
          <tr>
            <th
              v-for="col in visibleColumns"
              :key="`${col.name}:${col.index}`"
              scope="col"
              :aria-sort="ariaSort(col.name)"
            >
              <button
                type="button"
                class="rt-sort-btn"
                :class="{ sorted: activeSort?.column === col.name }"
                :title="`Sort by ${col.name}`"
                @click.stop="toggleSort(col.name)"
              >
                <span class="col-name">{{ col.name }}</span>
                <span
                  class="col-type-badge"
                  :class="`type-${col.badge.category}`"
                >{{ col.badge.label }}</span>
                <span class="rt-sort-ind" aria-hidden="true">
                  <template v-if="activeSort?.column === col.name && activeSort.dir === 'asc'">▲</template>
                  <template v-else-if="activeSort?.column === col.name && activeSort.dir === 'desc'">▼</template>
                </span>
              </button>
            </th>
          </tr>
          <tr v-if="state.showFilters" class="rt-filter-row">
            <th v-for="col in visibleColumns" :key="`filter:${col.name}:${col.index}`">
              <input
                type="search"
                class="rt-filter-input"
                :value="state.filters[col.name] ?? ''"
                :aria-label="`Filter ${col.name}`"
                placeholder="Filter…"
                spellcheck="false"
                @mousedown.stop
                @input="setFilter(col.name, ($event.target as HTMLInputElement).value)"
                @keydown.esc="onFilterEsc(col.name, $event)"
              />
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="!displayRows.length" class="rt-no-matches">
            <td :colspan="visibleColumns.length">
              <span>{{ isFiltered ? 'No matching rows' : 'No rows returned' }}</span>
              <button v-if="isFiltered" type="button" class="rt-reset-link" @click.stop="clearFilters">Clear filters</button>
            </td>
          </tr>
          <tr v-for="(row, rIdx) in displayRows" :key="rIdx">
            <td
              v-for="(col, cIdx) in visibleColumns"
              :key="`${col.name}:${col.index}`"
              :data-row="rIdx"
              :data-col="cIdx"
              :tabindex="activeCell.row === rIdx && activeCell.col === cIdx ? 0 : -1"
              :class="{
                'is-null': row[col.name] == null,
                'is-copied': copiedCell?.row === rIdx && copiedCell?.colIndex === cIdx,
              }"
              :title="`${formatCellText(row[col.name])} — click to copy`"
              @click="onCellClick(rIdx, cIdx, row[col.name])"
              @focus="activeCell = { row: rIdx, col: cIdx }"
              @keydown="onCellKeydown($event, rIdx, cIdx, row[col.name])"
            >{{ formatCellText(row[col.name]) }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="capNotice" class="results-cap-notice">
      {{ capNotice }}
    </div>

    <span class="rt-sr-only" aria-live="polite">{{ liveStatus }}</span>

    <!-- Eye button column visibility popover -->
    <Teleport to="body">
      <div
        v-if="menuOpen"
        ref="menuRef"
        class="rt-columns-menu"
        role="dialog"
        aria-label="Visible columns"
        :style="{ left: `${menuPos.left}px`, top: `${menuPos.top}px` }"
        @mousedown.stop
        @keydown.esc.stop.prevent="closeMenu(true)"
      >
        <div class="rt-columns-head">
          <span>Columns</span>
          <button
            v-if="hiddenCount > 0"
            type="button"
            class="rt-reset-link"
            @click="showAllColumns"
          >
            Show all
          </button>
        </div>
        <div class="rt-columns-list">
          <label
            v-for="col in columnMeta"
            :key="`col-opt:${col.name}:${col.index}`"
            class="rt-columns-item"
          >
            <input
              type="checkbox"
              :checked="!state.hidden.has(col.name)"
              @change="toggleColumn(col.name)"
            />
            <span class="rt-columns-name">{{ col.name }}</span>
            <span class="col-type-badge" :class="`type-${col.badge.category}`">{{ col.badge.label }}</span>
          </label>
        </div>
        <div class="rt-columns-note">Exports include all columns.</div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.rt-root {
  flex: 1;
  min-height: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--surface-0);
}

.rt-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  padding: 3px 8px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-1);
  flex-shrink: 0;
}

.rt-spacer {
  flex: 1;
  min-width: 4px;
}

.rt-match-count {
  font-size: 10px;
  font-family: var(--font-mono);
  color: var(--accent);
  white-space: nowrap;
}

.rt-copied-badge {
  font-size: 9.5px;
  font-weight: 600;
  color: var(--success);
  padding: 0 4px;
  white-space: nowrap;
}

.rt-tool-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 1px 5px;
  height: 19px;
  font-size: 9.5px;
  font-weight: 600;
  font-family: var(--font-mono);
  background: var(--surface-2);
  color: var(--text-muted);
  border: 1px solid var(--border);
  border-radius: 3px;
  cursor: pointer;
  flex-shrink: 0;
  transition: background 0.1s, color 0.1s, border-color 0.1s;
}

.rt-tool-btn svg {
  width: 11px;
  height: 11px;
}

.rt-tool-btn:hover {
  color: var(--text-primary);
  border-color: var(--text-muted);
}

.rt-tool-btn:focus-visible {
  outline: 1px solid var(--accent);
  outline-offset: 1px;
}

.rt-tool-btn.active {
  color: var(--accent);
  border-color: var(--accent);
  background: rgba(88, 166, 255, 0.12);
}

.rt-clear-btn {
  font-family: var(--font-sans);
  font-weight: 500;
}

.rt-btn-badge {
  font-size: 9px;
  line-height: 1;
}

.rt-trunc-notice {
  flex-shrink: 0;
  padding: 3px 8px;
  font-size: 10px;
  color: var(--warning, #d29922);
  background: rgba(210, 153, 34, 0.08);
  border-bottom: 1px solid rgba(210, 153, 34, 0.25);
}

.rt-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.rt-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 10.5px;
  font-family: var(--font-mono);
}

.rt-table thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  background: var(--surface-2);
  color: var(--text-muted);
  font-size: 9.5px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  padding: 0;
  text-align: left;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
}

.rt-sort-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: 100%;
  padding: 3.5px 8px;
  background: transparent;
  border: none;
  color: inherit;
  font: inherit;
  text-transform: inherit;
  letter-spacing: inherit;
  text-align: left;
  cursor: pointer;
}

.rt-sort-btn:hover {
  color: var(--text-primary);
  background: var(--surface-3);
}

.rt-sort-btn:focus-visible {
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}

.rt-sort-btn.sorted {
  color: var(--accent);
}

.rt-sort-ind {
  font-size: 8px;
  line-height: 1;
  min-width: 8px;
  color: var(--accent);
}

.rt-filter-row th {
  position: static;
  z-index: 1;
  padding: 3px 5px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border);
}

.rt-filter-input {
  width: 100%;
  min-width: 64px;
  padding: 2px 5px;
  font-size: 10px;
  font-family: var(--font-mono);
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 3px;
  outline: none;
}

.rt-filter-input:focus {
  border-color: var(--accent);
}

.col-type-badge {
  display: inline-block;
  font-size: 8px;
  font-weight: 700;
  letter-spacing: 0.03em;
  padding: 1px 3px;
  border-radius: 3px;
  vertical-align: middle;
  opacity: 0.85;
  flex-shrink: 0;
}
.type-int   { background: #1e3a5f; color: #7eb8f7; }
.type-float { background: #1e3a40; color: #6dd5c8; }
.type-text  { background: #2d2d1e; color: #d4c97a; }
.type-bool  { background: #2a1e3a; color: #c084f5; }
.type-date  { background: #1e3a28; color: #6dcc8a; }
.type-other { background: var(--surface-1); color: var(--text-muted); }

.rt-table tbody tr:hover td {
  background: var(--surface-1);
}

.rt-table tbody td {
  padding: 2.5px 8px;
  color: var(--text-primary);
  border-bottom: 1px solid var(--surface-2);
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  user-select: text;
  cursor: pointer;
}

.rt-table tbody td:focus-visible {
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}

.rt-table tbody td.is-null {
  color: var(--text-muted);
  font-style: italic;
}

.rt-table tbody td.is-copied {
  background: rgba(63, 185, 80, 0.16);
}

.rt-no-matches td {
  padding: 10px 8px;
  text-align: center;
  color: var(--text-muted);
  font-family: var(--font-sans);
  font-size: 11px;
  cursor: default;
}

.rt-empty-state {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 12px;
  font-size: 11px;
  color: var(--text-muted);
}

.rt-reset-link {
  background: none;
  border: none;
  color: var(--accent);
  font-size: 10.5px;
  font-family: var(--font-sans);
  cursor: pointer;
  padding: 0 4px;
  text-decoration: underline;
}

.rt-reset-link:hover {
  color: var(--accent-hover);
}

.results-cap-notice {
  flex-shrink: 0;
  padding: 4px 10px;
  font-size: 10px;
  color: var(--text-muted);
  background: var(--surface-0);
  border-top: 1px solid var(--border);
  text-align: center;
}

.rt-sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}
</style>

<style>
/* Unscoped for Teleport to body */
.rt-columns-menu {
  position: fixed;
  z-index: 10000;
  width: 220px;
  max-height: 300px;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 7px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.35);
  color: var(--text-primary);
  font-family: var(--font-sans);
  font-size: 11.5px;
}

.rt-columns-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 9px;
  border-bottom: 1px solid var(--border);
  font-size: 10.5px;
  font-weight: 600;
  color: var(--text-secondary);
}

.rt-columns-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 4px;
}

.rt-columns-item {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 3.5px 6px;
  border-radius: 4px;
  cursor: pointer;
  user-select: none;
}

.rt-columns-item:hover {
  background: var(--surface-2);
}

.rt-columns-item input[type="checkbox"] {
  accent-color: var(--accent);
  flex-shrink: 0;
  cursor: pointer;
}

.rt-columns-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-primary);
}

.rt-columns-menu .col-type-badge {
  display: inline-block;
  font-size: 8px;
  font-weight: 700;
  letter-spacing: 0.03em;
  padding: 1px 3px;
  border-radius: 3px;
  flex-shrink: 0;
}
.rt-columns-menu .type-int   { background: #1e3a5f; color: #7eb8f7; }
.rt-columns-menu .type-float { background: #1e3a40; color: #6dd5c8; }
.rt-columns-menu .type-text  { background: #2d2d1e; color: #d4c97a; }
.rt-columns-menu .type-bool  { background: #2a1e3a; color: #c084f5; }
.rt-columns-menu .type-date  { background: #1e3a28; color: #6dcc8a; }
.rt-columns-menu .type-other { background: var(--surface-2); color: var(--text-muted); }

.rt-columns-note {
  padding: 5px 9px;
  border-top: 1px solid var(--border);
  font-size: 10px;
  color: var(--text-muted);
}

.rt-columns-menu .rt-reset-link {
  background: none;
  border: none;
  color: var(--accent);
  font-size: 10.5px;
  cursor: pointer;
  padding: 0 2px;
}
.rt-columns-menu .rt-reset-link:hover {
  text-decoration: underline;
}
</style>
