<script setup lang="ts">
import ColumnName from './ColumnName.vue'
import { useRenameCard } from '../composables/useRenameCard'
import { useTables } from '../composables/useTables'
import { COLUMN_TYPES, defaultCastExpr, reshapeStatements } from '../lib/columns'
import { boundSql } from '../composables/useParams'
import { snapshotTable } from '../composables/useSnapshot'
import AppSelect from './AppSelect.vue'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useDataPanel } from '../composables/useDataPanel'
import { useSchemaStore } from '../stores/schema'
import { useDuckDB } from '../composables/useDuckDB'
import { useQueryResults } from '../composables/useQueryResults'
import { IS_DESKTOP } from '../lib/env'
import { SaveTableData } from '../../bindings/sql.garden/app'

const { panelNodeId, openPanel, closePanel } = useDataPanel()
const schemaStore = useSchemaStore()
const { exec, getTableInfo, query, queryPreview } = useDuckDB()
const { setResult } = useQueryResults()

const node = computed(() => {
  if (!panelNodeId.value) return null
  const n = schemaStore.nodes.find((n) => n.id === panelNodeId.value)
  if (!n) return null
  return (n.kind === 'data' || n.kind === 'table') ? n : null
})

watch(node, (n) => { if (!n) closePanel() })
watch(() => node.value?.id, () => {
  editingCol.value = null
  editExpr.value = ''
  editError.value = null
})

// ── Edit state ────────────────────────────────────────────────────────────────
const editingCol = ref<string | null>(null)
const editType = ref('DOUBLE')
const editExpr = ref('')
const editError = ref<string | null>(null)
const isApplying = ref(false)
const isRemoving = ref(false)

const TYPE_OPTIONS = COLUMN_TYPES

// ── Table name ────────────────────────────────────────────────────────────────
const { renameCard } = useRenameCard()
const newName = ref<string | null>(null)
const nameError = ref('')
watch(panelNodeId, () => { newName.value = null; nameError.value = '' })

async function commitName() {
  const target = node.value
  const name = newName.value?.trim()
  newName.value = null
  if (!target || !name || name === target.name) return
  nameError.value = await renameCard(target, name)
  // A table's card takes its name as its id, which closes the panel on the way.
  const renamed = schemaStore.nodes.find((n) => n.name === (nameError.value ? target.name : name))
  if (renamed) openPanel(renamed.id)
  void useTables().invalidate()
}

function hasCast(colName: string) {
  return !!node.value?.columnCasts?.[colName]
}

function startEdit(colName: string) {
  editingCol.value = colName
  editError.value = null
  const existing = node.value?.columnCasts?.[colName]
  if (existing) {
    editType.value = existing.type
    editExpr.value = existing.expr
  } else {
    editType.value = 'DOUBLE'
    updateExprDefault(colName, 'DOUBLE')
  }
}

function cancelEdit() {
  editingCol.value = null
  editError.value = null
}

function updateExprDefault(colName: string, type: string) {
  const current = node.value?.columns.find((c) => c.name === colName)?.type ?? ''
  editExpr.value = defaultCastExpr(colName, current, type)
}

function onTypeChange() {
  if (editingCol.value) updateExprDefault(editingCol.value, editType.value)
}

async function applyEdit() {
  const colName = editingCol.value
  // Held: the panel can move to another node while this runs.
  const target = node.value
  if (!colName || !target) return
  const castType = editType.value
  const castExpr = editExpr.value.trim()
  editError.value = null
  isApplying.value = true
  const safe = target.name.replace(/"/g, '""')
  const safeCol = colName.replace(/"/g, '""')
  const alterSQL = castExpr
    ? `ALTER TABLE "${safe}" ALTER COLUMN "${safeCol}" TYPE ${castType} USING (${castExpr})`
    : `ALTER TABLE "${safe}" ALTER COLUMN "${safeCol}" TYPE ${castType}`
  try {
    await exec(alterSQL)
    const columns = await getTableInfo(target.name)
    const newCasts = { ...(target.columnCasts ?? {}), [colName]: { type: castType, expr: castExpr } }
    if (target.kind === 'data') {
      schemaStore.updateDataNode(target.id, { columns, columnCasts: newCasts })
    } else {
      schemaStore.updateTableNode(target.id, { columns, columnCasts: newCasts })
    }
    const preview = await queryPreview(`SELECT * FROM "${safe}"`)
    setResult(target.id, {
      columns: preview.columns,
      columnTypes: preview.columnTypes,
      rows: preview.rows,
      totalRows: preview.rowCount,
      truncated: preview.truncated,
      error: null,
      isRunning: false,
    })
    if (node.value?.id === target.id) editingCol.value = null
    if (IS_DESKTOP) {
      await SaveTableData(target.name).catch(console.warn)
    }
  } catch (err) {
    if (node.value?.id === target.id) editError.value = err instanceof Error ? err.message : String(err)
  } finally {
    isApplying.value = false
  }
}

async function removeCast(colName: string) {
  const n = node.value
  if (!n || n.kind !== 'data') return
  isRemoving.value = true
  editError.value = null

  const newCasts = { ...(n.columnCasts ?? {}) }
  delete newCasts[colName]

  // Re-materialize from source to restore the original column type
  const sourceNode = n.sourceId
    ? schemaStore.nodes.find((nd) => nd.id === n.sourceId)
    : null
  const sql = (sourceNode?.kind === 'query' ? sourceNode.sql : n.sourceSql)?.trim().replace(/;+$/, '')

  if (sql) {
    const safe = n.name.replace(/"/g, '""')
    try {
      const connection = sourceNode?.kind === 'query' ? sourceNode.connection : n.sourceConnection
      await snapshotTable(n.name, boundSql({ id: sourceNode?.id, sql, connection }), connection)
      for (const statement of reshapeStatements(n.name, n)) await exec(statement).catch(console.warn)
      for (const [cn, cast] of Object.entries(newCasts)) {
        const sc = cn.replace(/"/g, '""')
        const s = cast.expr
          ? `ALTER TABLE "${safe}" ALTER COLUMN "${sc}" TYPE ${cast.type} USING (${cast.expr})`
          : `ALTER TABLE "${safe}" ALTER COLUMN "${sc}" TYPE ${cast.type}`
        await exec(s).catch(console.warn)
      }
      const [columns, countResult, preview] = await Promise.all([
        getTableInfo(n.name),
        query(`SELECT COUNT(*) AS n FROM "${safe}"`),
        queryPreview(`SELECT * FROM "${safe}"`),
      ])
      schemaStore.updateDataNode(n.id, { columns, rowCount: Number(countResult.rows[0]?.n ?? 0), columnCasts: newCasts })
      setResult(n.id, {
        columns: preview.columns,
        columnTypes: preview.columnTypes,
        rows: preview.rows,
        totalRows: preview.rowCount,
        truncated: preview.truncated,
        error: null,
        isRunning: false,
      })
      if (IS_DESKTOP) {
        await SaveTableData(n.name).catch(console.warn)
      }
    } catch (err) {
      if (node.value?.id === n.id) editError.value = err instanceof Error ? err.message : String(err)
    }
  } else {
    schemaStore.updateDataNode(n.id, { columnCasts: newCasts })
  }

  if (!editError.value && node.value?.id === n.id) editingCol.value = null // keep the form to show why
  isRemoving.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    if (editingCol.value) cancelEdit()
    else closePanel()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Transition name="panel-slide">
    <div v-if="node" class="props-panel" @mousedown.stop>
      <!-- Header -->
      <div class="pp-header">
        <!-- Cylinder icon for DataNode -->
        <svg v-if="node.kind === 'data'" class="pp-header-icon" viewBox="0 0 14 16" fill="none">
          <ellipse cx="7" cy="3.5" rx="5" ry="2" stroke="currentColor" stroke-width="1.3"/>
          <path d="M2 3.5v9c0 1.1 2.24 2 5 2s5-.9 5-2v-9" stroke="currentColor" stroke-width="1.3"/>
          <path d="M2 8c0 1.1 2.24 2 5 2s5-.9 5-2" stroke="currentColor" stroke-width="1.3" opacity="0.5"/>
        </svg>
        <!-- Table grid icon for TableNode -->
        <svg v-else class="pp-header-icon" viewBox="0 0 16 16" fill="none">
          <rect x="1" y="1" width="14" height="14" rx="2" stroke="currentColor" stroke-width="1.3"/>
          <line x1="1" y1="5.5" x2="15" y2="5.5" stroke="currentColor" stroke-width="1.3"/>
          <line x1="5.5" y1="5.5" x2="5.5" y2="15" stroke="currentColor" stroke-width="1.3"/>
        </svg>
        <input
          v-if="newName !== null"
          v-model="newName"
          class="pp-header-title pp-name-input"
          aria-label="Table name"
          spellcheck="false"
          :ref="(el) => (el as HTMLInputElement | null)?.focus()"
          @keydown.enter.prevent="commitName"
          @keydown.escape.stop="newName = null"
          @blur="commitName"
        />
        <template v-else>
          <span class="pp-header-title" title="Double-click to rename" @dblclick="newName = node.name">{{ node.name }}</span>
          <button class="pp-rename" @click="newName = node.name">Rename</button>
        </template>
        <button class="pp-close" title="Close (Esc)" @click="closePanel">
          <svg viewBox="0 0 10 10" fill="none">
            <path d="M2 2l6 6M8 2l-6 6" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
          </svg>
        </button>
      </div>

      <div class="pp-body">
        <!-- ── Columns ─────────────────────────────────────────────────────── -->
        <section class="pp-section">
          <div v-if="nameError" class="edit-error">{{ nameError }}</div>
          <div class="pp-section-label">Columns</div>

          <div v-if="node.columns.length" class="col-list">
            <div
              v-for="col in node.columns"
              :key="col.name"
              class="col-entry"
              :class="{ editing: editingCol === col.name }"
            >
              <!-- Row header -->
              <div class="col-row-header" @click="editingCol === col.name ? cancelEdit() : startEdit(col.name)">
                <ColumnName class="col-name" :table="node.name" :column="col.name" :type="col.type" />
                <span class="col-type" :class="{ 'col-type-cast': hasCast(col.name) }">
                  {{ col.type }}
                </span>
                <svg v-if="hasCast(col.name)" class="cast-indicator" viewBox="0 0 8 8" fill="none" title="Type cast applied">
                  <circle cx="4" cy="4" r="3" stroke="currentColor" stroke-width="1.1"/>
                  <path d="M2.5 4l1 1 2-2" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"/>
                </svg>
                <svg class="col-chevron" :class="{ open: editingCol === col.name }" viewBox="0 0 8 8" fill="none">
                  <path d="M2 3l2 2 2-2" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/>
                </svg>
              </div>

              <!-- Edit form (expands inline) -->
              <div v-if="editingCol === col.name" class="col-edit-form" @mousedown.stop @click.stop>
                <div class="form-row">
                  <label class="form-label">Type</label>
                  <AppSelect v-model="editType" class="type-select" @change="onTypeChange">
                    <option v-for="t in TYPE_OPTIONS" :key="t" :value="t">{{ t }}</option>
                  </AppSelect>
                </div>

                <details class="transform" :open="hasCast(col.name)">
                  <summary>Transform with SQL</summary>
                  <div class="form-row">
                    <label class="form-label">
                      USING expression
                      <span class="form-label-hint">optional</span>
                    </label>
                    <input
                      v-model="editExpr"
                      class="expr-input"
                      placeholder="e.g. regexp_replace(&quot;col&quot;, '[$,]', '', 'g')::DOUBLE"
                      spellcheck="false"
                      @keydown.enter.prevent="applyEdit"
                      @keydown.esc="cancelEdit"
                    />
                  </div>
                </details>

                <div v-if="editError" class="edit-error">{{ editError }}</div>

                <div class="form-actions">
                  <button
                    v-if="hasCast(col.name) && node.kind === 'data'"
                    class="action-btn remove-btn"
                    :disabled="isRemoving"
                    @click="removeCast(col.name)"
                  >
                    {{ isRemoving ? 'Removing…' : 'Remove cast' }}
                  </button>
                  <span class="actions-spacer" />
                  <button class="action-btn cancel-btn" @click="cancelEdit">Cancel</button>
                  <button class="action-btn apply-btn" :disabled="isApplying" @click="applyEdit">
                    {{ isApplying ? 'Applying…' : 'Apply' }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <div v-else class="empty-note">No columns</div>
        </section>

        <div class="pp-hint">
          Double-click a column's name to rename it. Click its row to change its type. If values need cleaning first, such as commas in numbers, use Transform with SQL.
        </div>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.props-panel {
  position: fixed;
  top: 44px;
  right: 0;
  bottom: 0;
  width: 290px;
  background: var(--surface-1);
  border-left: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  z-index: 50;
  box-shadow: -4px 0 20px rgba(0, 0, 0, 0.25);
}

.panel-slide-enter-active, .panel-slide-leave-active { transition: transform 0.2s ease, opacity 0.2s ease; }
.panel-slide-enter-from, .panel-slide-leave-to { transform: translateX(20px); opacity: 0; }

/* ── Header ──────────────────────────────────────────────────────────────── */
.pp-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.pp-header-icon {
  width: 14px;
  height: 16px;
  color: var(--text-muted);
  flex-shrink: 0;
}

.pp-rename { flex-shrink: 0; padding: 1px 8px; font-size: 11px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 4px; cursor: pointer; }
.pp-name-input { min-width: 0; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--accent); border-radius: 4px; padding: 1px 6px; }
.transform summary { font-size: 11px; color: var(--text-muted); cursor: pointer; margin-bottom: 4px; }
.pp-header-title {
  flex: 1;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-primary);
  font-family: var(--font-mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pp-close {
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: none;
  border: none;
  border-radius: 4px;
  cursor: pointer;
  color: var(--text-muted);
  flex-shrink: 0;
}
.pp-close svg { width: 10px; height: 10px; }
.pp-close:hover { background: var(--surface-2); color: var(--text-primary); }

/* ── Body ────────────────────────────────────────────────────────────────── */
.pp-body {
  flex: 1;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--border) transparent;
}

.pp-section {
  padding: 12px;
  border-bottom: 1px solid var(--border);
}

.pp-section-label {
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--text-muted);
  margin-bottom: 8px;
}

.pp-hint {
  padding: 10px 12px;
  font-size: 10.5px;
  color: var(--text-muted);
  line-height: 1.5;
}

/* ── Column list ─────────────────────────────────────────────────────────── */
.col-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.col-entry {
  border-radius: 5px;
  border: 1px solid transparent;
  overflow: hidden;
  transition: border-color 0.12s;
}
.col-entry.editing {
  border-color: var(--border);
  background: var(--surface-0);
}

.col-row-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 8px;
  border-radius: 5px;
  cursor: pointer;
  transition: background 0.1s;
}
.col-row-header:hover { background: var(--surface-2); }
.col-entry.editing .col-row-header { border-radius: 5px 5px 0 0; background: var(--surface-2); }

.col-name {
  flex: 1;
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.col-type {
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-muted);
  text-transform: uppercase;
  flex-shrink: 0;
}
.col-type-cast { color: var(--accent); }

.cast-indicator {
  width: 10px;
  height: 10px;
  color: var(--accent);
  flex-shrink: 0;
}

.col-chevron {
  width: 8px;
  height: 8px;
  color: var(--text-muted);
  flex-shrink: 0;
  transition: transform 0.15s;
}
.col-chevron.open { transform: rotate(180deg); }

/* ── Edit form ───────────────────────────────────────────────────────────── */
.col-edit-form {
  padding: 8px 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  border-top: 1px solid var(--border);
}

.form-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.form-label {
  font-size: 10px;
  font-weight: 600;
  color: var(--text-muted);
  display: flex;
  align-items: center;
  gap: 5px;
}

.form-label-hint {
  font-weight: 400;
  font-style: italic;
  opacity: 0.75;
}

.type-select {
  font-size: 11px;
  font-family: var(--font-mono);
  background: var(--surface-1);
  border: 1px solid var(--border);
  color: var(--text-primary);
  border-radius: 4px;
  padding: 4px 6px;
  cursor: pointer;
  outline: none;
}
.type-select:focus { border-color: var(--accent); }

.expr-input {
  width: 100%;
  font-size: 10.5px;
  font-family: var(--font-mono);
  background: var(--surface-1);
  border: 1px solid var(--border);
  color: var(--text-primary);
  border-radius: 4px;
  padding: 5px 7px;
  outline: none;
  box-sizing: border-box;
  resize: vertical;
  min-height: 32px;
}
.expr-input:focus { border-color: var(--accent); }

.edit-error {
  font-size: 10px;
  font-family: var(--font-mono);
  color: var(--error);
  background: rgba(248, 81, 73, 0.07);
  border: 1px solid rgba(248, 81, 73, 0.2);
  border-radius: 4px;
  padding: 4px 7px;
  line-height: 1.4;
}

.form-actions {
  display: flex;
  align-items: center;
  gap: 5px;
}

.actions-spacer { flex: 1; }

.action-btn {
  padding: 3px 10px;
  font-size: 11px;
  border-radius: 4px;
  cursor: pointer;
  border: 1px solid var(--border);
  transition: background 0.1s, color 0.1s;
}
.action-btn:disabled { opacity: 0.6; cursor: not-allowed; }

.cancel-btn {
  background: none;
  color: var(--text-muted);
}
.cancel-btn:hover { background: var(--surface-2); color: var(--text-primary); }

.apply-btn {
  background: var(--accent);
  border-color: var(--accent);
  color: white;
}
.apply-btn:hover:not(:disabled) { opacity: 0.85; }

.remove-btn {
  background: none;
  color: var(--error, #f85149);
  border-color: rgba(248, 81, 73, 0.35);
  font-size: 10.5px;
  padding: 3px 8px;
}
.remove-btn:hover:not(:disabled) { background: rgba(248, 81, 73, 0.08); }

.empty-note {
  font-size: 11px;
  color: var(--text-muted);
  font-style: italic;
  text-align: center;
  padding: 12px;
}
</style>
