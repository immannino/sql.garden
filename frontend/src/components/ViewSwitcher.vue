<script setup lang="ts">
// Canvas or Document at the top of Layers, and under Document which view of it:
// all the canvas's cards, or one of the views made from it.
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useTwoStep } from '../composables/useTwoStep'
import { useViewRename } from '../composables/useViewRename'

const props = defineProps<{
  views: { id: string; name: string }[]
  /** 'canvas', 'document' or a view's id. */
  mode: string
  shortcut: string
}>()
const emit = defineEmits<{
  /** 'canvas', 'document' (all cards), a view's id, or 'last' for whichever document view was last open. */
  select: [mode: string]
  create: []
  rename: [id: string, name: string]
  duplicate: [id: string]
  remove: [id: string]
}>()

const current = computed(() => props.views.find((v) => v.id === props.mode))

const open = ref(false)
function close() {
  open.value = false
  deletion.disarm()
}
function act(action: () => void) {
  close()
  action()
}

const { renamingViewId } = useViewRename()
const name = ref('')
watch(renamingViewId, (id) => {
  const view = props.views.find((v) => v.id === id)
  if (!view) return
  name.value = view.name
  nextTick(() => document.querySelector<HTMLInputElement>('.view-rename')?.select())
}, { immediate: true })

function commitRename() {
  if (renamingViewId.value) emit('rename', renamingViewId.value, name.value)
  renamingViewId.value = null
}

const deletion = useTwoStep(() => {
  if (current.value) emit('remove', current.value.id)
  close()
})

const root = ref<HTMLElement | null>(null)
function onPressElsewhere(e: Event) {
  if (open.value && !root.value?.contains(e.target as Node)) close()
}
onMounted(() => document.addEventListener('pointerdown', onPressElsewhere, true))
onUnmounted(() => document.removeEventListener('pointerdown', onPressElsewhere, true))
</script>

<template>
  <div ref="root" class="views" @keydown.escape.stop="close">
    <div class="view-switch" role="group" aria-label="Views of this canvas">
      <button
        type="button"
        class="view-switch-btn"
        :class="{ active: mode === 'canvas' }"
        :aria-pressed="mode === 'canvas'"
        :title="`Canvas (${shortcut})`"
        @click="emit('select', 'canvas')"
      >Canvas</button>
      <button
        type="button"
        class="view-switch-btn"
        :class="{ active: mode !== 'canvas' }"
        :aria-pressed="mode !== 'canvas'"
        :title="`Document (${shortcut})`"
        @click="mode === 'canvas' && emit('select', 'last')"
      >Document</button>
    </div>

    <template v-if="mode !== 'canvas'">
      <input
        v-if="current && renamingViewId === current.id"
        v-model="name"
        class="view-rename"
        aria-label="View name"
        @keydown.stop
        @keydown.enter.prevent="commitRename"
        @keydown.escape.prevent="renamingViewId = null"
        @blur="commitRename"
      />
      <button v-else type="button" class="view-pick" :aria-expanded="open" aria-haspopup="true" @click="open ? close() : (open = true)">
        <span class="view-name">{{ current?.name ?? 'All cards' }}</span>
        <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.5l3 3 3-3" /></svg>
      </button>

      <div v-if="open" class="view-menu">
        <button type="button" :class="{ on: !current }" @click="act(() => emit('select', 'document'))">All cards</button>
        <button v-for="view in views" :key="view.id" type="button" class="view-option" :class="{ on: view.id === mode }" @click="act(() => emit('select', view.id))">{{ view.name }}</button>
        <hr />
        <button type="button" @click="act(() => emit('create'))">New view…</button>
        <template v-if="current">
          <button type="button" @click="act(() => (renamingViewId = current!.id))">Rename</button>
          <button type="button" @click="act(() => emit('duplicate', current!.id))">Duplicate</button>
          <button type="button" class="danger" @click="deletion.press">{{ deletion.armed.value ? 'Delete?' : 'Delete view' }}</button>
        </template>
      </div>
    </template>
  </div>
</template>

<style scoped>
.views { position: relative; display: flex; flex-direction: column; gap: 6px; padding: 8px 10px; flex-shrink: 0; }
.view-switch { display: flex; border: 1px solid var(--border); border-radius: 5px; overflow: hidden; background: var(--surface-0); }
.view-switch-btn { flex: 1; padding: 3px 9px; font-size: 11.5px; color: var(--text-muted); background: transparent; border: none; cursor: pointer; transition: background 0.12s, color 0.12s; }
.view-switch-btn:hover { color: var(--text-primary); }
.view-switch-btn.active { background: var(--accent); color: #fff; font-weight: 500; }
.view-pick, .view-rename {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  width: 100%;
  box-sizing: border-box;
  padding: 3px 8px;
  font: inherit;
  font-size: 11.5px;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 5px;
  cursor: pointer;
}
.view-rename { border-color: var(--accent); cursor: text; outline: none; }
.view-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.view-menu {
  position: absolute;
  top: calc(100% - 6px);
  left: 10px;
  right: 10px;
  z-index: 100;
  display: flex;
  flex-direction: column;
  max-height: 60vh;
  overflow-y: auto;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface-1);
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.25);
}
.view-menu button { flex-shrink: 0; padding: 5px 10px; font-size: 12px; text-align: left; border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.view-menu button:hover { background: var(--surface-2); }
.view-menu button.on { color: var(--accent); font-weight: 600; }
.view-menu button.danger { color: var(--error, #f85149); }
.view-menu hr { width: 100%; margin: 4px 0; border: 0; border-top: 1px solid var(--border); }
</style>
