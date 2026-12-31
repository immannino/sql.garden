<script setup lang="ts">
// Which of the canvas's cards a view shows, ticked many at a time.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { outlineTree, type OutlineItem } from '../lib/report'
import { addInOrder } from '../lib/views'
import { useSchemaStore, type CanvasNode, type CanvasView } from '../stores/schema'

const props = defineProps<{ view: CanvasView; allows?: ReadonlySet<CanvasNode['kind']> }>()
const schemaStore = useSchemaStore()

const open = ref(false)
const root = ref<HTMLElement | null>(null)

/** The canvas as an outline, a section followed by what's in it. */
const rows = computed(() => {
  const flat = (items: OutlineItem[], depth: number): { node: CanvasNode; depth: number; ids: string[] }[] =>
    items.flatMap((item) => {
      const inside = flat(item.children, depth + 1)
      const ids = [item.node.id, ...inside.map((r) => r.node.id)]
      return [{ node: item.node, depth, ids }, ...inside]
    })
  return flat(outlineTree(schemaStore.nodes, schemaStore.manualOrder), 0)
    .filter((r) => !props.allows || props.allows.has(r.node.kind))
    .map((r) => ({ ...r, ids: r.ids.filter((id) => !props.allows || props.allows.has(schemaStore.nodes.find((n) => n.id === id)!.kind)) }))
})

const followed = computed(() => schemaStore.nodes.find((n) => n.id === props.view.follows))
const follow = (id: string) => schemaStore.setViewFollows(props.view.id, props.view.follows === id ? undefined : id)

const shown = computed(() => new Set(props.view.cards))
const count = (ids: string[]) => ids.filter((id) => shown.value.has(id)).length

function set(ids: string[], on: boolean) {
  const taken = new Set(ids)
  const cards = on
    ? addInOrder(props.view.cards, ids, everything())
    : props.view.cards.filter((id) => !taken.has(id))
  schemaStore.setViewCards(props.view.id, cards)
}
const everything = () => rows.value.map((r) => r.node.id)

function onPressElsewhere(e: Event) {
  if (open.value && !root.value?.contains(e.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('pointerdown', onPressElsewhere, true))
onUnmounted(() => document.removeEventListener('pointerdown', onPressElsewhere, true))
</script>

<template>
  <div ref="root" class="view-cards" @keydown.escape.stop="open = false">
    <button type="button" class="cards-btn" aria-haspopup="true" :aria-expanded="open" @click="open = !open">
      {{ followed ? `Follows ${followed.name}` : `Cards ${count(everything())}/${rows.length}` }}
    </button>
    <div v-if="open" class="cards-menu" @contextmenu.stop>
      <div class="cards-all">
        <button type="button" @click="set(everything(), true)">All</button>
        <button type="button" @click="set(everything(), false)">None</button>
      </div>
      <p v-if="followed" class="cards-empty">Showing what’s in “{{ followed.name }}” as it changes. Ticking cards yourself stops that.</p>
      <p v-if="!rows.length" class="cards-empty">This canvas has no cards for this view yet.</p>
      <label v-for="r in rows" :key="r.node.id" :class="{ section: r.node.kind === 'section' }" :style="{ paddingLeft: `${8 + r.depth * 16}px` }">
        <input
          type="checkbox"
          :checked="count(r.ids) === r.ids.length"
          :indeterminate="count(r.ids) > 0 && count(r.ids) < r.ids.length"
          @change="set(r.ids, ($event.target as HTMLInputElement).checked)"
        />
        <span class="cards-dot" :style="{ background: r.node.color }" />
        <span class="cards-name">{{ r.node.name }}</span>
        <span class="cards-kind">{{ r.node.kind === 'markdown' ? 'note' : r.node.kind }}</span>
        <button
          v-if="r.node.kind === 'section'"
          type="button"
          class="cards-follow"
          :aria-pressed="view.follows === r.node.id"
          :title="view.follows === r.node.id ? 'Stop following this section' : 'Show this section’s cards, including ones added later'"
          @click.prevent="follow(r.node.id)"
        >{{ view.follows === r.node.id ? 'Following' : 'Follow' }}</button>
      </label>
    </div>
  </div>
</template>

<style scoped>
.view-cards { position: relative; }
.cards-btn { padding: 3px 12px; font-size: 12px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 5px; cursor: pointer; white-space: nowrap; }
.cards-menu { position: absolute; top: calc(100% + 4px); right: 0; z-index: 200; width: 260px; max-height: 60vh; overflow-y: auto; padding: 4px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-1); box-shadow: 0 8px 24px rgb(0 0 0 / 0.25); }
.cards-all { display: flex; gap: 6px; padding: 4px 6px 6px; border-bottom: 1px solid var(--border); }
.cards-all button { padding: 1px 10px; font-size: 11.5px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 4px; cursor: pointer; }
label { display: flex; align-items: center; gap: 7px; padding: 4px 8px; font-size: 12px; border-radius: 4px; cursor: pointer; }
label:hover { background: var(--surface-2); }
label.section { font-weight: 600; }
.cards-dot { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; }
.cards-name { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cards-kind { font-size: 10.5px; font-weight: 400; color: var(--text-muted); }
.cards-follow { flex-shrink: 0; padding: 0 8px; font-size: 11px; color: var(--text-primary); background: var(--surface-2); border: 1px solid var(--border); border-radius: 4px; cursor: pointer; }
.cards-follow[aria-pressed='true'] { border-color: var(--accent); color: var(--accent); }
.cards-empty { margin: 0; padding: 10px; font-size: 12px; color: var(--text-muted); }
</style>
