<script setup lang="ts">
// The space between two blocks: a + that adds a card right there, and the line
// that shows where a dragged one would land.
import { computed, inject, nextTick, onUnmounted, ref, watch } from 'vue'
import type { OutlineTarget } from '../../lib/outline'
import { documentContext, type InsertKind } from './context'

const props = defineProps<{ target: OutlineTarget; disabled?: boolean }>()
const ctx = inject(documentContext)!

const open = ref(false)
const root = ref<HTMLElement | null>(null)

const active = computed(() => !props.disabled
  && ctx.dragId.value !== null
  && ctx.dropAt.value?.id === props.target.id
  && ctx.dropAt.value?.place === props.target.place)

const choices: { kind: InsertKind; label: string }[] = [
  { kind: 'markdown', label: 'Note' },
  { kind: 'query', label: 'Query' },
  { kind: 'chart', label: 'Chart' },
  { kind: 'section', label: 'Section' },
]

async function toggle() {
  open.value = !open.value
  if (!open.value) return
  await nextTick()
  root.value?.querySelector<HTMLButtonElement>('.doc-insert-menu button')?.focus()
}

function pick(kind: InsertKind) {
  open.value = false
  ctx.insert(kind, props.target)
}

const outside = (target: EventTarget | null) => !root.value?.contains(target as Node | null)

// WebKit doesn't focus a button that's pressed, so pressing a menu item takes
// focus to nothing. Only focus going somewhere else closes the menu; a press
// outside it does too.
function onFocusOut(e: FocusEvent) {
  if (e.relatedTarget && outside(e.relatedTarget)) open.value = false
}

function onPointerDown(e: Event) {
  if (outside(e.target)) open.value = false
}

watch(open, (isOpen) => {
  if (isOpen) document.addEventListener('pointerdown', onPointerDown, true)
  else document.removeEventListener('pointerdown', onPointerDown, true)
})
onUnmounted(() => document.removeEventListener('pointerdown', onPointerDown, true))

function onDragOver(e: DragEvent) {
  if (props.disabled || ctx.dragId.value === null) return
  e.preventDefault()
  e.stopPropagation()
  ctx.dropSide.value = null
  ctx.dropAt.value = props.target
}
</script>

<template>
  <div
    ref="root"
    class="doc-insert"
    :class="{ open, active }"
    @dragover="onDragOver"
    @focusout="onFocusOut"
    @keydown.escape="open = false"
  >
    <span class="doc-insert-line" />
    <button
      type="button"
      class="doc-insert-btn"
      title="Insert here"
      aria-label="Insert here"
      :aria-expanded="open"
      @click="toggle"
    >
      <!-- Drawn, not typed: a "+" glyph doesn't sit in the middle of its line. -->
      <svg viewBox="0 0 10 10" width="10" height="10" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" aria-hidden="true">
        <path d="M5 1v8M1 5h8" />
      </svg>
    </button>
    <div v-if="open" class="doc-insert-menu" role="menu">
      <button
        v-for="c in choices"
        :key="c.kind"
        type="button"
        role="menuitem"
        :disabled="(c.kind === 'query' || c.kind === 'chart') && !ctx.ready.value"
        @click="pick(c.kind)"
      >{{ c.label }}</button>
    </div>
  </div>
</template>

<style scoped>
.doc-insert {
  position: relative;
  height: 16px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.doc-insert-line {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  border-radius: 1px;
  background: var(--accent);
  opacity: 0;
}
.doc-insert.active .doc-insert-line { opacity: 1; }
.doc-insert.open .doc-insert-line,
.doc-insert:hover .doc-insert-line { opacity: 0.4; }
.doc-insert.active .doc-insert-line { opacity: 1; }

.doc-insert-btn {
  position: relative;
  width: 20px;
  height: 20px;
  padding: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  border: 1px solid var(--border);
  background: var(--surface-1);
  color: var(--text-secondary);
  cursor: pointer;
  opacity: 0;
}
.doc-insert:hover .doc-insert-btn,
.doc-insert.open .doc-insert-btn,
.doc-insert-btn:focus-visible { opacity: 1; }
.doc-insert-btn:hover { color: var(--text-primary); border-color: var(--accent); }

.doc-insert-menu {
  position: absolute;
  top: 100%;
  z-index: 20;
  display: flex;
  gap: 4px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  box-shadow: 0 6px 20px rgb(0 0 0 / 0.18);
}
.doc-insert-menu button {
  font-size: 12px;
  padding: 4px 10px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-primary);
  cursor: pointer;
}
.doc-insert-menu button:hover:not(:disabled),
.doc-insert-menu button:focus-visible { background: var(--surface-2); }
.doc-insert-menu button:disabled { opacity: 0.45; cursor: default; }
</style>
