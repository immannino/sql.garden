<script setup lang="ts">
import { computed, useId } from 'vue'
import { usePrefs } from '../../composables/usePrefs'
import type { CanvasView } from './types'

// Dot grid drawn as an SVG pattern whose patternTransform is exactly the node
// layer's transform (translate(pan) scale(zoom)). A CSS background with
// background-size = 24*zoom px gets snapped to device pixels, so the dots
// drifted against the nodes away from the origin and slid while zooming.
const props = defineProps<{ view: CanvasView }>()
const { showGrid } = usePrefs()
const patternId = `canvas-grid-${useId()}`

const GRID = 24
// Dot radius in screen px at 100% and closer in. Zoomed out, a dot shrinks
// with the canvas, so the grid gets finer rather than heavier.
const DOT_R = 1

const transform = computed(() => {
  const { x, y } = props.view.pan.value
  return `translate(${x} ${y}) scale(${props.view.zoom.value})`
})
const dotR = computed(() => DOT_R / Math.max(1, props.view.zoom.value))
</script>

<template>
  <div class="canvas-grid">
    <svg v-if="showGrid" class="canvas-grid-svg" aria-hidden="true">
      <defs>
        <pattern :id="patternId" :width="GRID" :height="GRID" patternUnits="userSpaceOnUse" :patternTransform="transform">
          <circle :cx="GRID / 2" :cy="GRID / 2" :r="dotR" fill="#2d3748" />
        </pattern>
      </defs>
      <rect width="100%" height="100%" :fill="`url(#${patternId})`" />
    </svg>
  </div>
</template>

<style scoped>
.canvas-grid {
  position: absolute;
  inset: 0;
  background-color: var(--canvas-bg);
  pointer-events: none;
}
.canvas-grid-svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  display: block;
}
</style>
