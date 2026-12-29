<script setup lang="ts">
import { computed, ref, nextTick, onMounted, onUnmounted } from 'vue'

interface Tab { id: string; name: string }

const props = defineProps<{
  canvases: Tab[]
  activeId: string
  /** The Explore tabs; none when they're turned off. */
  explore?: Tab[]
  /** The one on screen, if Explore is. */
  exploreActive?: string
}>()

const emit = defineEmits<{
  switch:  [id: string]
  add:     []
  remove:  [id: string]
  rename:  [id: string, name: string]
  export:  [id: string]
  duplicate: [id: string]
  explore: [id: string]
  exploreAdd: []
  exploreRemove: [id: string]
  exploreRename: [id: string, name: string]
  exploreDuplicate: [id: string]
  exploreExport: [id: string]
}>()

const renamingId  = ref<string | null>(null)
const renameValue = ref('')
// Explore and canvas tabs share the rename box.
const renamingExplore = ref(false)

function startRename(tab: Tab, isExplore = false) {
  renamingExplore.value = isExplore
  renamingId.value  = tab.id
  renameValue.value = tab.name
  nextTick(() => {
    const input = document.querySelector<HTMLInputElement>('.tab-rename-input')
    input?.focus()
    input?.select()
  })
}

function commitRename() {
  if (renamingId.value) {
    if (renamingExplore.value) emit('exploreRename', renamingId.value, renameValue.value)
    else emit('rename', renamingId.value, renameValue.value)
    renamingId.value = null
  }
}

function onRenameKey(e: KeyboardEvent) {
  if (e.key === 'Enter')  { e.preventDefault(); commitRename() }
  if (e.key === 'Escape') { renamingId.value = null }
}

// ── Tab context menu ─────────────────────────────────────────────────────────
// Canvas and Explore tabs have the same one.
const ctxMenu = ref<{ id: string; x: number; y: number; explore: boolean } | null>(null)
const ctxTabs = computed(() => (ctxMenu.value?.explore ? props.explore ?? [] : props.canvases))

function showContextMenu(tab: Tab, e: MouseEvent, explore = false) {
  ctxMenu.value = { id: tab.id, x: e.clientX, y: e.clientY, explore }
}

function closeCtxMenu() { ctxMenu.value = null }

// Capture phase, so a click closes the menu even where it goes no further. A
// click on the menu itself is left to the item, which needs to know the tab.
function closeOnOutsideClick(e: MouseEvent) {
  if (!(e.target as Element).closest?.('.tab-ctx-menu')) closeCtxMenu()
}

function ctxRename() {
  const menu = ctxMenu.value
  const tab = ctxTabs.value.find(c => c.id === menu?.id)
  closeCtxMenu()
  if (menu && tab) startRename(tab, menu.explore)
}

function ctxExport() {
  const menu = ctxMenu.value
  closeCtxMenu()
  if (!menu) return
  if (menu.explore) emit('exploreExport', menu.id)
  else emit('export', menu.id)
}

function ctxDuplicate() {
  const menu = ctxMenu.value
  closeCtxMenu()
  if (!menu) return
  if (menu.explore) emit('exploreDuplicate', menu.id)
  else emit('duplicate', menu.id)
}

function ctxClose() {
  if (ctxMenu.value && ctxTabs.value.length > 1) askToClose(ctxMenu.value.id)
  closeCtxMenu()
}

// ── Closing takes two steps ──────────────────────────────────────────────────
// The × turns into a red Close, which has the focus, so Enter confirms.
const closing = ref<string | null>(null)
let closingTimer: ReturnType<typeof setTimeout> | null = null

function keepOpen() {
  closing.value = null
  if (closingTimer) clearTimeout(closingTimer)
  closingTimer = null
}

function askToClose(id: string) {
  keepOpen()
  closing.value = id
  closingTimer = setTimeout(keepOpen, 4000)
  nextTick(() => document.querySelector<HTMLButtonElement>('.tab-confirm')?.focus())
}

function close(id: string, isExplore = false) {
  keepOpen()
  if (isExplore) emit('exploreRemove', id)
  else emit('remove', id)
}

function closeOnPressElsewhere(e: Event) {
  if (closing.value && !(e.target as Element).closest?.('.tab-confirm')) keepOpen()
}

// WebKit doesn't focus a pressed button, so only focus going somewhere counts.
function onConfirmBlur(e: FocusEvent) {
  if (e.relatedTarget) keepOpen()
}

onMounted(() => {
  document.addEventListener('click', closeOnOutsideClick, true)
  document.addEventListener('pointerdown', closeOnPressElsewhere, true)
})
onUnmounted(() => {
  document.removeEventListener('click', closeOnOutsideClick, true)
  document.removeEventListener('pointerdown', closeOnPressElsewhere, true)
  keepOpen()
})
</script>

<template>
  <div class="tab-bar">
    <template v-if="explore?.length">
      <div
        v-for="tab in explore"
        :key="tab.id"
        class="canvas-tab explore-tab"
        :class="{ active: tab.id === exploreActive }"
        :title="tab.name"
        @click="renamingId !== tab.id && emit('explore', tab.id)"
        @dblclick.stop="startRename(tab, true)"
        @contextmenu.prevent="showContextMenu(tab, $event, true)"
      >
        <button
          v-if="closing === tab.id"
          class="tab-confirm"
          title="Close this tab. Undo brings it back."
          @click.stop="close(tab.id, true)"
          @mousedown.stop
          @dblclick.stop
          @blur="onConfirmBlur"
          @keydown.stop
          @keydown.escape="keepOpen"
        >Close</button>
        <button
          v-else
          class="tab-close"
          :style="{ visibility: explore.length > 1 ? undefined : 'hidden' }"
          title="Close Explore tab"
          @click.stop="askToClose(tab.id)"
          @mousedown.stop
          @dblclick.stop
        >
          <svg viewBox="0 0 8 8" fill="none">
            <path d="M1.5 1.5l5 5M6.5 1.5l-5 5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
          </svg>
        </button>
        <input
          v-if="renamingId === tab.id"
          class="tab-rename-input"
          :value="renameValue"
          @input="renameValue = ($event.target as HTMLInputElement).value"
          @blur="commitRename"
          @keydown="onRenameKey"
          @click.stop
          @mousedown.stop
        />
        <span v-else class="tab-name">{{ tab.name }}</span>
      </div>
      <button v-if="exploreActive" class="tab-add" title="New Explore tab (Ctrl+B c)" aria-label="New Explore tab" @click="emit('exploreAdd')" @dblclick.stop>
        <svg viewBox="0 0 10 10" fill="none">
          <path d="M5 1v8M1 5h8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
        </svg>
      </button>
      <span class="tab-split" />
    </template>

    <div
      v-for="(tab, index) in canvases"
      :key="tab.id"
      class="canvas-tab"
      :class="{ active: tab.id === activeId }"
      :title="tab.name"
      @click="renamingId !== tab.id && emit('switch', tab.id)"
      @dblclick.stop="startRename(tab)"
      @contextmenu.prevent="showContextMenu(tab, $event)"
    >
      <!-- Close button — left side, fades in on hover -->
      <button
          v-if="closing === tab.id"
          class="tab-confirm"
          title="Close this tab. Undo brings it back."
          @click.stop="close(tab.id)"
          @mousedown.stop
          @dblclick.stop
          @blur="onConfirmBlur"
          @keydown.stop
          @keydown.escape="keepOpen"
        >Close</button>
        <button
        v-else
        class="tab-close"
        :style="{ visibility: canvases.length > 1 ? undefined : 'hidden' }"
        title="Close tab"
        @click.stop="canvases.length > 1 && askToClose(tab.id)"
        @mousedown.stop
        @dblclick.stop
      >
        <svg viewBox="0 0 8 8" fill="none">
          <path d="M1.5 1.5l5 5M6.5 1.5l-5 5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
        </svg>
      </button>

      <!-- Tab name or inline rename input -->
      <input
        v-if="renamingId === tab.id"
        class="tab-rename-input"
        :value="renameValue"
        @input="renameValue = ($event.target as HTMLInputElement).value"
        @blur="commitRename"
        @keydown="onRenameKey"
        @click.stop
        @mousedown.stop
      />
      <span v-else class="tab-name">{{ tab.name }}</span>

      <!-- Shortcut hint — right side, always visible for tabs 1–9 -->
      <span v-if="index < 9" class="tab-shortcut">⌘{{ index + 1 }}</span>
    </div>

    <button class="tab-add" title="New canvas (⌘T)" @click="emit('add')" @dblclick.stop>
      <svg viewBox="0 0 10 10" fill="none">
        <path d="M5 1v8M1 5h8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
      </svg>
    </button>
  </div>

  <Teleport to="body">
    <div
      v-if="ctxMenu"
      class="tab-ctx-menu"
      :style="{ left: ctxMenu.x + 'px', top: ctxMenu.y + 'px' }"
      @click.stop
    >
      <button class="ctx-item" @click="ctxRename">Rename</button>
      <button class="ctx-item" @click="ctxDuplicate">Duplicate</button>
      <button class="ctx-item" @click="ctxExport">Export tab as .sql.garden.json</button>
      <div class="ctx-divider" />
      <button class="ctx-item" :disabled="ctxTabs.length <= 1" @click="ctxClose">Close tab</button>
    </div>
  </Teleport>
</template>

<style scoped>
.tab-bar {
  display: flex;
  align-items: stretch;
  height: 32px;
  background: var(--surface-1);
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
  --wails-draggable: no-drag;
}
.tab-bar::-webkit-scrollbar { display: none; }

.canvas-tab {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  min-width: 80px;
  max-width: 200px;
  height: 100%;
  border-right: 1px solid var(--border);
  cursor: pointer;
  color: var(--text-secondary);
  font-size: 11px;
  flex-shrink: 0;
  position: relative;
  user-select: none;
  transition: background 0.1s;
}
.canvas-tab:hover { background: var(--surface-2); }
.canvas-tab.active {
  background: var(--surface-0, var(--canvas-bg));
  color: var(--text-primary);
  box-shadow: inset 0 -2px 0 var(--accent);
}

.tab-split { width: 1px; flex-shrink: 0; margin: 0 4px; background: var(--border); }

/* Close button — left, slides in on hover */
.tab-close {
  flex-shrink: 0;
  width: 14px;
  height: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 3px;
  color: var(--text-muted);
  background: none;
  border: none;
  padding: 0;
  opacity: 0;
  cursor: pointer;
  transition: opacity 0.15s, background 0.1s;
}
.canvas-tab:hover .tab-close { opacity: 1; }
.tab-close:hover { background: var(--surface-3, var(--surface-2)); color: var(--text-primary); }
.tab-close svg { width: 8px; height: 8px; }

.tab-confirm {
  flex-shrink: 0;
  font-size: 10px;
  font-weight: 600;
  padding: 2px 7px;
  border: 0;
  border-radius: 4px;
  background: var(--error, #f85149);
  color: #fff;
  cursor: pointer;
}

.tab-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

/* Shortcut hint — right, always shown */
.tab-shortcut {
  flex-shrink: 0;
  font-size: 9px;
  color: var(--text-muted);
  font-family: var(--font-mono, monospace);
  opacity: 0.6;
  letter-spacing: 0;
  margin-left: 0.5rem;
}
.canvas-tab.active .tab-shortcut { opacity: 0.8; }

.tab-rename-input {
  flex: 1;
  min-width: 0;
  background: transparent;
  border: 1px solid var(--accent);
  border-radius: 3px;
  color: var(--text-primary);
  font-size: 11px;
  font-family: inherit;
  padding: 1px 4px;
  outline: none;
}

.tab-add {
  flex-shrink: 0;
  width: 32px;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  background: none;
  border: none;
  border-right: 1px solid var(--border);
  cursor: pointer;
  transition: background 0.1s, color 0.1s;
}
.tab-add:hover { background: var(--surface-2); color: var(--text-primary); }
.tab-add svg { width: 10px; height: 10px; }

/* Tab context menu — teleported to body so it's not clipped by the tab bar */
.tab-ctx-menu {
  position: fixed;
  z-index: 9999;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 4px;
  box-shadow: 0 4px 16px rgba(0,0,0,0.18);
  min-width: 200px;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.ctx-item {
  display: block;
  width: 100%;
  text-align: left;
  background: none;
  border: none;
  border-radius: 4px;
  padding: 6px 10px;
  font-size: 12px;
  color: var(--text-primary);
  cursor: pointer;
  white-space: nowrap;
}
.ctx-item:hover { background: var(--surface-2); }
.ctx-item:disabled { color: var(--text-muted); cursor: default; }
.ctx-item:disabled:hover { background: none; }

.ctx-divider {
  height: 1px;
  background: var(--border);
  margin: 3px 0;
}
</style>
