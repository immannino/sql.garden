<script setup lang="ts">
import ColumnName from '../ColumnName.vue'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { isLocal, sqlName, useTables } from '../../composables/useTables'
import { useDataPanel } from '../../composables/useDataPanel'
import { useSchemaStore } from '../../stores/schema'

defineProps<{ readonly?: boolean }>()
const emit = defineEmits<{ pick: [table: string, sql?: string] }>()
const { tables: all, error, refresh } = useTables()
const schemaStore = useSchemaStore()
const { openPanel } = useDataPanel()
// The editor is the card's own, so it needs one on the canvas in view.
const cardOf = (t: { table: string; local: boolean }) =>
  t.local ? schemaStore.nodes.find((n) => (n.kind === 'table' || n.kind === 'data') && n.name === t.table) : undefined
const tables = computed(() => all.value.map((t) => ({ name: sqlName(t), table: t.table, local: isLocal(t), columns: t.columns })))
const open = ref(new Set<string>())

function toggle(name: string) {
  if (!open.value.delete(name)) open.value.add(name)
}

// ── Row menu: ⋯ or a right-click. Nothing in it runs a query by itself. ──
type Table = (typeof tables.value)[number]
const menu = ref<{ table: Table; x: number; y: number } | null>(null)
const MENU_W = 170
const MENU_H = 160

function openMenu(table: Table, x: number, y: number) {
  menu.value = {
    table,
    x: Math.max(0, Math.min(x, window.innerWidth - MENU_W)),
    y: Math.max(0, Math.min(y, window.innerHeight - MENU_H)),
  }
}
function openFromButton(table: Table, e: MouseEvent) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  openMenu(table, r.right - MENU_W, r.bottom + 2)
}
const close = () => { menu.value = null }
const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') close() }

function choose(action: (t: Table) => void) {
  const table = menu.value?.table
  close()
  if (table) action(table)
}
const copy = (text: string) => void navigator.clipboard.writeText(text).catch(() => {})
const actions: { label: string; run: (t: Table) => void; needs?: (t: Table) => boolean }[] = [
  { label: 'Edit table…', run: (t) => openPanel(cardOf(t)!.id), needs: (t) => !!cardOf(t) },
  { label: 'Query first 100 rows', run: (t) => emit('pick', t.name) },
  { label: 'Count rows', run: (t) => emit('pick', t.name, `SELECT count(*) FROM ${t.name};`) },
  { label: 'Copy name', run: (t) => copy(t.name) },
  { label: 'Copy column names', run: (t) => copy(t.columns.map((c) => c.name).join(', ')) },
]

// A table renamed or reshaped from here shows its new self.
watch(() => schemaStore.nodes.map((n) => (n.kind === 'table' || n.kind === 'data' ? `${n.name}:${n.columns.map((c) => c.name + c.type).join()}` : '')).join(), () => void useTables().invalidate())

onMounted(() => {
  refresh()
  window.addEventListener('mousedown', close)
  window.addEventListener('keydown', onKey)
  window.addEventListener('scroll', close, true)
})
onBeforeUnmount(() => {
  window.removeEventListener('mousedown', close)
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('scroll', close, true)
})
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
        <div class="row" @contextmenu="(e) => { if (!readonly) { e.preventDefault(); openMenu(t, e.clientX, e.clientY) } }">
          <button class="name" :aria-expanded="open.has(t.name)" @click="toggle(t.name)">{{ open.has(t.name) ? '▾' : '▸' }} {{ t.name.replace(/"/g, '') }}</button>
          <button v-if="!readonly" class="pane-btn" title="Query this table" @click="emit('pick', t.name)">Query</button>
          <button v-if="!readonly" class="pane-btn more" title="Table actions" :aria-label="`Actions for ${t.name}`" aria-haspopup="menu" @mousedown.stop @click="openFromButton(t, $event)">⋯</button>
        </div>
        <ul v-if="open.has(t.name)">
          <li v-for="c in t.columns" :key="c.name" class="column">
            <ColumnName v-if="t.local && !readonly" :table="t.table" :column="c.name" :type="c.type" />
            <span v-else>{{ c.name }}</span>
            <em>{{ c.type }}</em>
          </li>
        </ul>
      </li>
    </ul>
    <Teleport to="body">
      <div v-if="menu" class="schema-menu" role="menu" :style="{ left: `${menu.x}px`, top: `${menu.y}px` }" @mousedown.stop>
        <button v-for="a in actions.filter((x) => !x.needs || x.needs(menu!.table))" :key="a.label" role="menuitem" @click="choose(a.run)">{{ a.label }}</button>
      </div>
    </Teleport>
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
.schema-menu { position: fixed; z-index: 1000; width: 170px; padding: 4px; background: var(--surface-1); border: 1px solid var(--border); border-radius: 6px; box-shadow: 0 6px 20px rgb(0 0 0 / 0.25); }
.schema-menu button { display: block; width: 100%; padding: 4px 8px; text-align: left; font-size: 12px; color: var(--text-primary); background: none; border: none; border-radius: 4px; cursor: pointer; }
.schema-menu button:hover, .schema-menu button:focus-visible { background: var(--surface-2); }
</style>
