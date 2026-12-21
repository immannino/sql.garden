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
const DOT_R = 1.5 // screen px, constant across zoom levels
const MIN_GAP = 20 // screen px between dots; the gap stays in [MIN_GAP, 2 * MIN_GAP)

// The dots keep their size and spacing on screen at every zoom: zoomed out,
// every 2nd, 4th… dot is drawn; zoomed in, dots fill in between. They stay on
// the canvas lattice (GRID / 2 + n * GRID), so they still line up with nodes.
const cell = computed(() => {
  const k = Math.ceil(Math.log2(MIN_GAP / (GRID * props.view.zoom.value)))
  return GRID * 2 ** k
})
const transform = computed(() => {
  const { x, y } = props.view.pan.value
  const z = props.view.zoom.value
  // The dot sits mid-cell; shift the pattern so it lands on GRID / 2 + n * cell.
  const off = (GRID / 2 - cell.value / 2) * z
  return `translate(${x + off} ${y + off}) scale(${z})`
})
const dotR = computed(() => DOT_R / props.view.zoom.value)
</script>

<template>
  <div class="canvas-grid">
    <svg v-if="showGrid" class="canvas-grid-svg" aria-hidden="true">
      <defs>
        <pattern :id="patternId" :width="cell" :height="cell" patternUnits="userSpaceOnUse" :patternTransform="transform">
          <circle :cx="cell / 2" :cy="cell / 2" :r="dotR" fill="#2d3748" />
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
