<script setup lang="ts">
import { takeEditorFocus } from '../../composables/useEditorFocus'
import type { DocDisplay } from '../../lib/presentation'
import { documentContext } from './context'
import { computed, nextTick, onMounted, onUnmounted, ref, watch, inject } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import ParamInputs from '../ParamInputs.vue'
import ResultsTable from '../ResultsTable.vue'
import ConnectionSelect from '../ConnectionSelect.vue'
import { useSchemaStore, type QueryNode } from '../../stores/schema'
import { useQueryResults } from '../../composables/useQueryResults'
import { useDuckDB } from '../../composables/useDuckDB'
import { useCardRun } from '../../composables/useCardRun'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { setParamValue } from '../../composables/useParams'
import { useRenameCard } from '../../composables/useRenameCard'
import { dropServerTable } from '../../composables/useServerTables'
import { IS_DESKTOP } from '../../lib/env'
import { isReadOnly } from '../../lib/sqlText'
import { boundSql } from '../../composables/useParams'
import { rowCountLabel } from '../../lib/rows'
import { formatDuration } from '../../lib/duration'
import type { Connection } from '../../lib/connection'

const props = defineProps<{
  node: QueryNode
  /** Marked when "Run all in order" skipped this card because its SQL writes. */
  skippedWrite?: boolean
}>()

const emit = defineEmits<{
  'add-chart': [sourceId: string]
}>()

const schemaStore = useSchemaStore()
const context = inject(documentContext, null)
const { renameCard } = useRenameCard()
const { isReady } = useDuckDB()
const { results } = useQueryResults()
const { runQueryCard } = useCardRun()
const { sqlSchema, onServer } = useSchemaCompletions(() => props.node.connection)

const localSql = ref(props.node.sql)
// A named view chooses for itself what a query shows.
const display = computed(() => {
  const view = context?.view.value
  return view ? view.show?.[props.node.id] : props.node.docDisplay
})
const showSql = computed(() => display.value !== 'result')
const showResult = computed(() => display.value !== 'sql')

function setDisplay(next: DocDisplay | undefined) {
  flushSql()
  const view = context?.view.value
  if (view) schemaStore.setViewDisplay(view.id, props.node.id, next)
  else schemaStore.setDocDisplay(props.node.id, next)
}
const DISPLAYS = [
  { value: undefined, label: 'Both', title: 'Show the SQL and its result' },
  { value: 'result' as const, label: 'Result', title: 'Show only the result' },
  { value: 'sql' as const, label: 'SQL', title: 'Show only the SQL' },
]
let sqlTimer: ReturnType<typeof setTimeout> | null = null

function clearSqlTimer() {
  if (sqlTimer) { clearTimeout(sqlTimer); sqlTimer = null }
}

watch(() => props.node.sql, (v) => {
  if (v !== localSql.value) {
    clearSqlTimer()
    localSql.value = v
  }
})

// Reloaded from disk: sync SQL without running anything automatically.
watch(() => schemaStore.reloadGeneration, () => {
  clearSqlTimer()
  localSql.value = props.node.sql
})

function onSqlChange(value: string) {
  localSql.value = value
  clearSqlTimer()
  sqlTimer = setTimeout(() => {
    sqlTimer = null
    schemaStore.updateQuerySql(props.node.id, localSql.value, true)
  }, 300)
}

function flushSql() {
  clearSqlTimer()
  if (localSql.value !== props.node.sql) {
    schemaStore.updateQuerySql(props.node.id, localSql.value, true)
  }
}

const result = computed(() => results[props.node.id] ?? null)
const isRunning = computed(() => !!result.value?.isRunning)
const writes = computed(() => !!localSql.value.trim() && !isReadOnly(localSql.value))
const totalRows = computed(() => result.value ? (result.value.totalRows ?? result.value.rows.length) : 0)
const summaryLabel = computed(() => {
  const r = result.value
  if (!r || r.isRunning || r.error) return ''
  const rows = `${rowCountLabel(totalRows.value, r.more)} ${totalRows.value === 1 ? 'row' : 'rows'}`
  return r.durationMs !== undefined ? `${rows} · ${formatDuration(r.durationMs)}` : rows
})

/** The SQL with its variables filled in, for copying; as written if one is missing. */
const copySql = computed(() => {
  try { return boundSql(props.node, localSql.value) } catch { return localSql.value }
})

async function run() {
  if (!isReady.value || isRunning.value) return
  flushSql()
  if (!localSql.value.trim()) return
  await runQueryCard(props.node, localSql.value)
}

function onParamChange(name: string, value: string) {
  setParamValue(props.node.id, name, value)
}

function setConnection(c: Connection | undefined) {
  if (props.node.asTable && (!c || c.schema)) {
    schemaStore.setAsTable(props.node.id, false)
    void dropServerTable(props.node.name)
  }
  schemaStore.setConnection(props.node.id, c)
}

// ── Rename ────────────────────────────────────────────────────────────────────
const isRenaming = ref(false)
const renameValue = ref('')
const renameInputRef = ref<HTMLInputElement | null>(null)

function startRename() {
  isRenaming.value = true
  renameValue.value = props.node.name
  nextTick(() => renameInputRef.value?.select())
}

function commitRename() {
  if (!isRenaming.value) return
  const next = renameValue.value.trim()
  isRenaming.value = false
  if (!next || next === props.node.name) return
  flushSql()
  void renameCard(props.node, next).then((failed) => { if (failed) console.warn('Rename failed:', failed) })
}

function onRenameKey(e: KeyboardEvent) {
  if (e.key === 'Enter') { e.preventDefault(); commitRename() }
  if (e.key === 'Escape') { isRenaming.value = false }
}

// ── Delete (two-click confirm) ────────────────────────────────────────────────
const deleteConfirm = ref(false)
let deleteTimer: ReturnType<typeof setTimeout> | null = null

function onDelete(e: MouseEvent) {
  if (!deleteConfirm.value) {
    deleteConfirm.value = true
    ;(e?.currentTarget as HTMLElement | null)?.focus()
    deleteTimer = setTimeout(() => { deleteConfirm.value = false }, 3000)
    return
  }
  if (deleteTimer) clearTimeout(deleteTimer)
  if (context?.view.value) context.removeFromView(props.node.id)
  else schemaStore.removeNode(props.node.id)
}

const editorRef = ref<InstanceType<typeof SqlEditor> | null>(null)
onMounted(() => {
  if (takeEditorFocus(props.node.id)) nextTick(() => editorRef.value?.focus?.())
})

onUnmounted(() => {
  flushSql()
  if (deleteTimer) clearTimeout(deleteTimer)
})
</script>

<template>
  <article class="doc-block doc-query" :data-doc-node-id="node.id">
    <header class="doc-block-header">
      <span class="doc-accent" :style="{ background: node.color }" />
      <span class="doc-kind-badge">SQL</span>
      <input
        v-if="isRenaming"
        ref="renameInputRef"
        v-model="renameValue"
        class="doc-rename-input"
        aria-label="Query name"
        @keydown="onRenameKey"
        @blur="commitRename"
      />
      <h3 v-else class="doc-block-title" title="Double-click to rename" @dblclick="startRename">{{ node.name }}</h3>
      <span v-if="node.file" class="doc-meta-chip" :title="node.file">{{ node.file }}</span>
      <span v-if="node.isView" class="doc-meta-chip">VIEW</span>
      <span v-if="node.asTable" class="doc-meta-chip">TABLE</span>
      <span class="doc-spacer" />
      <ConnectionSelect v-if="IS_DESKTOP" :value="node.connection" @change="setConnection" />
      <span class="doc-display" role="group" aria-label="What this query shows">
        <button
          v-for="d in DISPLAYS"
          :key="d.label"
          type="button"
          class="doc-btn"
          :title="d.title"
          :aria-pressed="display === d.value"
          @click="setDisplay(d.value)"
        >{{ d.label }}</button>
      </span>
      <button type="button" class="doc-btn" title="Add a chart of this query's results" @click="emit('add-chart', node.id)">+ Chart</button>
      <button
        type="button"
        class="doc-btn primary"
        :disabled="!isReady || isRunning || !localSql.trim()"
        @click="run"
      >
        {{ isRunning ? 'Running…' : 'Run' }}
      </button>
      <button
        type="button"
        class="doc-btn danger"
        :class="{ confirming: deleteConfirm }"
        :title="deleteConfirm ? 'Click again to delete' : context?.view.value ? 'Remove from this view' : 'Delete query'"
        @keydown.escape.stop="deleteConfirm = false"
        @click="onDelete"
      >
        {{ deleteConfirm ? (context?.view.value ? 'Remove?' : 'Delete?') : '✕' }}
      </button>
    </header>

    <div v-if="showSql" class="doc-sql-editor" :inert="context?.editing.value === false">
      <SqlEditor
        ref="editorRef"
        :model-value="localSql"
        :schema="sqlSchema"
        :postgres="onServer"
        @update:model-value="onSqlChange"
        @run="run"
      />
    </div>

    <ParamInputs
      :sql="localSql"
      :card-id="node.id"
      @change="onParamChange"
      @run="run"
    />

    <div v-if="skippedWrite && writes" class="doc-notice" role="status">
      Skipped by Run all in order because this query writes data. Use Run above to execute it explicitly.
    </div>

    <!-- An error shows even when the result is hidden. -->
    <div v-if="showResult || result?.error" class="doc-results">
      <pre v-if="result?.error" class="doc-error">{{ result.error }}</pre>
      <p v-else-if="isRunning" class="doc-hint">Running…</p>
      <div v-else-if="result && result.columns.length" class="doc-table-wrap">
        <ResultsTable
          :state-key="`doc:${node.id}`"
          :columns="result.columns"
          :column-types="result.columnTypes"
          :rows="result.rows"
          :total-rows="result.totalRows"
          :more="result.more"
          :truncated="result.truncated"
          :max-display-rows="500"
          :sql="copySql"
        >
          <template #toolbar-left>
            <span v-if="summaryLabel" class="doc-result-meta">{{ summaryLabel }}</span>
          </template>
        </ResultsTable>
      </div>
      <p v-else-if="result" class="doc-hint">Query ran — 0 columns returned. {{ summaryLabel }}</p>
      <p v-else class="doc-hint">Not run yet — press Run or Run all in order.</p>
    </div>
  </article>
</template>

<style scoped>
.doc-query {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  overflow: hidden;
}

.doc-block-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border);
}

.doc-accent {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.doc-kind-badge {
  font-size: 9.5px;
  font-weight: 700;
  letter-spacing: 0.04em;
  padding: 1px 5px;
  border-radius: 3px;
  background: var(--surface-0);
  color: var(--text-muted);
  border: 1px solid var(--border);
}

.doc-block-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  cursor: text;
}

.doc-rename-input {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--accent);
  border-radius: 4px;
  padding: 1px 6px;
  outline: none;
}

.doc-meta-chip {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 10px;
  color: var(--text-muted);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 1px 5px;
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.doc-spacer { flex: 1; min-width: 8px; }

.doc-btn {
  font-size: 11px;
  padding: 3px 8px;
  border-radius: 5px;
  border: 1px solid var(--border);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
  white-space: nowrap;
}
.doc-btn:hover:not(:disabled) { color: var(--text-primary); border-color: var(--text-muted); }
.doc-btn:disabled { opacity: 0.45; cursor: default; }
.doc-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
  font-weight: 600;
}
.doc-btn.danger.confirming {
  background: rgba(248, 81, 73, 0.16);
  border-color: var(--error, #f85149);
  color: var(--error, #f85149);
}

.doc-display { display: inline-flex; }
.doc-display .doc-btn { border-radius: 0; margin-left: -1px; }
.doc-display .doc-btn:first-child { border-radius: 5px 0 0 5px; margin-left: 0; }
.doc-display .doc-btn:last-child { border-radius: 0 5px 5px 0; }
.doc-display .doc-btn[aria-pressed='true'] { background: var(--surface-0); color: var(--text-primary); font-weight: 600; }

.doc-sql-editor {
  min-height: 72px;
  max-height: 280px;
  overflow: auto;
  border-bottom: 1px solid var(--border);
  background: var(--surface-0);
}
.doc-sql-editor :deep(.cm-editor) {
  min-height: 72px;
  max-height: 280px;
}

.doc-notice {
  padding: 6px 10px;
  font-size: 11.5px;
  color: var(--warning, #d29922);
  background: rgba(210, 153, 34, 0.08);
  border-bottom: 1px solid rgba(210, 153, 34, 0.25);
}

.doc-results {
  background: var(--surface-0);
}

/* As tall as its rows, up to a cap where the table starts to scroll. */
.doc-table-wrap {
  max-height: 260px;
  display: flex;
  flex-direction: column;
}
.doc-table-wrap :deep(.rt-root),
.doc-table-wrap :deep(.rt-scroll) {
  flex: 0 1 auto;
  height: auto;
}

.doc-result-meta {
  font-size: 10.5px;
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--text-muted);
  margin-right: 4px;
}

.doc-error {
  margin: 0;
  padding: 10px 12px;
  font-size: 12px;
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--error, #f85149);
  white-space: pre-wrap;
  overflow-x: auto;
}

.doc-hint {
  margin: 0;
  padding: 12px;
  font-size: 12px;
  color: var(--text-muted);
}
</style>
