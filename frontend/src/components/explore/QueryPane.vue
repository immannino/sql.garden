<script setup lang="ts">
import { computed, ref } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import { useDuckDB } from '../../composables/useDuckDB'
import { paneState, useExplore } from '../../composables/useExplore'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'

const props = defineProps<{ id: string }>()
const emit = defineEmits<{ create: [sql: string] }>()

const { isReady, queryPreview } = useDuckDB()
const { results } = useExplore()
const { sqlSchema } = useSchemaCompletions()

const sql = computed({
  get: () => paneState(props.id).sql ?? '',
  set: (v: string) => { paneState(props.id).sql = v },
})
const result = computed(() => results[props.id])
const error = ref('')
const running = ref(false)
// Enough to read; charts and exports re-run the SQL themselves.
const SHOWN = 500

async function run() {
  const text = sql.value.trim()
  if (!text || running.value || !isReady.value) return
  running.value = true
  error.value = ''
  try {
    results[props.id] = await queryPreview(text, 5000)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
    results[props.id] = undefined
  } finally {
    running.value = false
  }
}

const cell = (v: unknown) => (v === null || v === undefined ? 'NULL' : typeof v === 'object' ? JSON.stringify(v) : String(v))
</script>

<template>
  <div class="query-pane">
    <div class="editor"><SqlEditor v-model="sql" :schema="sqlSchema" @run="run" /></div>
    <div class="bar">
      <button class="pane-btn primary" :disabled="running || !isReady" @click="run">{{ running ? 'Running…' : 'Run' }}</button>
      <span v-if="result" class="meta">{{ result.rowCount.toLocaleString() }} rows · {{ result.durationMs.toFixed(1) }}ms<template v-if="result.rows.length > SHOWN"> · first {{ SHOWN }} shown</template></span>
      <span class="spacer" />
      <button class="pane-btn" :disabled="!sql.trim()" @click="emit('create', sql)">Add to canvas</button>
    </div>
    <div class="results">
      <pre v-if="error" class="error">{{ error }}</pre>
      <table v-else-if="result && result.columns.length">
        <thead><tr><th v-for="c in result.columns" :key="c">{{ c }}</th></tr></thead>
        <tbody>
          <tr v-for="(row, i) in result.rows.slice(0, SHOWN)" :key="i">
            <td v-for="c in result.columns" :key="c">{{ cell(row[c]) }}</td>
          </tr>
        </tbody>
      </table>
      <p v-else class="hint">Write a query and press Run.</p>
    </div>
  </div>
</template>

<style scoped>
.query-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.editor { flex: 0 0 38%; min-height: 60px; overflow: hidden; border-bottom: 1px solid var(--border); }
.bar { display: flex; align-items: center; gap: 8px; padding: 4px 8px; border-bottom: 1px solid var(--border); }
.meta { font-size: 11px; color: var(--text-muted); white-space: nowrap; overflow: hidden; }
.spacer { flex: 1; }
.results { flex: 1; overflow: auto; min-height: 0; }
.error { margin: 0; padding: 8px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
table { border-collapse: collapse; font-size: 11.5px; font-family: var(--font-mono, ui-monospace, monospace); }
th, td { padding: 3px 10px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
th { position: sticky; top: 0; background: var(--surface-1); }
</style>
