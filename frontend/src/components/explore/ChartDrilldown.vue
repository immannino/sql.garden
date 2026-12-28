<script setup lang="ts">
// Click-a-chart drill-down for Explore chart panes: opens a small popover on
// mark click / keyboard activation and, on "Show rows", runs a read-only
// SELECT wrapping the chart's source query and shows the rows in ResultsTable.
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import ResultsTable from '../ResultsTable.vue'
import { useDuckDB, type QueryResult } from '../../composables/useDuckDB'
import { ROWS_KEPT } from '../../composables/useExplore'
import type { Connection } from '../../lib/connection'
import { formatDuration } from '../../lib/duration'
import { rowCountLabel } from '../../lib/rows'
import {
  buildDrillSql,
  formatDrillCriteria,
  type ChartDrillEvent,
} from '../../lib/chartDrilldown'
import type { Dialect } from '../../lib/params'

const props = defineProps<{
  /** Resolves the bound source SQL and connection when a mark is clicked. */
  resolveSource: () => { sql: string; connection?: Connection } | null
  /** Changing this key closes any open popover or drill-down table. */
  resetKey?: string
  /** Ephemeral state key for ResultsTable sort/filter/column visibility. */
  stateKey?: string
}>()

const { queryPreview } = useDuckDB()

interface PopoverState {
  label: string
  sql: string | null
  connection?: Connection
  disabledReason: string
  left: number
  top: number
  anchorEl: Element | null
}

interface DrawerState {
  label: string
  running: boolean
  error: string
  result: QueryResult | null
}

const popover = ref<PopoverState | null>(null)
const drawer = ref<DrawerState | null>(null)
const popoverRef = ref<HTMLElement | null>(null)
const showRowsBtn = ref<HTMLButtonElement | null>(null)

const POPOVER_W = 240
const POPOVER_H = 92
const SHOWN = 500
let seq = 0

function clampPosition(clientX: number, clientY: number): { left: number; top: number } {
  const vw = window.innerWidth || 800
  const vh = window.innerHeight || 600
  const left = Math.max(8, Math.min(clientX + 8, vw - POPOVER_W - 8))
  const top = clientY + POPOVER_H + 12 <= vh
    ? clientY + 8
    : Math.max(8, clientY - POPOVER_H - 8)
  return { left, top }
}

function open(ev: ChartDrillEvent) {
  let sql: string | null = null
  let connection: Connection | undefined
  let disabledReason = ''
  try {
    const src = props.resolveSource()
    if (!src || !src.sql.trim()) {
      disabledReason = 'No source query to inspect.'
    } else {
      connection = src.connection
      const dialect: Dialect = connection && !connection.schema ? 'postgres' : 'duckdb'
      sql = buildDrillSql(src.sql, ev.criteria, dialect)
      if (!sql) disabledReason = 'Available for single read-only queries.'
    }
  } catch (e) {
    disabledReason = e instanceof Error ? e.message : String(e)
  }

  const { left, top } = clampPosition(ev.clientX, ev.clientY)
  popover.value = {
    label: formatDrillCriteria(ev.criteria),
    sql,
    connection,
    disabledReason,
    left,
    top,
    anchorEl: ev.anchorEl,
  }
  nextTick(() => {
    if (sql) showRowsBtn.value?.focus()
    else popoverRef.value?.focus()
  })
}

function closePopover(restoreFocus = false) {
  const anchor = popover.value?.anchorEl
  if (!popover.value) return
  popover.value = null
  if (restoreFocus && (anchor instanceof HTMLElement || anchor instanceof SVGElement)) {
    nextTick(() => anchor.focus())
  }
}

async function showRows() {
  const p = popover.value
  if (!p || !p.sql) return
  const { label, sql, connection } = p
  popover.value = null
  const mySeq = ++seq
  drawer.value = { label, running: true, error: '', result: null }
  try {
    const result = await queryPreview(sql, ROWS_KEPT, connection)
    if (mySeq !== seq) return
    drawer.value = { label, running: false, error: '', result }
  } catch (e) {
    if (mySeq !== seq) return
    drawer.value = {
      label,
      running: false,
      error: e instanceof Error ? e.message : String(e),
      result: null,
    }
  }
}

function closeDrawer() {
  seq++
  drawer.value = null
}

function close() {
  closePopover(false)
  closeDrawer()
}

watch(() => props.resetKey, () => close())

function onWindowMousedown(e: MouseEvent) {
  if (!popover.value) return
  const target = e.target as Node | null
  if (target && popoverRef.value?.contains(target)) return
  closePopover(false)
}

function onWindowKeydown(e: KeyboardEvent) {
  if (popover.value && e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    closePopover(true)
  }
}

function onWindowScroll(e: Event) {
  if (!popover.value) return
  const target = e.target as Node | null
  if (target && popoverRef.value?.contains(target)) return
  closePopover(false)
}

function onWindowResize() {
  closePopover(false)
}

onMounted(() => {
  window.addEventListener('mousedown', onWindowMousedown)
  window.addEventListener('keydown', onWindowKeydown, true)
  window.addEventListener('scroll', onWindowScroll, true)
  window.addEventListener('resize', onWindowResize)
})

onUnmounted(() => {
  seq++
  window.removeEventListener('mousedown', onWindowMousedown)
  window.removeEventListener('keydown', onWindowKeydown, true)
  window.removeEventListener('scroll', onWindowScroll, true)
  window.removeEventListener('resize', onWindowResize)
})

defineExpose({ open, close })
</script>

<template>
  <div class="drill-wrap">
    <slot />
    <section v-if="drawer" class="drill-drawer" aria-label="Matching rows">
      <div class="drill-drawer-bar">
        <span class="drill-drawer-title" :title="drawer.label">Rows: {{ drawer.label }}</span>
        <span v-if="drawer.running" class="drill-drawer-meta">Running…</span>
        <span v-else-if="drawer.result" class="drill-drawer-meta">
          {{ rowCountLabel(drawer.result.rowCount, drawer.result.more) }}
          {{ drawer.result.rowCount === 1 ? 'row' : 'rows' }}
          <template v-if="drawer.result.durationMs !== undefined"> · {{ formatDuration(drawer.result.durationMs) }}</template>
        </span>
        <span class="drill-spacer" />
        <button type="button" class="drill-close-btn" aria-label="Close rows" title="Close rows" @click="closeDrawer">✕</button>
      </div>
      <div class="drill-drawer-body">
        <pre v-if="drawer.error" class="drill-error">{{ drawer.error }}</pre>
        <p v-else-if="drawer.running" class="drill-hint">Loading rows…</p>
        <ResultsTable
          v-else-if="drawer.result && drawer.result.columns.length"
          :state-key="stateKey"
          :columns="drawer.result.columns"
          :column-types="drawer.result.columnTypes"
          :rows="drawer.result.rows"
          :total-rows="drawer.result.rowCount"
          :more="drawer.result.more"
          :truncated="drawer.result.truncated"
          :max-display-rows="SHOWN"
        />
        <p v-else class="drill-hint">No matching rows.</p>
      </div>
    </section>

    <Teleport to="body">
      <div
        v-if="popover"
        ref="popoverRef"
        class="drill-popover"
        role="dialog"
        aria-label="Chart selection actions"
        tabindex="-1"
        :style="{ left: `${popover.left}px`, top: `${popover.top}px` }"
        @mousedown.stop
      >
        <div class="drill-popover-label" :title="popover.label">{{ popover.label }}</div>
        <button
          ref="showRowsBtn"
          type="button"
          class="drill-popover-btn"
          :disabled="!popover.sql"
          @click="showRows"
        >
          Show rows
        </button>
        <div v-if="popover.disabledReason" class="drill-popover-note">{{ popover.disabledReason }}</div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.drill-wrap {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.drill-drawer {
  flex: 0 0 46%;
  min-height: 120px;
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--border);
  background: var(--surface-0);
  overflow: hidden;
}

.drill-drawer-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 3px 8px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
  font-size: 11px;
  flex-shrink: 0;
}

.drill-drawer-title {
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 60%;
}

.drill-drawer-meta {
  color: var(--text-muted);
  white-space: nowrap;
}

.drill-spacer { flex: 1; }

.drill-close-btn {
  background: none;
  border: none;
  color: var(--text-muted);
  cursor: pointer;
  font-size: 12px;
  padding: 0 4px;
}

.drill-close-btn:hover { color: var(--text-primary); }

.drill-drawer-body {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.drill-error {
  margin: 0;
  padding: 8px;
  font-size: 12px;
  color: var(--error, #f85149);
  white-space: pre-wrap;
  overflow: auto;
}

.drill-hint {
  padding: 12px;
  font-size: 12px;
  color: var(--text-muted);
  margin: 0;
}
</style>

<style>
.drill-popover {
  position: fixed;
  z-index: 10000;
  min-width: 170px;
  max-width: 260px;
  padding: 6px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 6px;
  box-shadow: 0 6px 20px rgba(0, 0, 0, 0.45);
  display: flex;
  flex-direction: column;
  gap: 4px;
  outline: none;
}

.drill-popover-label {
  padding: 2px 4px 4px;
  font-size: 11px;
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--text-secondary, var(--text-muted));
  border-bottom: 1px solid var(--border);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.drill-popover-btn {
  display: block;
  width: 100%;
  padding: 5px 8px;
  font-size: 11.5px;
  font-family: inherit;
  text-align: left;
  color: var(--text-primary);
  background: transparent;
  border: none;
  border-radius: 4px;
  cursor: pointer;
}

.drill-popover-btn:hover:not(:disabled),
.drill-popover-btn:focus-visible:not(:disabled) {
  background: var(--accent);
  color: #fff;
  outline: none;
}

.drill-popover-btn:disabled {
  opacity: 0.45;
  cursor: default;
}

.drill-popover-note {
  padding: 2px 4px;
  font-size: 10.5px;
  color: var(--text-muted);
}
</style>
