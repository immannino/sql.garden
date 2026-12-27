<script setup lang="ts">
import { computed } from 'vue'
import type { CanvasNode } from '../../stores/schema'
import { getNodeCanvasBounds } from '../../lib/canvasGeometry'
import { useContextMenu } from '../../composables/useContextMenu'

// Lightweight stand-in for a card at low zoom: same footprint, no editor /
// chart / table DOM. Supports select + drag + context menu.
const props = defineProps<{ node: CanvasNode; selected: boolean }>()
const emit = defineEmits<{ 'drag-start': [payload: { id: string; mouseX: number; mouseY: number; shiftKey: boolean }] }>()
const { openNodeMenu } = useContextMenu()

const KIND_LABEL: Record<CanvasNode['kind'], string> = {
  table: 'Table', query: 'Query', chart: 'Chart', markdown: 'Note', section: 'Section',
  data: 'Data', ingest: 'Ingest', exercise: 'Exercise', test: 'Test',
}
const b = computed(() => getNodeCanvasBounds(props.node))

function onMouseDown(e: MouseEvent) {
  if (e.button !== 0) return
  e.stopPropagation()
  emit('drag-start', { id: props.node.id, mouseX: e.clientX, mouseY: e.clientY, shiftKey: e.shiftKey })
}
</script>

<template>
  <div
    class="node-placeholder"
    :class="{ selected, section: node.kind === 'section' }"
    :data-node-kind="node.kind"
    :style="{ left: `${b.x}px`, top: `${b.y}px`, width: `${b.w}px`, height: `${b.h}px`, '--node-color': node.color }"
    @mousedown="onMouseDown"
    @contextmenu.prevent.stop="openNodeMenu(node.id, $event.clientX, $event.clientY)"
  >
    <div class="ph-header">
      <span class="ph-kind">{{ KIND_LABEL[node.kind] }}</span>
      <span class="ph-name">{{ node.name }}</span>
    </div>
  </div>
</template>

<style scoped>
.node-placeholder {
  position: absolute;
  box-sizing: border-box;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-top: 3px solid var(--node-color, var(--accent));
  border-radius: 8px;
  overflow: hidden;
  cursor: grab;
  user-select: none;
}
.node-placeholder.section {
  background: color-mix(in srgb, var(--node-color, #6366f1) 5%, transparent);
  border: 1.5px solid var(--node-color, #6366f1);
}
.node-placeholder.selected {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
.ph-header {
  display: flex;
  gap: 8px;
  align-items: baseline;
  padding: 8px 12px;
  font-size: 13px;
  white-space: nowrap;
}
.ph-kind {
  color: var(--text-muted);
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}
.ph-name {
  color: var(--text-primary);
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
