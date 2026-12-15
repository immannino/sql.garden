<script setup lang="ts">
import { computed } from 'vue'
import type { CanvasView } from './types'

const props = defineProps<{ view: CanvasView }>()
const zoomPct = computed(() => Math.round(props.view.zoom.value * 100))
const rect = computed(() => {
  const r = props.view.marquee.value
  return r && (r.w > 2 || r.h > 2) ? r : null
})
</script>

<template>
  <!-- Marquee selection rect (viewport-space) -->
  <div
    v-if="rect"
    class="marquee-rect"
    :style="{ left: rect.x + 'px', top: rect.y + 'px', width: rect.w + 'px', height: rect.h + 'px' }"
  />
  <div class="zoom-badge">{{ zoomPct }}%</div>
</template>

<style scoped>
.zoom-badge {
  position: absolute;
  bottom: 16px;
  right: 16px;
  font-size: 11px;
  font-family: var(--font-mono);
  color: var(--text-muted);
  background: var(--surface-1);
  border: 1px solid var(--border);
  padding: 3px 8px;
  border-radius: 4px;
  pointer-events: none;
  user-select: none;
}

.marquee-rect {
  position: absolute;
  border: 1.5px dashed #6ea6ff;
  background: rgba(110, 166, 255, 0.08);
  border-radius: 2px;
  pointer-events: none;
  user-select: none;
  z-index: 9999;
}
</style>
