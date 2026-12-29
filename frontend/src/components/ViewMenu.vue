<script setup lang="ts">
// Rename, duplicate and delete for one view, wherever its menu is opened from.
import { onMounted, onUnmounted } from 'vue'
import { useTwoStep } from '../composables/useTwoStep'
import { exportView, type ViewExportFormat } from '../composables/useViewExport'
import { useSchemaStore } from '../stores/schema'

const props = defineProps<{ id: string; x: number; y: number }>()
const emit = defineEmits<{ rename: [id: string]; duplicate: [id: string]; export: []; close: [] }>()

const schemaStore = useSchemaStore()
const deletion = useTwoStep(() => {
  schemaStore.removeView(props.id)
  emit('close')
})

function act(event: 'rename' | 'duplicate') {
  if (event === 'rename') emit('rename', props.id)
  else emit('duplicate', props.id)
  emit('close')
}

const FORMATS: { id: ViewExportFormat; label: string }[] = [
  { id: 'html', label: 'Export as HTML…' },
  { id: 'markdown', label: 'Export as Markdown…' },
  { id: 'pdf', label: 'Export as PDF…' },
]
function exportAs(format: ViewExportFormat) {
  exportView(props.id, format)
  emit('export')
  emit('close')
}

function onPressElsewhere(e: Event) {
  if (!(e.target as Element).closest?.('.view-context, .view-more')) emit('close')
}
function onEscape(e: KeyboardEvent) {
  if (e.key !== 'Escape') return
  e.stopPropagation()
  emit('close')
}
onMounted(() => {
  document.addEventListener('pointerdown', onPressElsewhere, true)
  document.addEventListener('keydown', onEscape, true)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', onPressElsewhere, true)
  document.removeEventListener('keydown', onEscape, true)
})
</script>

<template>
  <Teleport to="body">
    <div class="view-context" :style="{ left: Math.min(x, 10000) + 'px', top: y + 'px' }" @contextmenu.prevent>
      <button type="button" @click="act('rename')">Rename</button>
      <button type="button" @click="act('duplicate')">Duplicate</button>
      <hr>
      <button v-for="f in FORMATS" :key="f.id" type="button" @click="exportAs(f.id)">{{ f.label }}</button>
      <hr>
      <button type="button" class="danger" title="Its cards stay on the canvas" @click="deletion.press">{{ deletion.armed.value ? 'Delete?' : 'Delete view' }}</button>
    </div>
  </Teleport>
</template>

<style scoped>
.view-context { position: fixed; z-index: 2000; display: flex; flex-direction: column; min-width: 140px; padding: 4px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-1); box-shadow: 0 8px 24px rgb(0 0 0 / 0.25); }
button { padding: 5px 10px; font-size: 12px; text-align: left; border: none; border-radius: 4px; background: none; color: var(--text-primary); cursor: pointer; }
button:hover { background: var(--surface-2); }
hr { width: 100%; margin: 4px 0; border: none; border-top: 1px solid var(--border); }
button.danger { color: var(--error, #f85149); }
</style>
