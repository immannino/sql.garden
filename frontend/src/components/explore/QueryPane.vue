<script setup lang="ts">
import AppSelect from '../AppSelect.vue'
import { computed, onMounted, ref } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import { useDuckDB } from '../../composables/useDuckDB'
import { paneState, useExplore } from '../../composables/useExplore'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { useTables } from '../../composables/useTables'
import { IS_DESKTOP } from '../../lib/env'
import { isReadOnly } from '../../lib/sqlText'

const props = defineProps<{ id: string; readonly?: boolean }>()
const emit = defineEmits<{ create: [sql: string] }>()

const { isReady } = useDuckDB()
const { results, runs, run: start, cancel, every, tabEvery } = useExplore()
const { sqlSchema } = useSchemaCompletions()

const sql = computed({
  get: () => paneState(props.id).sql ?? '',
  set: (v: string) => { paneState(props.id).sql = v },
})
// Run against a connected database: its tables need no prefix. Connections are
// desktop only.
const { tables, targets, refresh } = useTables()
const target = computed(() => (IS_DESKTOP ? paneState(props.id).target : undefined))
const same = (a?: { catalog: string; schema: string }, b?: { catalog: string; schema: string }) =>
  a?.catalog === b?.catalog && a?.schema === b?.schema
// A saved choice stays listed even while its connection is down.
const choices = computed(() => {
  const t = target.value
  return t && !targets.value.some((o) => same(o, t)) ? [...targets.value, t] : targets.value
})
const chosen = computed(() => (target.value ? choices.value.findIndex((o) => same(o, target.value)) : -1))
function choose(e: Event) {
  const i = Number((e.target as HTMLSelectElement).value)
  paneState(props.id).target = i < 0 ? undefined : { ...choices.value[i] }
}
const completions = computed(() => {
  const t = target.value
  if (!t) return sqlSchema.value
  const theirs = tables.value.filter((x) => same(x, t)).map((x) => [x.table, x.columns.map((c) => c.name)])
  return { ...sqlSchema.value, ...Object.fromEntries(theirs) }
})
onMounted(() => { if (IS_DESKTOP) refresh() })

const result = computed(() => results[props.id])
const state = computed(() => runs[props.id])
const error = computed(() => state.value?.error ?? '')
const running = computed(() => !!state.value?.running)
// Enough to read; charts and exports re-run the SQL themselves.
const SHOWN = 500

const editor = ref<InstanceType<typeof SqlEditor> | null>(null)
const hasSelection = ref(false)
// The highlighted text when there is some, otherwise all of it.
function run() {
  if (!isReady.value) return
  start(props.id, editor.value?.selection() || sql.value, target.value)
}

const EVERY = [5, 30, 60, 300]
const everyLabel = (s: number) => (!s ? 'Off' : s < 60 ? `${s}s` : `${s / 60}m`)
const seconds = computed(() => every[props.id] ?? tabEvery.value)
// A timer only repeats reads.
const writes = computed(() => !!state.value?.last && !isReadOnly(state.value.last.sql))
function setEvery(e: Event) {
  const v = (e.target as HTMLSelectElement).value
  if (v === '') delete every[props.id]
  else every[props.id] = Number(v)
}

const cell = (v: unknown) => (v === null || v === undefined ? 'NULL' : typeof v === 'object' ? JSON.stringify(v) : String(v))
</script>

<template>
  <div class="query-pane">
    <div v-if="!readonly" class="editor"><SqlEditor ref="editor" v-model="sql" :schema="completions" @run="run" @selection="hasSelection = $event" /></div>
    <div class="bar">
      <button v-if="running && IS_DESKTOP" class="pane-btn" @click="cancel(id)">Cancel</button>
      <button v-else class="pane-btn primary" :disabled="running || !isReady || !sql.trim()" @click="run">{{ running ? 'Running…' : hasSelection ? 'Run selection' : 'Run' }}</button>
      <AppSelect v-if="IS_DESKTOP && !readonly" :value="chosen" aria-label="Run against" title="Run against" @focus="refresh" @change="choose">
        <option :value="-1">Local</option>
        <option v-for="(o, i) in choices" :key="i" :value="i">{{ o.catalog }} · {{ o.schema }}</option>
      </AppSelect>
      <AppSelect :value="every[id] ?? ''" aria-label="Re-run every" :title="writes && seconds ? 'Only queries that read are re-run' : 'Re-run the last query on a timer'" @change="setEvery">
        <option value="">Re-run: {{ everyLabel(tabEvery) }} (tab)</option>
        <option value="0">Re-run: Off</option>
        <option v-for="s in EVERY" :key="s" :value="s">Re-run: {{ everyLabel(s) }}</option>
      </AppSelect>
      <span v-if="running" class="meta">Running…</span>
      <span v-else-if="state?.cancelled" class="meta">Cancelled</span>
      <span v-else-if="writes && seconds" class="meta">Not re-run: it writes</span>
      <span v-else-if="result" class="meta">{{ result.rowCount.toLocaleString() }} rows · {{ result.durationMs.toFixed(1) }}ms<template v-if="result.rows.length > SHOWN"> · first {{ SHOWN }} shown</template></span>
      <span class="spacer" />
      <button v-if="!readonly"  class="pane-btn" :disabled="!sql.trim() || !!target"
        :title="target ? 'Canvas cards need full table names: choose Local and write them out' : undefined"
        @click="emit('create', sql)">Add to canvas</button>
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
      <p v-else class="hint">{{ readonly ? (sql.trim() ? 'Press Run to load this.' : 'No query here.') : 'Write a query and press Run.' }}</p>
    </div>
  </div>
</template>

<style scoped>
.query-pane { display: flex; flex-direction: column; height: 100%; min-height: 0; }
.editor { flex: 0 0 38%; min-height: 60px; overflow: hidden; border-bottom: 1px solid var(--border); }
.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 4px 8px; border-bottom: 1px solid var(--border); }
.meta { font-size: 11px; color: var(--text-muted); white-space: nowrap; overflow: hidden; }
.spacer { flex: 1; }
.app-select { max-width: 180px; font-size: 11.5px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; padding: 2px 4px; }
.results { flex: 1; overflow: auto; min-height: 0; }
.error { margin: 0; padding: 8px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
table { border-collapse: collapse; font-size: 11.5px; font-family: var(--font-mono, ui-monospace, monospace); }
th, td { padding: 3px 10px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
th { position: sticky; top: 0; background: var(--surface-1); }
</style>
