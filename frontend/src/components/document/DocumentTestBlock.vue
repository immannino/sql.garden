<script setup lang="ts">
import { documentContext } from './context'
import { computed, onUnmounted, ref, watch, inject } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import ParamInputs from '../ParamInputs.vue'
import { useSchemaStore, type TestNode } from '../../stores/schema'
import { useDuckDB } from '../../composables/useDuckDB'
import { useCardRun } from '../../composables/useCardRun'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { setParamValue } from '../../composables/useParams'
import { isReadOnly } from '../../lib/sqlText'

const props = defineProps<{
  node: TestNode
  skippedWrite?: boolean
}>()

const schemaStore = useSchemaStore()
const context = inject(documentContext, null)
const { isReady } = useDuckDB()
const { runTestCard } = useCardRun()
const { sqlSchema, onServer } = useSchemaCompletions(() => props.node.connection)

const localSql = ref(props.node.sql)
const showSql = ref(false)
const isRunning = ref(false)
const runError = ref<string | null>(null)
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

function onSqlChange(v: string) {
  localSql.value = v
  clearSqlTimer()
  sqlTimer = setTimeout(() => {
    sqlTimer = null
    schemaStore.updateTestNode(props.node.id, { sql: localSql.value })
  }, 300)
}

function flushSql() {
  clearSqlTimer()
  if (localSql.value !== props.node.sql) {
    schemaStore.updateTestNode(props.node.id, { sql: localSql.value })
  }
}

const status = computed<'passing' | 'failing' | 'pending'>(() => {
  if (!props.node.history.length) return 'pending'
  return props.node.history[props.node.history.length - 1].passed ? 'passing' : 'failing'
})

const assertionSummary = computed(() => {
  const mode = props.node.assertionMode
  if (mode === 'no_rows') return 'Returns 0 rows'
  const op = props.node.operator ?? '=='
  const val = props.node.expectedValue ?? 0
  return mode === 'scalar_equals' ? `First cell ${op} ${val}` : `Row count ${op} ${val}`
})

const writes = computed(() => !!localSql.value.trim() && !isReadOnly(localSql.value))

async function run() {
  if (!isReady.value || isRunning.value) return
  flushSql()
  isRunning.value = true
  runError.value = null
  try {
    const out = await runTestCard({ ...props.node, sql: localSql.value })
    if (out.error) runError.value = out.error
  } finally {
    isRunning.value = false
  }
}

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

onUnmounted(() => {
  flushSql()
  if (deleteTimer) clearTimeout(deleteTimer)
})
</script>

<template>
  <article class="doc-block doc-test" :data-doc-node-id="node.id">
    <header class="doc-block-header">
      <span class="doc-accent" :style="{ background: node.color }" />
      <span class="doc-kind-badge">TEST</span>
      <h3 class="doc-block-title">{{ node.name }}</h3>
      <span class="doc-test-status" :class="status">
        {{ status === 'passing' ? 'Passed' : status === 'failing' ? 'Failed' : 'Not run' }}
      </span>
      <span class="doc-meta-text">{{ assertionSummary }}</span>
      <span class="doc-spacer" />
      <button type="button" class="doc-btn" @click="showSql = !showSql">{{ showSql ? 'Hide SQL' : 'SQL' }}</button>
      <button type="button" class="doc-btn primary" :disabled="!isReady || isRunning || !localSql.trim()" @click="run">
        {{ isRunning ? 'Running…' : 'Run' }}
      </button>
      <button
        type="button"
        class="doc-btn danger"
        :class="{ confirming: deleteConfirm }"
        @keydown.escape.stop="deleteConfirm = false"
        @click="onDelete"
      >
        {{ deleteConfirm ? (context?.view.value ? 'Remove?' : 'Delete?') : '✕' }}
      </button>
    </header>

    <div v-if="showSql" class="doc-sql-editor">
      <SqlEditor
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
      @change="(n, v) => setParamValue(node.id, n, v)"
      @run="run"
    />

    <div v-if="skippedWrite && writes" class="doc-notice" role="status">
      Skipped by Run all in order because this test's SQL writes data. Use Run above to execute it explicitly.
    </div>

    <pre v-if="runError" class="doc-error">{{ runError }}</pre>
  </article>
</template>

<style scoped>
.doc-test {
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
}

.doc-accent { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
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
.doc-block-title { margin: 0; font-size: 13px; font-weight: 600; color: var(--text-primary); }

.doc-test-status {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: 10px;
  background: var(--surface-0);
  color: var(--text-muted);
}
.doc-test-status.passing { background: rgba(63, 185, 80, 0.16); color: #3fb950; }
.doc-test-status.failing { background: rgba(248, 81, 73, 0.16); color: #f85149; }

.doc-meta-text { font-size: 11px; color: var(--text-muted); }
.doc-spacer { flex: 1; min-width: 8px; }

.doc-btn {
  font-size: 11px;
  padding: 3px 8px;
  border-radius: 5px;
  border: 1px solid var(--border);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
}
.doc-btn:hover:not(:disabled) { color: var(--text-primary); border-color: var(--text-muted); }
.doc-btn:disabled { opacity: 0.45; cursor: default; }
.doc-btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; font-weight: 600; }
.doc-btn.danger.confirming {
  background: rgba(248, 81, 73, 0.16);
  border-color: var(--error, #f85149);
  color: var(--error, #f85149);
}

.doc-sql-editor {
  min-height: 60px;
  max-height: 200px;
  overflow: auto;
  border-top: 1px solid var(--border);
  background: var(--surface-0);
}

.doc-notice {
  padding: 6px 10px;
  font-size: 11.5px;
  color: var(--warning, #d29922);
  background: rgba(210, 153, 34, 0.08);
  border-top: 1px solid rgba(210, 153, 34, 0.25);
}

.doc-error {
  margin: 0;
  padding: 8px 10px;
  font-size: 12px;
  font-family: var(--font-mono, ui-monospace, monospace);
  color: var(--error, #f85149);
  border-top: 1px solid var(--border);
  background: var(--surface-0);
  white-space: pre-wrap;
}
</style>
