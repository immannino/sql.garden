<script setup lang="ts">
// Canvas or Document at the top of Layers, and under Document which view of it:
// all the canvas's cards, or one of the views made from it. A view is renamed
// and deleted from its own header bar.
import { computed, onMounted, onUnmounted, ref } from 'vue'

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
}>()

const current = computed(() => props.views.find((v) => v.id === props.mode))

const open = ref(false)
const close = () => { open.value = false }
function act(action: () => void) {
  close()
  action()
}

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
      <button type="button" class="view-pick" :aria-expanded="open" aria-haspopup="true" @click="open ? close() : (open = true)">
        <svg class="view-icon" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 1.5h5l2 2v7h-7z" /><path d="M4 5h4M4 7h4M4 9h2.5" /></svg>
        <span class="view-name">{{ current?.name ?? 'All cards' }}</span>
        <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.5l3 3 3-3" /></svg>
      </button>

      <div v-if="open" class="view-menu">
        <button type="button" :class="{ on: !current }" @click="act(() => emit('select', 'document'))">
          <svg class="view-icon" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 1.5h5l2 2v7h-7z" /><path d="M4 5h4M4 7h4M4 9h2.5" /></svg>
          <span class="view-name">All cards</span>
        </button>
        <button v-for="view in views" :key="view.id" type="button" class="view-option" :class="{ on: view.id === mode }" @click="act(() => emit('select', view.id))">
          <svg class="view-icon" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 1.5h5l2 2v7h-7z" /><path d="M4 5h4M4 7h4M4 9h2.5" /></svg>
          <span class="view-name">{{ view.name }}</span>
        </button>
        <hr />
        <button type="button" @click="act(() => emit('create'))">
          <svg class="view-icon" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"><path d="M6 2v8M2 6h8" /></svg>
          <span class="view-name">New view…</span>
        </button>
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
.view-pick {
  display: flex;
  align-items: center;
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
.view-pick .view-name { flex: 1; text-align: left; }
.view-icon { flex-shrink: 0; color: var(--text-muted); }
.on .view-icon { color: var(--accent); }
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
.view-menu button { display: flex; align-items: center; gap: 7px; flex-shrink: 0; padding: 5px 10px; font-size: 12px; text-align: left; border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.view-menu button:hover { background: var(--surface-2); }
.view-menu button.on { color: var(--accent); font-weight: 600; }
.view-menu hr { width: 100%; margin: 4px 0; border: 0; border-top: 1px solid var(--border); }
</style>
