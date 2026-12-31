<script setup lang="ts">
// The blocks of one level of the outline: the whole document, or what's in a
// section. Each can be dragged by its handle, with room to insert between.
import { computed, inject, nextTick, ref } from 'vue'
import { dropLine } from '../../lib/dropLine'
import { COLUMNS, MAX_IN_ROW, rowsOf, sideOf } from '../../lib/tileRows'
import DocumentNoteBlock from './DocumentNoteBlock.vue'
import DocumentQueryBlock from './DocumentQueryBlock.vue'
import DocumentChartBlock from './DocumentChartBlock.vue'
import DocumentTestBlock from './DocumentTestBlock.vue'
import DocumentInsert from './DocumentInsert.vue'
import PracticePage from '../practice/PracticePage.vue'
import { orderedExercises } from '../../lib/exerciseOrder'
import { documentContext } from './context'
import { useSelection } from '../../composables/useSelection'
import type { OutlineItem } from '../../lib/report'
import type { OutlineTarget } from '../../lib/outline'
import { useSchemaStore, type CanvasNode, type SectionNode } from '../../stores/schema'

const props = defineProps<{
  items: OutlineItem[]
  /** The section these are in; none for the top level. */
  section?: SectionNode
  /** Inside what's being dragged, so nothing can be dropped here. */
  frozen?: boolean
}>()

const ctx = inject(documentContext)!
const { highlightedId, skippedWriteIds, dragId, dropAt, dropSide, view, draftWidths, editing, column } = ctx
const schemaStore = useSchemaStore()
const { selectedIds, selectNode } = useSelection()

/** Working in a block selects it, so Layers shows where you are. */
function pick(id: string, e: MouseEvent | FocusEvent) {
  const adding = e instanceof MouseEvent && (e.metaKey || e.ctrlKey || e.shiftKey)
  if (adding) selectNode(id, true)
  else if (!selectedIds.value.has(id)) selectNode(id, false)
}

/** Items by row: only a named view puts blocks side by side. */
const rows = computed(() => {
  const beside = new Set(view.value?.beside)
  return rowsOf(
    props.items.map((item, i) => ({ item, i })),
    ({ item }) => beside.has(item.node.id),
    ({ item }) => (item.node.kind === 'section' ? null : ''),
  )
})
type Row = (typeof rows.value)[number]
const spanOf = (row: Row, id: string) =>
  draftWidths.value[id] ?? view.value?.widths?.[id] ?? Math.floor(COLUMNS / row.length)
const idsOf = (row: Row) => row.map((c) => c.item.node.id)
const spansOf = (row: Row) => idsOf(row).map((id) => spanOf(row, id))
const columnsOf = (row: Row) => spansOf(row).reduce((a, b) => a + b, 0)

/** The spot before item `i`, or after the last one. */
function spot(i: number): OutlineTarget {
  const next = props.items[i]
  if (next) return { id: next.node.id, place: 'before' }
  const last = props.items[props.items.length - 1]
  if (!props.section) return { id: null, place: 'after' }
  return last ? { id: last.node.id, place: 'after' } : { id: props.section.id, place: 'into' }
}

function onHandleDragStart(e: DragEvent, id: string) {
  dragId.value = id
  dropAt.value = null
  const transfer = e.dataTransfer
  if (!transfer) return
  transfer.effectAllowed = 'move'
  // Not text/plain, so an editor under the pointer doesn't take it as text.
  transfer.setData('application/x-sqlgarden-node', id)
  const block = (e.target as HTMLElement).closest('.doc-item')
  if (block) transfer.setDragImage(block, 12, 12)
}

/** Over a block: before or after it. Over a section's title: before or into it. */
function onDragOver(e: DragEvent, i: number) {
  if (props.frozen || dragId.value === null) return
  e.preventDefault()
  e.stopPropagation()
  const { node, children } = props.items[i]
  dropSide.value = null
  if (node.id === dragId.value) { dropAt.value = null; return }
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  // Among its own section's cards in a named view, a card can go to any side.
  if (view.value && column.value && node.kind !== 'section'
    && props.items.some((other) => other.node.id === dragId.value && other.node.kind !== 'section')) {
    const side = sideOf(rect, e.clientX, e.clientY)
    const row = rows.value.find((r) => r.some((c) => c.item.node.id === node.id))!
    const full = (side === 'left' || side === 'right') && row.length >= MAX_IN_ROW && !idsOf(row).includes(dragId.value)
    dropAt.value = null
    dropSide.value = full ? null : { id: node.id, side, line: dropLine(el, side, column.value, side === 'left' || side === 'right' ? 28 : 16) }
    return
  }
  if (e.clientY < rect.top + rect.height / 2) dropAt.value = spot(i)
  else if (node.kind !== 'section') dropAt.value = spot(i + 1)
  else dropAt.value = children.length ? { id: children[0].node.id, place: 'before' } : { id: node.id, place: 'into' }
}

// ── Section inline rename ─────────────────────────────────────────────────────
const renamingSectionId = ref<string | null>(null)
const sectionNameDraft = ref('')
const root = ref<HTMLElement | null>(null)

function startSectionRename(sec: CanvasNode) {
  renamingSectionId.value = sec.id
  sectionNameDraft.value = sec.name
  nextTick(() => {
    const input = root.value?.querySelector<HTMLInputElement>('.doc-section-rename')
    input?.focus()
    input?.select()
  })
}

function commitSectionRename(sec: CanvasNode) {
  if (renamingSectionId.value !== sec.id) return
  const next = sectionNameDraft.value.trim()
  renamingSectionId.value = null
  if (next && next !== sec.name) schemaStore.renameNode(sec.id, next)
}

// ── Table / data / misc summary helpers ───────────────────────────────────────
const expandedTables = ref<Set<string>>(new Set())
function toggleTable(id: string) {
  const next = new Set(expandedTables.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedTables.value = next
}

/** Its place in the canvas's lesson order, as Practice numbers it. */
function positionOf(id: string): string {
  const all = orderedExercises(schemaStore.nodes)
  return `${all.findIndex((n) => n.id === id) + 1} of ${all.length}`
}

function isOtherCard(n: CanvasNode): boolean {
  return n.kind === 'table' || n.kind === 'data' || n.kind === 'ingest'
}
</script>

<template>
  <div ref="root" class="doc-items">
    <template v-for="row in rows" :key="row[0].item.node.id">
      <DocumentInsert v-if="editing" :target="spot(row[0].i)" :disabled="frozen" />
      <div v-else class="doc-gap" />
      <div
        data-row
        :class="{ 'doc-row': row.length > 1 }"
        :style="row.length > 1 ? { gridTemplateColumns: `repeat(${columnsOf(row)}, minmax(0, 1fr))` } : undefined"
      >
    <template v-for="({ item: { node, children }, i }, at) in row" :key="node.id">

      <section v-if="node.kind === 'section'" class="doc-section" :class="{ dragging: dragId === node.id }">
        <div
          class="doc-item"
          :class="{ picked: selectedIds.has(node.id) }"
          @dragover="onDragOver($event, i)"
          @pointerdown="pick(node.id, $event)"
          @focusin="pick(node.id, $event)"
        >
          <span
            v-if="editing"
            class="doc-drag"
            draggable="true"
            title="Drag to move this section"
            @dragstart="onHandleDragStart($event, node.id)"
          >⠿</span>
          <header
            class="doc-section-header"
            :class="{ 'drop-into': dropAt?.place === 'into' && dropAt.id === node.id }"
            :data-doc-node-id="node.id"
          >
            <span class="doc-section-bar" :style="{ background: node.color }" />
            <input
              v-if="renamingSectionId === node.id"
              v-model="sectionNameDraft"
              class="doc-section-rename"
              aria-label="Section name"
              @keydown.enter.prevent="commitSectionRename(node)"
              @keydown.escape="renamingSectionId = null"
              @blur="commitSectionRename(node)"
            />
            <h2 v-else class="doc-section-title" title="Double-click to rename" @dblclick="startSectionRename(node)">
              {{ node.name }}
            </h2>
          </header>
        </div>
        <DocumentItems class="doc-nested" :items="children" :section="node" :frozen="frozen || dragId === node.id" />
      </section>

      <div
        v-else
        class="doc-item doc-block-wrap"
        :class="{ highlighted: highlightedId === node.id, dragging: dragId === node.id, picked: selectedIds.has(node.id) }"
        :style="row.length > 1 ? { gridColumn: `span ${spanOf(row, node.id)}` } : undefined"
        @dragover.capture="onDragOver($event, i)"
        @pointerdown.capture="pick(node.id, $event)"
        @focusin="pick(node.id, $event)"
      >
        <span
          v-if="editing"
          class="doc-drag"
          draggable="true"
          title="Drag to move this card"
          @dragstart="onHandleDragStart($event, node.id)"
        >⠿</span>
        <DocumentNoteBlock v-if="node.kind === 'markdown'" :node="node" />
        <DocumentQueryBlock
          v-else-if="node.kind === 'query'"
          :node="node"
          :skipped-write="skippedWriteIds.has(node.id)"
          @add-chart="ctx.addChart"
        />
        <DocumentChartBlock v-else-if="node.kind === 'chart'" :node="node" :skipped-write="skippedWriteIds.has(node.id)" />
        <DocumentTestBlock v-else-if="node.kind === 'test'" :node="node" :skipped-write="skippedWriteIds.has(node.id)" />
        <div v-else-if="node.kind === 'exercise'" class="doc-exercise" :data-doc-node-id="node.id">
          <PracticePage :node="node" :position="positionOf(node.id)" embedded @expand="ctx.practice(node.id)" />
        </div>
        <article v-else-if="isOtherCard(node)" class="doc-summary-card" :data-doc-node-id="node.id">
          <div class="doc-summary-head">
            <span class="doc-accent" :style="{ background: node.color }" />
            <span class="doc-kind-badge">{{ node.kind.toUpperCase() }}</span>
            <span class="doc-summary-name">{{ node.name }}</span>
            <span v-if="(node.kind === 'table' || node.kind === 'data') && node.rowCount != null" class="doc-summary-meta">
              {{ node.rowCount.toLocaleString() }} rows · {{ node.columns.length }} cols
            </span>
            <span v-else-if="node.kind === 'ingest'" class="doc-summary-meta">Not run automatically ({{ node.mode }})</span>
            <span class="doc-spacer" />
            <button
              v-if="node.kind === 'table' || node.kind === 'data'"
              type="button"
              class="doc-mini-btn"
              @click="toggleTable(node.id)"
            >
              {{ expandedTables.has(node.id) ? 'Hide columns' : 'Columns' }}
            </button>
          </div>
          <div v-if="(node.kind === 'table' || node.kind === 'data') && expandedTables.has(node.id)" class="doc-summary-cols">
            <span v-for="col in node.columns" :key="col.name" class="doc-col-chip">
              <strong>{{ col.name }}</strong> <em>{{ col.type }}</em>
            </span>
          </div>
        </article>
        <div
          v-if="editing && row.length > 1 && at < row.length - 1"
          class="row-resize"
          role="separator"
          aria-orientation="vertical"
          :aria-label="`Width of ${node.name}`"
          :aria-valuenow="spanOf(row, node.id)"
          tabindex="0"
          title="Drag to resize"
          @pointerdown="ctx.startResize($event, idsOf(row), spansOf(row), at, columnsOf(row))"
          @keydown.left.stop.prevent="ctx.nudgeResize(idsOf(row), spansOf(row), at, -1)"
          @keydown.right.stop.prevent="ctx.nudgeResize(idsOf(row), spansOf(row), at, 1)"
        />
      </div>
    </template>
      </div>
    </template>
    <DocumentInsert v-if="editing" :target="spot(items.length)" :disabled="frozen" />
  </div>
</template>

<style scoped>
.doc-exercise { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; }
.doc-gap { height: 18px; }
.doc-items { display: flex; flex-direction: column; container-type: inline-size; }
.doc-row { display: grid; gap: 28px; align-items: start; }
.doc-row > .doc-item { min-width: 0; }
.row-resize { position: absolute; top: 0; bottom: 0; right: -17px; width: 6px; border-radius: 3px; cursor: col-resize; touch-action: none; }
.row-resize:hover, .row-resize:focus-visible { background: var(--accent); opacity: 0.5; }
@container (max-width: 560px) {
  .doc-row { display: flex; flex-direction: column; gap: 0; }
  .row-resize { display: none; }
}
.doc-nested { margin-left: 20px; }

.doc-item { position: relative; }
.dragging { opacity: 0.45; }

.doc-drag {
  position: absolute;
  left: -18px;
  top: 8px;
  width: 16px;
  text-align: center;
  font-size: 13px;
  color: var(--text-muted);
  cursor: grab;
  user-select: none;
  opacity: 0;
}
/* Reaches back to the block, so the pointer can get from one to the other. */
.doc-drag::after { content: ''; position: absolute; top: 0; bottom: 0; left: 100%; width: 4px; }
.doc-item:hover > .doc-drag { opacity: 1; }

/* A block reads as part of the document until you reach for it. Run stays. */
.doc-item :deep(.doc-block-header .doc-btn:not(.primary)),
.doc-item :deep(.doc-note-bar .doc-btn) { opacity: 0; transition: opacity 0.12s; }
/* As specific as the rule above, so these win. */
.doc-item:hover :deep(.doc-block-header .doc-btn:not(.primary)),
.doc-item:focus-within :deep(.doc-block-header .doc-btn:not(.primary)),
.doc-item:hover :deep(.doc-note-bar .doc-btn),
.doc-item:focus-within :deep(.doc-note-bar .doc-btn) { opacity: 1; }
@media (hover: none) {
  .doc-item :deep(.doc-btn) { opacity: 1 !important; }
}

.doc-block-wrap {
  border-radius: 9px;
  transition: box-shadow 0.25s;
}
.doc-block-wrap.picked { box-shadow: 0 0 0 1px var(--accent); }
.doc-block-wrap.highlighted { box-shadow: 0 0 0 2px var(--accent); }
.doc-item.picked > .doc-section-header { background: rgb(99 102 241 / 0.08); }

.doc-section-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--border);
  margin-top: 8px;
}
.doc-section-header.drop-into { border-bottom: 2px solid var(--accent); }

.doc-section-bar { width: 4px; height: 18px; border-radius: 2px; flex-shrink: 0; }

.doc-section-title {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  color: var(--text-primary);
  cursor: text;
}
.doc-nested .doc-section-title { font-size: 15px; }

.doc-section-rename {
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--accent);
  border-radius: 4px;
  padding: 1px 6px;
  outline: none;
}

.doc-summary-card {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  overflow: hidden;
}
.doc-summary-head { display: flex; align-items: center; gap: 8px; padding: 8px 12px; }
.doc-accent { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
.doc-kind-badge {
  font-size: 9.5px;
  font-weight: 700;
  letter-spacing: 0.04em;
  padding: 1px 5px;
  border-radius: 3px;
  background: var(--surface-0);
  color: var(--text-muted);
  border: 1px solid var(--border);
}
.doc-summary-name { font-size: 12.5px; font-weight: 600; color: var(--text-primary); }
.doc-summary-meta { font-size: 11.5px; color: var(--text-muted); }
.doc-spacer { flex: 1; }

.doc-mini-btn {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-secondary);
  cursor: pointer;
}
.doc-mini-btn:hover { color: var(--text-primary); }

.doc-summary-cols {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 12px;
  border-top: 1px solid var(--border);
  background: var(--surface-0);
}
.doc-col-chip {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 4px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  color: var(--text-primary);
}
.doc-col-chip em { font-style: normal; color: var(--text-muted); }
</style>
