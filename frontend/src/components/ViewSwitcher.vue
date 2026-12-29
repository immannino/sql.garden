<script setup lang="ts">
// Canvas, its document, and the views made from it. Right-click a view to
// rename, duplicate or delete it.
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useTwoStep } from '../composables/useTwoStep'

const props = defineProps<{
  views: { id: string; name: string }[]
  /** 'canvas', 'document' or a view's id. */
  mode: string
  shortcut: string
}>()
const emit = defineEmits<{
  select: [mode: string]
  create: []
  rename: [id: string, name: string]
  duplicate: [id: string]
  remove: [id: string]
}>()

const renaming = ref<string | null>(null)
const name = ref('')

function startRename(id: string) {
  const view = props.views.find((v) => v.id === id)
  if (!view) return
  name.value = view.name
  renaming.value = id
  nextTick(() => document.querySelector<HTMLInputElement>('.view-rename')?.select())
}

function commitRename() {
  if (renaming.value) emit('rename', renaming.value, name.value)
  renaming.value = null
}

const menu = ref<{ id: string; x: number; y: number } | null>(null)
const deletion = useTwoStep(() => {
  if (menu.value) emit('remove', menu.value.id)
  closeMenu()
})

function openMenu(id: string, e: MouseEvent) {
  deletion.disarm()
  // The menu opens leftwards of a press near the window's right edge.
  menu.value = { id, x: Math.min(e.clientX, window.innerWidth - 150), y: e.clientY }
}

function closeMenu() {
  menu.value = null
  deletion.disarm()
}

function act(action: (id: string) => void) {
  const id = menu.value?.id
  closeMenu()
  if (id) action(id)
}

function onPressElsewhere(e: Event) {
  if (menu.value && !(e.target as Element).closest?.('.view-menu')) closeMenu()
}
onMounted(() => document.addEventListener('pointerdown', onPressElsewhere, true))
onUnmounted(() => document.removeEventListener('pointerdown', onPressElsewhere, true))

defineExpose({ startRename })
</script>

<template>
  <div class="view-switch" role="group" aria-label="Views of this canvas">
    <button
      v-for="fixed in [{ id: 'canvas', name: 'Canvas' }, { id: 'document', name: 'Document' }]"
      :key="fixed.id"
      type="button"
      class="view-switch-btn"
      :class="{ active: mode === fixed.id }"
      :aria-pressed="mode === fixed.id"
      :title="`${fixed.name} view (${shortcut})`"
      @click="emit('select', fixed.id)"
    >{{ fixed.name }}</button>
    <template v-for="view in views" :key="view.id">
      <input
        v-if="renaming === view.id"
        v-model="name"
        class="view-rename"
        aria-label="View name"
        @keydown.stop
        @keydown.enter.prevent="commitRename"
        @keydown.escape.prevent="renaming = null"
        @blur="commitRename"
      />
      <button
        v-else
        type="button"
        class="view-switch-btn named"
        :class="{ active: mode === view.id }"
        :aria-pressed="mode === view.id"
        :title="`${view.name}: right-click for options`"
        @click="emit('select', view.id)"
        @dblclick="startRename(view.id)"
        @contextmenu.prevent="openMenu(view.id, $event)"
      >{{ view.name }}</button>
    </template>
    <button type="button" class="view-switch-btn" title="New view from what you're looking at" aria-label="New view" @click="emit('create')">+</button>

    <Teleport to="body">
      <div v-if="menu" class="view-menu" :style="{ left: menu.x + 'px', top: menu.y + 'px' }" @keydown.escape.stop="closeMenu">
        <button type="button" @click="act(startRename)">Rename</button>
        <button type="button" @click="act((id) => emit('duplicate', id))">Duplicate</button>
        <button type="button" class="danger" @click="deletion.press">{{ deletion.armed.value ? 'Delete?' : 'Delete view' }}</button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.view-switch {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--border);
  border-radius: 5px;
  overflow-x: auto;
  scrollbar-width: none;
  max-width: 46vw;
  background: var(--surface-0);
}
.view-switch-btn {
  padding: 3px 9px;
  font-size: 11.5px;
  color: var(--text-muted);
  background: transparent;
  border: none;
  cursor: pointer;
  white-space: nowrap;
  transition: background 0.12s, color 0.12s;
}
.view-switch-btn.named { max-width: 140px; overflow: hidden; text-overflow: ellipsis; flex-shrink: 0; }
.view-switch-btn:hover { color: var(--text-primary); }
.view-switch-btn.active { background: var(--accent); color: #fff; font-weight: 500; }
.view-rename {
  width: 110px;
  font: inherit;
  font-size: 11.5px;
  color: var(--text-primary);
  background: var(--surface-1);
  border: 1px solid var(--accent);
  border-radius: 3px;
  padding: 1px 4px;
  outline: none;
}
.view-menu {
  position: fixed;
  z-index: 2000;
  display: flex;
  flex-direction: column;
  min-width: 140px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface-1);
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.25);
}
.view-menu button { padding: 5px 10px; font-size: 12px; text-align: left; border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; }
.view-menu button:hover { background: var(--surface-2); }
.view-menu button.danger { color: var(--error, #f85149); }
</style>
