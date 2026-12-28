<script setup lang="ts">
// A column's name, renamed in place by double-clicking it.
import { nextTick, ref } from 'vue'
import { useColumnOps } from '../composables/useColumnOps'

const props = defineProps<{ table: string; column: string }>()
const { renameColumn, cardsUsing } = useColumnOps()

const editing = ref(false)
const value = ref('')
const input = ref<HTMLInputElement | null>(null)
const error = ref('')
/** Cards that name the column, shown once before renaming. */
const warned = ref<string[]>([])
let busy = false

function start() {
  value.value = props.column
  error.value = ''
  warned.value = []
  editing.value = true
  nextTick(() => input.value?.select())
}

async function commit() {
  const to = value.value.trim()
  if (busy) return
  if (!to || to === props.column) { editing.value = false; return }
  if (!warned.value.length) {
    warned.value = cardsUsing(props.table, props.column)
    if (warned.value.length) return
  }
  busy = true
  try {
    await renameColumn(props.table, props.column, to)
    editing.value = false
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    busy = false
  }
}

const cancel = () => { if (!busy) editing.value = false }
function typed() { error.value = ''; warned.value = [] }
</script>

<template>
  <span v-if="!editing" class="column-name" title="Double-click to rename" @click.stop @dblclick.stop="start">{{ column }}</span>
  <span v-else class="column-rename" @mousedown.stop @click.stop @dblclick.stop>
    <input
      ref="input" v-model="value" :aria-label="`New name for ${column}`" spellcheck="false"
      @input="typed" @blur="cancel" @keydown.stop @keydown.enter.prevent="commit" @keydown.esc.prevent="cancel"
    />
    <span v-if="error" class="note error" role="alert">{{ error }}</span>
    <span v-else-if="warned.length" class="note" role="alert">Used by {{ warned.join(', ') }}. Their SQL isn't changed; press Enter to rename anyway.</span>
  </span>
</template>

<style scoped>
.column-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: text; }
.column-rename { display: flex; flex-direction: column; min-width: 0; }
input { width: 100%; min-width: 0; font: inherit; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--accent); border-radius: 3px; padding: 0 4px; user-select: text; }
.note { font-size: 10.5px; white-space: normal; color: var(--text-muted); }
.note.error { color: #f85149; }
</style>
