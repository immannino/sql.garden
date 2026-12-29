<script setup lang="ts">
// The line that shows where a dragged card will land.
import type { DropLine } from '../lib/dropLine'

defineProps<{ line: DropLine }>()
</script>

<template>
  <div
    class="drop-line"
    :class="[line.side === 'left' || line.side === 'right' ? 'upright' : 'across', line.side]"
    :style="{ left: `${line.left}px`, top: `${line.top}px`, width: `${line.width}px`, height: `${line.height}px` }"
    aria-hidden="true"
  >
    <span>{{ line.side === 'left' || line.side === 'right' ? 'Beside' : 'New row' }}</span>
  </div>
</template>

<style scoped>
.drop-line { position: absolute; z-index: 30; border-radius: 1px; background: var(--accent); pointer-events: none; }
span { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); padding: 1px 8px; border-radius: 9px; background: var(--accent); color: #fff; font-size: 10.5px; font-weight: 600; white-space: nowrap; }
/* Toward the card it lands beside, so it isn't cut off at the view's edge. */
.right span { transform: translate(calc(-100% + 6px), -50%); }
.left span { transform: translate(-6px, -50%); }
</style>
