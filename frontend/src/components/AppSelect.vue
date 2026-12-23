<script setup lang="ts">
// The app's dropdown, used in place of <select> so menus look the same on every
// platform. It takes the same <option> children and emits the same events:
//   <AppSelect :value="x" @change="…$event.target.value"> or v-model="x".
import { computed, nextTick, onUnmounted, ref, useSlots, type VNode } from 'vue'

const props = defineProps<{ value?: unknown; modelValue?: unknown; disabled?: boolean }>()
const emit = defineEmits<{ change: [e: Event]; 'update:modelValue': [value: any] }>()
const slots = useSlots()

interface Option { value: unknown; label: string; disabled: boolean }

function textOf(children: unknown): string {
  if (typeof children === 'string') return children
  if (Array.isArray(children)) return children.map((c) => textOf((c as VNode)?.children ?? c)).join('')
  return ''
}

function read(nodes: VNode[], out: Option[] = []): Option[] {
  for (const n of nodes) {
    if (n.type === 'option') {
      const label = textOf(n.children).trim()
      const p = (n.props ?? {}) as Record<string, unknown>
      out.push({ value: 'value' in p ? p.value : label, label, disabled: p.disabled === '' || !!p.disabled })
    } else if (Array.isArray(n.children)) {
      read(n.children as VNode[], out) // v-for and <template>
    }
  }
  return out
}

// Read while rendering, so the list follows whatever the slot depends on.
let all: Option[] = []
const options = () => (all = read((slots.default?.() ?? []) as VNode[]))

const current = computed(() => (props.modelValue !== undefined ? props.modelValue : props.value))
const same = (a: unknown, b: unknown) => String(a ?? '') === String(b ?? '')
const label = (list: Option[]) => list.find((o) => same(o.value, current.value))?.label ?? ''

const open = ref(false)
const query = ref('')
const active = ref(0)
const trigger = ref<HTMLButtonElement | null>(null)
const pop = ref<HTMLElement | null>(null)
const place = ref<Record<string, string>>({})
// A long list gets a box to narrow it by typing.
const SEARCH_AFTER = 7
const searching = ref(false)

const shown = () => {
  const q = query.value.trim().toLowerCase()
  return q ? all.filter((o) => o.label.toLowerCase().includes(q)) : all
}
const usable = (i: number) => !!shown()[i] && !shown()[i].disabled

async function show(typed = '') {
  if (props.disabled || open.value) return
  options()
  searching.value = all.length > SEARCH_AFTER || typed !== ''
  query.value = typed
  active.value = Math.max(0, shown().findIndex((o) => same(o.value, current.value)))
  const r = trigger.value!.getBoundingClientRect()
  const below = window.innerHeight - r.bottom
  const up = below < 260 && r.top > below
  place.value = {
    left: `${Math.min(r.left, window.innerWidth - Math.max(r.width, 200) - 8)}px`,
    minWidth: `${r.width}px`,
    maxHeight: `${Math.max(120, Math.min(300, (up ? r.top : below) - 12))}px`,
    ...(up ? { bottom: `${window.innerHeight - r.top + 4}px` } : { top: `${r.bottom + 4}px` }),
  }
  open.value = true
  window.addEventListener('pointerdown', outside, true)
  window.addEventListener('resize', hide)
  window.addEventListener('wheel', outside, true)
  await nextTick()
  ;(pop.value?.querySelector('input') ?? pop.value)?.focus({ preventScroll: true })
  reveal()
}

function hide() {
  open.value = false
  window.removeEventListener('pointerdown', outside, true)
  window.removeEventListener('resize', hide)
  window.removeEventListener('wheel', outside, true)
}
function close() {
  hide()
  trigger.value?.focus({ preventScroll: true })
}
function outside(e: Event) {
  const t = e.target as Node
  if (!pop.value?.contains(t) && !trigger.value?.contains(t)) hide()
}
onUnmounted(hide)

function pick(o: Option) {
  if (o.disabled) return
  close()
  if (same(o.value, current.value)) return
  emit('update:modelValue', o.value)
  emit('change', { target: { value: String(o.value ?? '') } } as unknown as Event)
}

const reveal = () => nextTick(() => pop.value?.querySelector('.active')?.scrollIntoView?.({ block: 'nearest' }))

function step(by: number) {
  const n = shown().length
  for (let i = 1; i <= n; i++) {
    const next = (((active.value + by * i) % n) + n) % n
    if (usable(next)) { active.value = next; break }
  }
  reveal()
}

// Keys stay here: none should reach the canvas's shortcuts or close a dialog.
function onListKey(e: KeyboardEvent) {
  e.stopPropagation()
  if (e.key === 'ArrowDown') { e.preventDefault(); step(1) }
  else if (e.key === 'ArrowUp') { e.preventDefault(); step(-1) }
  else if (e.key === 'Home' && !searching.value) { e.preventDefault(); active.value = -1; step(1) }
  else if (e.key === 'End' && !searching.value) { e.preventDefault(); active.value = 0; step(-1) }
  else if (e.key === 'Enter') { e.preventDefault(); if (shown()[active.value]) pick(shown()[active.value]) }
  else if (e.key === 'Escape') { e.preventDefault(); close() }
  else if (e.key === 'Tab') close()
}

function onTriggerKey(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey) return
  if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) { e.preventDefault(); e.stopPropagation(); show() }
  else if (e.key.length === 1) { e.preventDefault(); e.stopPropagation(); show(e.key) }
}
</script>

<template>
  <button
    ref="trigger"
    type="button"
    class="app-select"
    :disabled="disabled"
    aria-haspopup="listbox"
    :aria-expanded="open"
    @click="open ? hide() : show()"
    @keydown="onTriggerKey"
  >
    <span class="app-select-label">{{ label(options()) || '\u00a0' }}</span>
    <svg class="app-select-caret" viewBox="0 0 8 8" aria-hidden="true"><path d="M1.5 3l2.5 2.5L6.5 3" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"/></svg>
    <Teleport v-if="open" to="body">
      <div ref="pop" class="app-select-pop" :style="place" tabindex="-1" @keydown="onListKey" @mousedown.stop @click.stop @dblclick.stop>
        <input v-if="searching" v-model="query" class="app-select-search" placeholder="Type to find…" aria-label="Find an option" @input="active = 0" />
        <ul role="listbox">
          <li
            v-for="(o, i) in shown()"
            :key="i"
            role="option"
            :aria-selected="same(o.value, current)"
            :aria-disabled="o.disabled"
            :class="{ active: i === active, selected: same(o.value, current), disabled: o.disabled }"
            @mouseenter="active = i"
            @click="pick(o)"
          >{{ o.label }}</li>
          <li v-if="!shown().length" class="disabled">No matches</li>
        </ul>
      </div>
    </Teleport>
  </button>
</template>
