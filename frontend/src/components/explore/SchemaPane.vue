<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { sqlName, useTables } from '../../composables/useTables'

defineProps<{ readonly?: boolean }>()
const emit = defineEmits<{ pick: [table: string] }>()
const { tables: all, error, refresh } = useTables()
const tables = computed(() => all.value.map((t) => ({ name: sqlName(t), columns: t.columns })))
const open = ref(new Set<string>())

function toggle(name: string) {
  if (!open.value.delete(name)) open.value.add(name)
}

onMounted(refresh)
</script>

<template>
  <div class="schema-pane">
    <div class="bar">
      <span>{{ tables.length }} tables</span>
      <button class="pane-btn" @click="refresh">Refresh</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <ul>
      <li v-for="t in tables" :key="t.name">
        <div class="row">
          <button class="name" :aria-expanded="open.has(t.name)" @click="toggle(t.name)">{{ open.has(t.name) ? '▾' : '▸' }} {{ t.name.replace(/"/g, '') }}</button>
          <button v-if="!readonly" class="pane-btn" title="Query this table" @click="emit('pick', t.name)">Query</button>
        </div>
        <ul v-if="open.has(t.name)">
          <li v-for="c in t.columns" :key="c.name" class="column"><span>{{ c.name }}</span><em>{{ c.type }}</em></li>
        </ul>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.schema-pane { height: 100%; overflow: auto; font-size: 12px; }
.bar { display: flex; justify-content: space-between; align-items: center; padding: 4px 8px; color: var(--text-muted); border-bottom: 1px solid var(--border); }
ul { list-style: none; margin: 0; padding: 0; }
.row { display: flex; align-items: center; gap: 6px; padding: 2px 8px; }
.name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; background: none; border: none; color: var(--text-primary); font-family: var(--font-mono, ui-monospace, monospace); font-size: 12px; cursor: pointer; }
.column { display: flex; justify-content: space-between; gap: 8px; padding: 1px 8px 1px 28px; color: var(--text-secondary); }
.column em { color: var(--text-muted); font-style: normal; font-size: 11px; }
.error { padding: 8px; color: var(--error, #f85149); }
</style>
