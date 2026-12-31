<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import SqlEditor from '../SqlEditor.vue'
import { renderMarkdown } from '../../lib/markdown'
import { useSchemaStore } from '../../stores/schema'
import type { ExerciseNode } from '../../stores/schema'
import { useDuckDB } from '../../composables/useDuckDB'
import { useExerciseRun } from '../../composables/useExerciseRun'
import { useSchemaCompletions } from '../../composables/useSchemaCompletions'

const props = defineProps<{
  node: ExerciseNode
  position?: string
  hasPrevious?: boolean
  hasNext?: boolean
  /** A block in a document: no paging and no table samples beside it. */
  embedded?: boolean
}>()
const emit = defineEmits<{ previous: []; next: []; expand: [] }>()

const schemaStore = useSchemaStore()
const { query } = useDuckDB()
const { sqlSchema } = useSchemaCompletions()
const {
  sqlDraft, studentRows, studentCols, runError, checkResults, isValidating, attemptCount,
  hintsRevealed, allPassed, anyRan, hasRan, truncatedRows, runAndValidate,
} = useExerciseRun(() => props.node)

// Unrun typing is kept when the page is left.
onBeforeUnmount(() => {
  if (sqlDraft.value !== props.node.sql) schemaStore.updateExerciseNode(props.node.id, { sql: sqlDraft.value })
})

// The tables this exercise is about: those its SQL names, else all of them.
const tableNames = computed(() => {
  const text = [props.node.prompt, props.node.sql, ...props.node.checks.map((c) => c.referenceSql ?? '')].join(' ').toLowerCase()
  const all = Object.keys(sqlSchema.value)
  const named = all.filter((t) => new RegExp(`\\b${t.toLowerCase().replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\b`).test(text))
  return named.length ? named : all
})

const samples = ref<{ name: string; columns: string[]; rows: Record<string, unknown>[] }[]>([])
watch(() => tableNames.value.join('\n'), async () => {
  if (props.embedded) return
  samples.value = await Promise.all(tableNames.value.map(async (name) => {
    try {
      const quoted = name.split('.').map((p) => `"${p.replace(/"/g, '""')}"`).join('.')
      const r = await query(`SELECT * FROM ${quoted} LIMIT 5`)
      return { name, columns: r.columns ?? [], rows: r.rows ?? [] }
    } catch {
      return { name, columns: [...(sqlSchema.value[name] ?? [])], rows: [] }
    }
  }))
}, { immediate: true })
</script>

<template>
  <div class="page" :class="{ embedded }">
    <main class="work">
      <header>
        <div>
          <span class="position">Exercise {{ position }}</span>
          <h2>{{ node.name }}</h2>
        </div>
        <button v-if="embedded" class="expand" @click="emit('expand')">Open full page</button>
        <div v-else class="move">
          <button :disabled="!hasPrevious" @click="emit('previous')">← Previous</button>
          <button :disabled="!hasNext" @click="emit('next')">Next →</button>
        </div>
      </header>

      <div class="prompt" v-html="renderMarkdown(node.prompt)" />

      <SqlEditor v-model="sqlDraft" :height="embedded ? 120 : 200" :schema="sqlSchema" @run="runAndValidate" />
      <div class="actions">
        <button class="run" :disabled="isValidating" @click="runAndValidate">{{ isValidating ? 'Running…' : 'Run and check' }}</button>
        <span v-if="attemptCount" class="muted">{{ attemptCount }} attempt{{ attemptCount !== 1 ? 's' : '' }}</span>
        <span v-if="anyRan" :class="allPassed ? 'good' : 'bad'">{{ allPassed ? 'All checks passed' : 'Not yet' }}</span>
      </div>
      <div v-if="runError" class="bad error">{{ runError }}</div>

      <ul class="checks">
        <li v-for="chk in node.checks" :key="chk.id">
          <span :class="{ good: checkResults.get(chk.id)?.passed, bad: checkResults.get(chk.id)?.passed === false }">
            {{ checkResults.get(chk.id) ? (checkResults.get(chk.id)!.passed ? '✓' : '✗') : '·' }}
          </span>
          {{ chk.label || chk.kind }}
          <div v-if="checkResults.get(chk.id)?.passed === false" class="muted">
            {{ checkResults.get(chk.id)?.message }}
            <div v-if="hintsRevealed && chk.hint">💡 {{ chk.hint }}</div>
          </div>
        </li>
      </ul>

      <div v-if="anyRan && allPassed && node.successText" class="success" v-html="renderMarkdown(node.successText)" />

      <template v-if="studentRows.length">
        <div class="scroll">
          <table>
            <thead><tr><th v-for="col in studentCols" :key="col">{{ col }}</th></tr></thead>
            <tbody>
              <tr v-for="(row, i) in truncatedRows" :key="i">
                <td v-for="col in studentCols" :key="col">{{ row[col] ?? 'NULL' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <span class="muted">{{ studentRows.length }} row{{ studentRows.length !== 1 ? 's' : '' }}<template v-if="studentRows.length > 100">, first 100 shown</template></span>
      </template>
      <span v-else-if="hasRan" class="muted">Query returned no rows</span>
    </main>

    <aside v-if="samples.length" class="tables">
      <section v-for="t in samples" :key="t.name">
        <h3>{{ t.name }}</h3>
        <div class="scroll">
          <table>
            <thead><tr><th v-for="col in t.columns" :key="col">{{ col }}</th></tr></thead>
            <tbody>
              <tr v-for="(row, i) in t.rows" :key="i">
                <td v-for="col in t.columns" :key="col">{{ row[col] ?? 'NULL' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </aside>
  </div>
</template>

<style scoped>
.page { flex: 1; display: flex; min-width: 0; min-height: 0; }
.work { flex: 1; min-width: 0; overflow-y: auto; padding: 20px 28px; display: flex; flex-direction: column; gap: 12px; font-size: 13px; }
.work > * { flex-shrink: 0; width: 100%; max-width: 820px; margin: 0 auto; box-sizing: border-box; }
header { display: flex; justify-content: space-between; align-items: end; gap: 12px; }
h2 { margin: 2px 0 0; font-size: 20px; }
h3 { margin: 0 0 6px; font-size: 12px; }
.position, .muted { color: var(--text-muted); font-size: 12px; }
.move { display: flex; gap: 6px; }
button { padding: 5px 12px; font-size: 12px; border: 1px solid var(--border); border-radius: 5px; background: var(--surface-2); color: var(--text-primary); cursor: pointer; }
button:disabled { opacity: 0.4; cursor: default; }
.run { border-color: var(--accent); background: var(--accent); color: #fff; }
.actions { display: flex; gap: 12px; align-items: center; }
.good { color: #34d399; }
.bad { color: #f87171; }
.error { font-family: var(--font-mono, monospace); white-space: pre-wrap; }
.checks { list-style: none; margin: 0 auto; padding: 0; display: flex; flex-direction: column; gap: 6px; }
.success { border: 1px solid #34d399; border-radius: 6px; padding: 0 12px; }
.scroll { overflow: auto; max-height: 320px; flex-shrink: 0; }
table { border-collapse: collapse; font-size: 11.5px; }
th, td { border: 1px solid var(--border); padding: 3px 8px; text-align: left; white-space: nowrap; }
th { background: var(--surface-2); }
.tables { width: 320px; flex-shrink: 0; overflow-y: auto; padding: 14px; display: flex; flex-direction: column; gap: 16px; border-left: 1px solid var(--border); background: var(--surface-1); }
@media (max-width: 900px) { .tables { display: none; } }
.embedded .work { overflow: visible; padding: 14px 16px; }
.embedded .work > * { max-width: none; }
.embedded h2 { font-size: 16px; }
</style>
