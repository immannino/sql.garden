<script setup lang="ts">
// The web sandbox's menu bar: the desktop app's menus (lib/menus.json) drawn
// in the window, without the items only the desktop app has.
import { computed, onUnmounted, ref, watch } from 'vue'
import { MENUS, accelLabel, type MenuItem } from '../lib/menus'

const emit = defineEmits<{ command: [id: string] }>()

// Keys the browser keeps for itself (new tab, reopen tab…): shown nowhere, since they can't work here.
const BROWSER_KEYS = new Set(['CmdOrCtrl+T', 'CmdOrCtrl+Shift+T', 'CmdOrCtrl+N', 'CmdOrCtrl+Shift+N', 'CmdOrCtrl+W'])

type Row = MenuItem | '-'
const menus = computed(() =>
  MENUS.filter((m) => !m.mac && !m.role).map((m) => {
    const rows: Row[] = []
    for (const it of m.items ?? []) {
      if (it === '-') {
        if (rows.length && rows[rows.length - 1] !== '-') rows.push('-')
      } else if (it.id && !it.role && !it.desktop) {
        rows.push(it)
      }
    }
    while (rows[rows.length - 1] === '-') rows.pop()
    return { title: m.title, rows }
  }).filter((m) => m.rows.length),
)

function shortcut(it: MenuItem): string {
  if (it.accel && !BROWSER_KEYS.has(it.accel)) return accelLabel(it.accel)
  if (it.hint) return it.hint.length === 1 ? it.hint.toUpperCase() : accelLabel(it.hint)
  return ''
}

const open = ref<string | null>(null)
const root = ref<HTMLElement | null>(null)

function toggle(title: string) {
  open.value = open.value === title ? null : title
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
  if (o) {
    window.addEventListener('pointerdown', onDown, true)
    window.addEventListener('keydown', onKey, true)
  } else {
    window.removeEventListener('pointerdown', onDown, true)
    window.removeEventListener('keydown', onKey, true)
  }
})
onUnmounted(() => { open.value = null })
</script>

<template>
  <nav ref="root" class="app-menubar" aria-label="Menu bar">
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
          <button v-else class="menu-item" role="menuitem" @click="run(it)">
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

.menu-item:hover {
  background: var(--accent, #3b82f6);
  color: #fff;
}

.menu-item:hover kbd {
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
