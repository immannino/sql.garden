<script setup lang="ts">
// A column's name: double-click to rename it, ⋯ or right-click for the rest.
import { nextTick, onBeforeUnmount, ref } from 'vue'
import { COLUMN_TYPES } from '../lib/columns'
import { useColumnOps } from '../composables/useColumnOps'
import ColumnProfile from './ColumnProfile.vue'

const props = defineProps<{ table: string; column: string; type?: string }>()
const { renameColumn, changeType, dropColumn, cardsUsing } = useColumnOps()

const menu = ref<{ x: number; y: number } | null>(null)
const profile = ref<{ x: number; y: number } | null>(null)
/** Set while the menu asks before dropping: the cards that name the column. */
const dropping = ref<string[] | null>(null)
const failed = ref('')

const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.stopPropagation(); closeMenu() } }
function openMenu(x: number, y: number) {
  profile.value = null
  menu.value = { x: Math.max(0, Math.min(x, window.innerWidth - 200)), y: Math.max(0, Math.min(y, window.innerHeight - 330)) }
  dropping.value = null
  failed.value = ''
  window.addEventListener('mousedown', closeMenu)
  window.addEventListener('keydown', onKey, true)
}
// Under the button: a key press has no pointer position.
function openFromButton(e: MouseEvent) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  openMenu(r.left, r.bottom + 2)
}
function closeMenu() {
  menu.value = null
  window.removeEventListener('mousedown', closeMenu)
  window.removeEventListener('keydown', onKey, true)
}
onBeforeUnmount(closeMenu)

async function act(job: () => Promise<void>) {
  failed.value = ''
  try {
    await job()
    closeMenu()
  } catch (e) {
    failed.value = e instanceof Error ? e.message : String(e)
  }
}
const retype = (type: string) => act(() => changeType(props.table, props.column, type))
const drop = () => act(() => dropColumn(props.table, props.column))
const askDrop = () => { dropping.value = cardsUsing(props.table, props.column) }
function openProfile() {
  const pos = menu.value ?? { x: 0, y: 0 }
  closeMenu()
  profile.value = pos
}
function rename() { closeMenu(); start() }
const copy = () => { void navigator.clipboard.writeText(props.column).catch(() => {}); closeMenu() }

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
  <span v-if="!editing" class="column-label" @contextmenu.prevent.stop="openMenu($event.clientX, $event.clientY)">
    <span class="column-name" title="Double-click to rename" @click.stop @dblclick.stop="start">{{ column }}</span>
    <button class="column-more" :aria-label="`Actions for column ${column}`" aria-haspopup="menu" @mousedown.stop @click.stop="openFromButton" />
    <Teleport to="body">
      <div v-if="menu" class="column-menu" role="menu" :style="{ left: `${menu.x}px`, top: `${menu.y}px` }" @mousedown.stop @click.stop @contextmenu.prevent.stop>
        <template v-if="dropping">
          <p>Delete <strong>{{ column }}</strong> and its data? This can't be undone.</p>
          <p v-if="dropping.length">Used by {{ dropping.join(', ') }}.</p>
          <button role="menuitem" class="danger" @click="drop">Delete column</button>
          <button role="menuitem" @click="closeMenu">Cancel</button>
        </template>
        <template v-else>
          <button role="menuitem" @click="openProfile">Profile</button>
          <button role="menuitem" @click="rename">Rename</button>
          <button role="menuitem" @click="copy">Copy name</button>
          <p>Change type to</p>
          <button v-for="t in COLUMN_TYPES" :key="t" role="menuitem" class="type" @click="retype(t)">{{ t }}</button>
          <button role="menuitem" class="danger" @click="askDrop">Delete column…</button>
        </template>
        <p v-if="failed" class="failed" role="alert">{{ failed }}</p>
      </div>
    </Teleport>
    <ColumnProfile
      v-if="profile"
      :table="table"
      :column="column"
      :type="type"
      :x="profile.x"
      :y="profile.y"
      @close="profile = null"
    />
  </span>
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
.column-label { display: flex; align-items: center; gap: 4px; min-width: 0; }
.column-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: text; }
.column-more { border: none; background: none; padding: 0 3px; color: var(--text-muted); cursor: pointer; opacity: 0; }
.column-more::after { content: '⋯'; }
.column-label:hover .column-more, .column-more:focus-visible { opacity: 1; }
.column-menu { position: fixed; z-index: 1000; width: 190px; max-height: 320px; overflow-y: auto; display: flex; flex-direction: column; padding: 4px; background: var(--surface-1); border: 1px solid var(--border); border-radius: 6px; box-shadow: 0 8px 24px rgba(0, 0, 0, 0.3); font-size: 12px; }
.column-menu button { border: none; background: none; text-align: left; padding: 4px 8px; border-radius: 4px; color: var(--text-primary); cursor: pointer; flex-shrink: 0; }
.column-menu button:hover { background: var(--surface-2); }
.column-menu button.type { padding-left: 18px; font-size: 11px; }
.column-menu button.danger { color: #f85149; }
.column-menu p { margin: 4px 8px; color: var(--text-muted); font-size: 11px; white-space: normal; }
.column-menu p.failed { color: #f85149; }
.column-rename { display: flex; flex-direction: column; min-width: 0; }
input { width: 100%; min-width: 0; font: inherit; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--accent); border-radius: 3px; padding: 0 4px; user-select: text; }
.note { font-size: 10.5px; white-space: normal; color: var(--text-muted); }
.note.error { color: #f85149; }
</style>
