<script setup lang="ts">
import { rowCountLabel } from '../../lib/rows'
import { formatDuration } from '../../lib/duration'
import AppSelect from '../AppSelect.vue'
import ConnectionSelect from '../ConnectionSelect.vue'
import type { Connection } from '../../lib/connection'
import { computed, nextTick, onMounted, ref } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import ParamInputs from '../ParamInputs.vue'
import { paneParams, setParamValue } from '../../composables/useParams'
import { useDuckDB } from '../../composables/useDuckDB'
import { paneState, useExplore } from '../../composables/useExplore'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'
import { useTables } from '../../composables/useTables'
import { IS_DESKTOP } from '../../lib/env'
import { isReadOnly } from '../../lib/sqlText'
import { useQueryFiles } from '../../composables/useQueryFiles'
import { changedOnDisk, showFile, unsaved } from '../../lib/queryFile'

const props = defineProps<{ id: string; readonly?: boolean }>()
const emit = defineEmits<{ create: [sql: string, connection?: Connection, paramsFrom?: string] }>()

const { isReady } = useDuckDB()
const { results, runs, run: start, cancel, every, tabEvery } = useExplore()
const { sqlSchema } = useSchemaCompletions()

const sql = computed({
  get: () => paneState(props.id).sql ?? '',
  set: (v: string) => { paneState(props.id).sql = v },
})
// Run against a connected database: its tables need no prefix. Connections are
// desktop only.
const { tables, refresh } = useTables()
const target = computed(() => (IS_DESKTOP ? paneState(props.id).target : undefined))
const same = (a?: { catalog: string; schema: string }, b?: { catalog: string; schema: string }) =>
  a?.catalog === b?.catalog && a?.schema === b?.schema
const completions = computed(() => {
  const t = target.value
  if (!t) return sqlSchema.value
  const theirs = tables.value
    .filter((x) => (t.schema ? same(x, t) : x.catalog === t.catalog))
    .map((x) => [t.schema || x.schema === 'public' ? x.table : `${x.schema}.${x.table}`, x.columns.map((c) => c.name)])
  return { ...sqlSchema.value, ...Object.fromEntries(theirs) }
})
// A query file opened here: Save writes it, and nothing else does.
const { files, loaded, folder, refresh: refreshFiles, save, create } = useQueryFiles()
const file = computed(() => (IS_DESKTOP ? paneState(props.id).file : undefined))
const onDisk = computed(() => files.value.find((f) => f.path === file.value))
const dirty = computed(() => unsaved(paneState(props.id)))
const stale = computed(() => !!onDisk.value && changedOnDisk(paneState(props.id), onDisk.value))
const saveError = ref('')
async function saveFile() {
  const s = paneState(props.id)
  if (!file.value || props.readonly || !dirty.value) return
  const text = s.sql ?? ''
  saveError.value = ''
  try {
    await save(file.value, s.base ?? '', text)
    s.base = text.trim()
  } catch (e) {
    saveError.value = e instanceof Error ? e.message : String(e)
  }
}
function reload() {
  saveError.value = ''
  if (onDisk.value) showFile(paneState(props.id), onDisk.value)
}
// Saving SQL that has no file yet asks for a name.
const naming = ref(false)
const newName = ref('')
const nameInput = ref<HTMLInputElement | null>(null)
const canCreate = computed(() => !props.readonly && folder.value && (!file.value || (loaded.value && !onDisk.value)) && !!sql.value.trim())
async function askName() {
  naming.value = true
  saveError.value = ''
  await nextTick()
  nameInput.value?.focus()
}
async function createFile() {
  if (!newName.value.trim()) return
  const s = paneState(props.id)
  saveError.value = ''
  try {
    const made = await create(newName.value, s.sql ?? '', s.target)
    const target = s.target // a file only records a Postgres server
    showFile(s, made)
    s.target = target
    naming.value = false
    newName.value = ''
  } catch (e) {
    saveError.value = e instanceof Error ? e.message : String(e)
  }
}
function onSaveKey(e: KeyboardEvent) {
  if ((!file.value && !canCreate.value) || e.code !== 'KeyS' || !(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey) return
  e.preventDefault()
  if (canCreate.value) askName()
  else saveFile()
}
onMounted(() => { if (IS_DESKTOP) { refresh(); refreshFiles() } })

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
  <div class="query-pane" @keydown="onSaveKey">
    <div v-if="file && !readonly" class="bar file-bar">
      <span class="file-path">{{ file }}</span>
      <span v-if="loaded && !onDisk" class="meta">Not in the folder</span>
      <span v-else-if="stale" class="meta">Changed on disk</span>
      <span v-else-if="dirty" class="meta">Not saved</span>
      <span class="spacer" />
      <button v-if="stale" class="pane-btn" @click="reload">{{ dirty ? 'Discard mine and reload' : 'Reload' }}</button>
      <button class="pane-btn" :disabled="!dirty || !onDisk || stale" title="Save to the file (⌘S / Ctrl+S)" @click="saveFile">Save</button>
    </div>
    <form v-if="naming && canCreate" class="bar" @submit.prevent="createFile" @keydown.esc.stop="naming = false">
      <span class="file-path">queries/</span>
      <input ref="nameInput" v-model="newName" class="file-name" placeholder="db/slow queries" aria-label="File name" spellcheck="false" />
      <button class="pane-btn primary" :disabled="!newName.trim()">Save</button>
      <button type="button" class="pane-btn" @click="naming = false">Cancel</button>
    </form>
    <p v-if="saveError" class="save-error">{{ saveError }}</p>
    <div v-if="!readonly" class="editor"><SqlEditor ref="editor" v-model="sql" :schema="completions" @run="run" @selection="hasSelection = $event" /></div>
    <ParamInputs :sql="sql" :card-id="paneParams(id)" @change="(n, v) => setParamValue(paneParams(id), n, v)" @run="run" />
    <div class="bar">
      <button v-if="running && IS_DESKTOP" class="pane-btn" @click="cancel(id)">Cancel</button>
      <button v-else class="pane-btn primary" :disabled="running || !isReady || !sql.trim()" @click="run">{{ running ? 'Running…' : hasSelection ? 'Run selection' : 'Run' }}</button>
      <ConnectionSelect v-if="!readonly" :value="target" @change="(c) => (paneState(id).target = c)" />
      <AppSelect :value="every[id] ?? ''" aria-label="Re-run every" :title="writes && seconds ? 'Only queries that read are re-run' : 'Re-run the last query on a timer'" @change="setEvery">
        <option value="">Re-run: {{ everyLabel(tabEvery) }} (tab)</option>
        <option value="0">Re-run: Off</option>
        <option v-for="s in EVERY" :key="s" :value="s">Re-run: {{ everyLabel(s) }}</option>
      </AppSelect>
      <span v-if="running" class="meta">Running…</span>
      <span v-else-if="state?.cancelled" class="meta">Cancelled</span>
      <span v-else-if="writes && seconds" class="meta">Not re-run: it writes</span>
      <span v-else-if="result" class="meta">{{ rowCountLabel(result.rowCount, result.more) }} rows · {{ formatDuration(result.durationMs) }}<template v-if="result.rows.length > SHOWN"> · first {{ SHOWN }} shown</template></span>
      <span class="spacer" />
      <button v-if="canCreate && !naming" class="pane-btn" title="Save as a new file under queries/ (⌘S / Ctrl+S)" @click="askName">Save as file…</button>
      <button v-if="!readonly"  class="pane-btn" :disabled="!sql.trim()"
        @click="emit('create', sql, target, paneParams(id))">Add to canvas</button>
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
.file-path { font-family: var(--font-mono, ui-monospace, monospace); font-size: 11px; color: var(--text-secondary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.file-name { flex: 1; min-width: 0; font-family: var(--font-mono, ui-monospace, monospace); font-size: 11.5px; padding: 2px 6px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; }
.save-error { margin: 0; padding: 4px 8px; font-size: 11.5px; color: var(--error, #f85149); }
.app-select { max-width: 180px; font-size: 11.5px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; padding: 2px 4px; }
.results { flex: 1; overflow: auto; min-height: 0; }
.error { margin: 0; padding: 8px; font-size: 12px; color: var(--error, #f85149); white-space: pre-wrap; }
.hint { padding: 12px; font-size: 12px; color: var(--text-muted); }
table { border-collapse: collapse; font-size: 11.5px; font-family: var(--font-mono, ui-monospace, monospace); }
th, td { padding: 3px 10px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
th { position: sticky; top: 0; background: var(--surface-1); }
</style>
