<script setup lang="ts">
// The folder's queries/*.sql files. Opening one only shows it: nothing runs.
import { computed, onMounted, ref } from 'vue'
import { useQueryFiles } from '../../composables/useQueryFiles'
import type { QueryFileEntry } from '../../../bindings/sql.garden/models'

defineProps<{ readonly?: boolean }>()
const emit = defineEmits<{ open: [file: QueryFileEntry] }>()
const { files, loaded, refresh } = useQueryFiles()

const filter = ref('')
const shown = computed(() => {
  const words = filter.value.toLowerCase().split(/\s+/).filter(Boolean)
  return files.value.filter((f) => {
    const text = [f.path, f.name, f.description, f.dialect, ...(f.tags ?? [])].join(' ').toLowerCase()
    return words.every((w) => text.includes(w))
  })
})
onMounted(refresh)
</script>

<template>
  <div class="files-pane">
    <div class="bar">
      <input v-model="filter" type="search" placeholder="Filter by name, path or tag" aria-label="Filter query files" />
      <button class="pane-btn" @click="refresh">Refresh</button>
    </div>
    <p v-if="loaded && !files.length" class="hint">No query files. Add <code>.sql</code> files to a workspace folder's <code>queries/</code> directory.</p>
    <p v-else-if="loaded && !shown.length" class="hint">Nothing matches.</p>
    <ul>
      <li v-for="f in shown" :key="f.path">
        <button class="file" :disabled="readonly" :title="f.description || f.path" @click="emit('open', f)">
          <span class="name">{{ f.name }}</span>
          <em v-if="f.dialect === 'postgres'">postgres</em>
          <span class="path">{{ f.path.slice('queries/'.length) }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.files-pane { height: 100%; overflow: auto; font-size: 12px; }
.bar { display: flex; gap: 6px; padding: 4px 8px; border-bottom: 1px solid var(--border); }
.bar input { flex: 1; min-width: 0; font-size: 12px; padding: 2px 6px; background: var(--surface-2); color: var(--text-primary); border: 1px solid var(--border); border-radius: 5px; }
ul { list-style: none; margin: 0; padding: 0; }
.file { display: grid; grid-template-columns: 1fr auto; column-gap: 6px; width: 100%; padding: 4px 8px; text-align: left; background: none; border: none; color: var(--text-primary); cursor: pointer; }
.file:hover:not(:disabled), .file:focus-visible { background: var(--surface-2); }
.name, .path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.path { grid-column: 1 / -1; font-family: var(--font-mono, ui-monospace, monospace); font-size: 10.5px; color: var(--text-muted); }
em { font-style: normal; font-size: 10.5px; color: var(--text-muted); }
.hint { padding: 12px; color: var(--text-muted); }
</style>
