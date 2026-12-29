<script setup lang="ts">
// Canvas or Views at the top of Layers, and under Views which one: the canvas's
// whole document, or a document or dashboard made from it. Each has its menu
// here and in its own header bar.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useViewMenu } from '../composables/useViewMenu'
import ViewIcon from './ViewIcon.vue'
import ViewMenu from './ViewMenu.vue'

const props = defineProps<{
  views: { id: string; name: string; kind?: 'dashboard' }[]
  /** 'canvas', 'document' or a view's id. */
  mode: string
  shortcut: string
}>()
const emit = defineEmits<{
  /** 'canvas', 'document' (all cards), a view's id, or 'last' for whichever document view was last open. */
  select: [mode: string]
  create: [kind: 'document' | 'dashboard']
  rename: [id: string]
  duplicate: [id: string]
}>()

const current = computed(() => props.views.find((v) => v.id === props.mode))

const open = ref(false)
const { menu, openMenu, closeMenu } = useViewMenu()
const close = () => {
  open.value = false
  closeMenu()
}
function act(action: () => void) {
  close()
  action()
}

const root = ref<HTMLElement | null>(null)
function onPressElsewhere(e: Event) {
  const target = e.target as Element
  if (open.value && !root.value?.contains(target) && !target.closest?.('.view-context')) close()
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
        :title="`Views (${shortcut})`"
        @click="mode === 'canvas' && emit('select', 'last')"
      >Views</button>
    </div>

    <template v-if="mode !== 'canvas'">
      <button type="button" class="view-pick" :aria-expanded="open" aria-haspopup="true" @click="open ? close() : (open = true)">
        <ViewIcon :kind="current?.kind" />
        <span class="view-name">{{ current?.name ?? 'All cards' }}</span>
        <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.5l3 3 3-3" /></svg>
      </button>

      <div v-if="open" class="view-menu">
        <button type="button" class="view-item" :class="{ on: !current }" @click="act(() => emit('select', 'document'))">
          <ViewIcon />
          <span class="view-name">All cards</span>
        </button>
        <div v-for="view in views" :key="view.id" class="view-row" @contextmenu="openMenu($event, view.id)">
          <button type="button" class="view-item" :class="{ on: view.id === mode }" @click="act(() => emit('select', view.id))">
            <ViewIcon :kind="view.kind" />
            <span class="view-name">{{ view.name }}</span>
          </button>
          <button type="button" class="view-more" :aria-label="`Options for ${view.name}`" title="View options" @click="openMenu($event, view.id)">
            <svg viewBox="0 0 14 14" width="14" height="14" fill="currentColor"><circle cx="3" cy="7" r="1.3" /><circle cx="7" cy="7" r="1.3" /><circle cx="11" cy="7" r="1.3" /></svg>
          </button>
        </div>
        <hr />
        <button type="button" class="view-item" @click="act(() => emit('create', 'document'))">
          <ViewIcon />
          <span class="view-name">New document…</span>
        </button>
        <button type="button" class="view-item" @click="act(() => emit('create', 'dashboard'))">
          <ViewIcon kind="dashboard" />
          <span class="view-name">New dashboard…</span>
        </button>
      </div>
      <ViewMenu v-if="menu" v-bind="menu" @rename="(id) => act(() => emit('rename', id))" @duplicate="(id) => act(() => emit('duplicate', id))" @export="open = false" @close="closeMenu" />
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
.view-icon { color: var(--text-muted); }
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
.view-menu button { border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; flex-shrink: 0; }
.view-menu button:hover { background: var(--surface-2); }
.view-item { display: flex; align-items: center; gap: 7px; min-width: 0; padding: 5px 10px; font-size: 12px; text-align: left; }
.view-row { display: flex; align-items: center; }
.view-row .view-item { flex: 1; flex-shrink: 1; }
.view-menu .view-item.on { color: var(--accent); font-weight: 600; }
.view-more { display: flex; padding: 3px 4px; color: var(--text-muted) !important; }
.view-menu hr { width: 100%; margin: 4px 0; border: 0; border-top: 1px solid var(--border); }
</style>
