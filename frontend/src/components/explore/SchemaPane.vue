<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useDuckDB } from '../../composables/useDuckDB'

const emit = defineEmits<{ pick: [table: string] }>()
const { queryPreview } = useDuckDB()

const tables = ref<{ name: string; columns: { name: string; type: string }[] }[]>([])
const open = ref(new Set<string>())
const error = ref('')

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`

async function refresh() {
  error.value = ''
  try {
    const r = await queryPreview(
      `SELECT table_catalog, table_schema, table_name, column_name, data_type FROM information_schema.columns ORDER BY 1, 2, 3, ordinal_position`,
      5000,
    )
    const byName = new Map<string, { name: string; columns: { name: string; type: string }[] }>()
    for (const row of r.rows as Record<string, string>[]) {
      // Tables of the session's own database need no prefix.
      const own = row.table_schema === 'main' && (row.table_catalog === 'memory' || row.table_catalog === 'temp')
      const name = own ? quote(row.table_name) : [row.table_catalog, row.table_schema, row.table_name].map(quote).join('.')
      if (!byName.has(name)) byName.set(name, { name, columns: [] })
      byName.get(name)!.columns.push({ name: row.column_name, type: row.data_type })
    }
    tables.value = [...byName.values()]
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
}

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
          <button class="pane-btn" title="Query this table" @click="emit('pick', t.name)">Query</button>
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
