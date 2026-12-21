<script setup lang="ts">
import { usePrefs } from '../../composables/usePrefs'

// The dot grid is a fixed background: the same small dots at the same spacing
// whatever the zoom or pan, drawn once by CSS rather than redrawn as you move.
const { showGrid } = usePrefs()
</script>

<template>
  <div class="canvas-grid" :class="{ dots: showGrid }" />
</template>

<style scoped>
.canvas-grid {
  position: absolute;
  inset: 0;
  background-color: var(--canvas-bg);
  pointer-events: none;
}
.canvas-grid.dots {
  background-image: radial-gradient(circle, #2d3748 1px, transparent 1.25px);
  background-size: 20px 20px;
  background-position: 10px 10px;
}
</style>
