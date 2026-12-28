<script setup lang="ts">
import { computed } from 'vue'
import { hiddenIds } from '../../lib/presentation'
import { useSchemaStore } from '../../stores/schema'
import type { CanvasNode, ChartNode, DataNode } from '../../stores/schema'
import type { CanvasView } from './types'

const props = defineProps<{ view: CanvasView }>()
const schemaStore = useSchemaStore()


const NODE_DEFAULT_W: Record<string, number> = { query: 360, table: 240, chart: 340, data: 220, markdown: 300, section: 400 }

// Edge list depends only on sourceId wiring, not positions.
const edges = computed(() => {
  const byId = new Map<string, CanvasNode>()
  for (const n of schemaStore.nodes) byId.set(n.id, n)
  const out: { id: string; src: CanvasNode; dst: CanvasNode }[] = []
  for (const node of schemaStore.nodes) {
    const srcId = (node as ChartNode | DataNode).sourceId
    if (!srcId) continue
    const src = byId.get(srcId)
    if (src) out.push({ id: `${srcId}->${node.id}`, src, dst: node })
  }
  return out
})

const links = computed(() => {
  const drag = props.view.dragOffset.value
  const off = (id: string) => (drag && drag.ids.has(id) ? drag : null)
  const hidden = hiddenIds(schemaStore.nodes, 'canvas')
  const visible = edges.value.filter((e) => !hidden.has(e.src.id) && !hidden.has(e.dst.id))
  return visible.map(({ id, src, dst }) => {
    const so = off(src.id), d = off(dst.id)
    const srcW = (src as any).w ?? NODE_DEFAULT_W[src.kind] ?? 300
    const x1 = src.x + srcW + (so?.dx ?? 0)
    const y1 = src.y + 20 + (so?.dy ?? 0)
    const x2 = dst.x + (d?.dx ?? 0)
    const y2 = dst.y + 20 + (d?.dy ?? 0)
    const dx = Math.max(Math.abs(x2 - x1) * 0.4, 80)
    return { id, d: `M${x1},${y1} C${x1 + dx},${y1} ${x2 - dx},${y2} ${x2},${y2}` }
  })
})
</script>

<template>
  <svg v-if="links.length" class="lineage-svg" aria-hidden="true">
    <defs>
      <marker id="lineage-arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto">
        <path d="M0,0 L0,6 L8,3 z" fill="var(--accent)" fill-opacity="0.45" />
      </marker>
    </defs>
    <path
      v-for="link in links"
      :key="link.id"
      :d="link.d"
      class="lineage-path"
      marker-end="url(#lineage-arrow)"
    />
  </svg>
</template>

<style scoped>
.lineage-svg {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  overflow: visible;
  pointer-events: none;
}

.lineage-path {
  fill: none;
  stroke: var(--accent);
  stroke-width: 1.5;
  stroke-opacity: 0.4;
}
</style>
