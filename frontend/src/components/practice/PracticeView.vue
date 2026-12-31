<script setup lang="ts">
// One exercise per page, for the canvas in view. The cards stay the source:
// what's typed here is the card's SQL.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import PracticePage from './PracticePage.vue'
import { useSchemaStore } from '../../stores/schema'
import { useExerciseResults } from '../../composables/useExerciseResults'
import { orderedExercises } from '../../lib/exerciseOrder'

const props = defineProps<{ start?: string }>()
const emit = defineEmits<{ close: [] }>()
const schemaStore = useSchemaStore()
const { getResult } = useExerciseResults()

const exercises = computed(() => orderedExercises(schemaStore.nodes))
const passed = computed(() => exercises.value.filter((n) => getResult(n.id).passed).length)
// Start where asked, else at the first one not yet solved.
const currentId = ref(props.start ?? (exercises.value.find((n) => !getResult(n.id).passed) ?? exercises.value[0])?.id)
const index = computed(() => Math.max(0, exercises.value.findIndex((n) => n.id === currentId.value)))
const current = computed(() => exercises.value[index.value])
const go = (i: number) => { currentId.value = exercises.value[i]?.id ?? currentId.value }

watch(() => exercises.value.length, (n) => { if (!n) emit('close') })

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && !e.defaultPrevented) emit('close')
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="practice-view">
    <nav class="list">
      <button class="back" title="Back to the canvas (Esc)" @click="emit('close')">← Canvas</button>
      <span class="score">{{ passed }} of {{ exercises.length }} solved</span>
      <button
        v-for="(n, i) in exercises"
        :key="n.id"
        class="item"
        :class="{ active: i === index }"
        @click="go(i)"
      >
        <span class="mark" :class="{ pass: getResult(n.id).passed, fail: getResult(n.id).passed === false }">
          {{ getResult(n.id).passed ? '✓' : i + 1 }}
        </span>
        <span class="name">{{ n.name }}</span>
      </button>
    </nav>

    <PracticePage
      v-if="current"
      :key="current.id"
      :node="current"
      :position="`${index + 1} of ${exercises.length}`"
      :has-previous="index > 0"
      :has-next="index < exercises.length - 1"
      @previous="go(index - 1)"
      @next="go(index + 1)"
    />
  </div>
</template>

<style scoped>
.practice-view { flex: 1; display: flex; min-height: 0; background: var(--surface-0, var(--surface-1)); }
.list {
  width: 220px; flex-shrink: 0; display: flex; flex-direction: column; gap: 2px; padding: 10px;
  border-right: 1px solid var(--border); background: var(--surface-1); overflow-y: auto;
}
.back { align-self: flex-start; background: none; border: none; color: var(--text-secondary); font-size: 12px; cursor: pointer; padding: 2px 4px; }
.back:hover { color: var(--accent); }
.score { font-size: 11px; color: var(--text-muted); padding: 8px 4px 4px; }
.item {
  display: flex; gap: 8px; align-items: center; text-align: left; padding: 6px; font-size: 12px;
  background: none; border: none; border-radius: 5px; color: var(--text-primary); cursor: pointer;
}
.item:hover { background: var(--surface-2); }
.item.active { background: color-mix(in srgb, var(--accent) 16%, transparent); }
.mark { width: 18px; flex-shrink: 0; text-align: center; color: var(--text-muted); }
.mark.pass { color: #34d399; }
.mark.fail { color: #f87171; }
.name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
