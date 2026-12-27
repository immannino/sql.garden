<script setup lang="ts">
// The in-window menu bar: the desktop app's menus (lib/menus.json) drawn in the
// window. The web sandbox uses it, and so does the desktop app on Windows and
// Linux, where `desktop` adds the items only the app has.
import { computed, onUnmounted, ref, watch } from 'vue'
import { accelLabel, inWindowMenus, type MenuItem } from '../lib/menus'

const props = defineProps<{
  desktop?: boolean
  recents?: { path: string; name: string; exists: boolean }[]
  disabled?: string[]
}>()
const emit = defineEmits<{ command: [id: string]; opening: [title: string]; 'open-recent': [path: string] }>()

// Keys the browser keeps for itself (new tab, reopen tab…): shown nowhere in
// the web sandbox, since they can't work there.
const BROWSER_KEYS = new Set(['CmdOrCtrl+T', 'CmdOrCtrl+Shift+T', 'CmdOrCtrl+N', 'CmdOrCtrl+Shift+N', 'CmdOrCtrl+W'])

const menus = computed(() => inWindowMenus(!!props.desktop))

function shortcut(it: MenuItem): string {
  if (it.accel && (props.desktop || !BROWSER_KEYS.has(it.accel))) return accelLabel(it.accel)
  if (it.hint) return it.hint.length === 1 ? it.hint.toUpperCase() : accelLabel(it.hint)
  return ''
}

const open = ref<string | null>(null)
const root = ref<HTMLElement | null>(null)

function toggle(title: string) {
  open.value = open.value === title ? null : title
}
function openRecent(path: string) {
  open.value = null
  emit('open-recent', path)
}
function hover(title: string) {
  if (open.value && open.value !== title) open.value = title
}
function run(it: MenuItem) {
  open.value = null
  emit('command', it.id!)
}

function onDown(e: PointerEvent) {
  if (!root.value?.contains(e.target as Node)) open.value = null
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') { e.stopPropagation(); open.value = null }
}
watch(open, (o) => {
  if (o) emit('opening', o)
  if (o) {
    window.addEventListener('pointerdown', onDown, true)
    window.addEventListener('keydown', onKey, true)
  } else {
    window.removeEventListener('pointerdown', onDown, true)
    window.removeEventListener('keydown', onKey, true)
  }
})
onUnmounted(() => {
  open.value = null
  window.removeEventListener('pointerdown', onDown, true)
  window.removeEventListener('keydown', onKey, true)
})
</script>

<template>
  <!-- mousedown.prevent keeps the focus in the query or field being edited, so Cut, Paste and Undo act on it -->
  <nav ref="root" class="app-menubar" aria-label="Menu bar" @mousedown.prevent>
    <div v-for="m in menus" :key="m.title" class="menu">
      <button
        class="menu-title"
        :class="{ open: open === m.title }"
        :aria-expanded="open === m.title"
        @click="toggle(m.title)"
        @mouseenter="hover(m.title)"
      >{{ m.title }}</button>
      <div v-if="open === m.title" class="menu-drop" role="menu">
        <template v-for="(it, i) in m.rows" :key="i">
          <div v-if="it === '-'" class="menu-sep" />
          <div v-else-if="it.id === 'open-recent'" class="menu-sub">
            <button class="menu-item" role="menuitem" aria-haspopup="menu">
              <span>{{ it.label }}</span>
              <kbd>▸</kbd>
            </button>
            <div class="menu-drop menu-fly" role="menu">
              <button
                v-for="r in recents"
                :key="r.path"
                class="menu-item"
                role="menuitem"
                :disabled="!r.exists"
                :title="r.path"
                @click="openRecent(r.path)"
              >{{ r.name }}</button>
              <button v-if="!recents?.length" class="menu-item" disabled>No Recent Workspaces</button>
            </div>
          </div>
          <button v-else class="menu-item" role="menuitem" :disabled="disabled?.includes(it.id!)" @click="run(it)">
            <span>{{ it.label }}</span>
            <kbd v-if="shortcut(it)">{{ shortcut(it) }}</kbd>
          </button>
        </template>
      </div>
    </div>
  </nav>
</template>

<style scoped>
.app-menubar {
  display: flex;
  align-items: center;
  gap: 1px;
  flex-shrink: 0;
  --wails-draggable: no-drag;
}

.menu {
  position: relative;
}

.menu-title {
  padding: 4px 9px;
  font-size: 12.5px;
  color: var(--text-secondary);
  background: transparent;
  border: none;
  border-radius: 5px;
  cursor: default;
}

.menu-title:hover,
.menu-title.open {
  color: var(--text-primary);
  background: var(--surface-2);
}

.menu-drop {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 1000;
  min-width: 230px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  box-shadow: 0 8px 28px rgba(0, 0, 0, 0.3);
}

.menu-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  padding: 6px 10px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: transparent;
  border: none;
  border-radius: 5px;
  text-align: left;
  cursor: default;
}

.menu-item:disabled {
  opacity: 0.45;
}

.menu-sub {
  position: relative;
  display: flex;
  flex-direction: column;
}

.menu-fly {
  display: none;
  top: -5px;
  left: 100%;
}

.menu-sub:hover > .menu-fly,
.menu-sub:focus-within > .menu-fly {
  display: flex;
}

.menu-item:not(:disabled):hover {
  background: var(--accent, #3b82f6);
  color: #fff;
}

.menu-item:not(:disabled):hover kbd {
  color: rgba(255, 255, 255, 0.85);
}

.menu-item kbd {
  font-family: var(--font-sans, inherit);
  font-size: 11.5px;
  color: var(--text-muted);
}

.menu-sep {
  height: 1px;
  margin: 4px 6px;
  background: var(--border);
}
</style>
