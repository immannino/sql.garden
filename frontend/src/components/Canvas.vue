<script setup lang="ts">
import { NARROW } from '../lib/narrow'
import { useCanvasTouch } from '../composables/useCanvasTouch'
import { ref, shallowRef, computed, watchEffect, onMounted, onUnmounted, nextTick } from 'vue'
import { useContextMenu } from '../composables/useContextMenu'
import TableCard from './TableCard.vue'
import QueryCard from './QueryCard.vue'
import ChartCard from './ChartCard.vue'
import MarkdownCard from './MarkdownCard.vue'
import SectionCard from './SectionCard.vue'
import DataCard from './DataCard.vue'
import IngestCard from './IngestCard.vue'
import ExerciseCard from './ExerciseCard.vue'
import TestCard from './TestCard.vue'
import CanvasLineage from './canvas/CanvasLineage.vue'
import CanvasHud from './canvas/CanvasHud.vue'
import CanvasGrid from './canvas/CanvasGrid.vue'
import { useChartPanel } from '../composables/useChartPanel'
import NodePlaceholder from './canvas/NodePlaceholder.vue'
import type { CanvasView, DragOffset } from './canvas/types'
import { useSchemaStore } from '../stores/schema'
import type { CanvasNode, SectionNode, DataNode, IngestNode, ExerciseNode, TestNode } from '../stores/schema'
import { useSelection } from '../composables/useSelection'
import { useCanvasPins } from '../composables/useCanvasPins'
import { usePendingFullscreen } from '../composables/usePendingFullscreen'
import { getNodeCanvasBounds, rectsIntersect, inflate, hasActiveTimer, type Rect } from '../lib/canvasGeometry'
import { useAutoSize } from '../composables/useAutoSize'
import { descendants, sectionMembership, growSections } from '../lib/sectionGrow'
import { hiddenIds } from '../lib/presentation'
import { createFrameScheduler } from '../lib/frameScheduler'

const emit = defineEmits<{ mosaicContents: [id: string]; fitContents: [id: string]; delete: [ids: string[]] }>()

const schemaStore = useSchemaStore()
const autoSize = useAutoSize()
const { selectedIds, selectNode, clearSelection } = useSelection()
const { openCanvasMenu } = useContextMenu()
const { previewChartId } = useChartPanel()
const { pinned } = useCanvasPins()
const { pendingFullscreenId } = usePendingFullscreen()

/** Below this zoom, unpinned cards render as lightweight placeholders. */
const LOD_ZOOM = 0.35
/** Off-screen margin (fraction of the viewport per side) kept mounted. */
const CULL_MARGIN = 0.5

const pan = ref({ x: 100, y: 60 })
const zoom = ref(1)
const isPanning = ref(false)
const panStart = ref({ x: 0, y: 0 })
const spaceDown = ref(false)

const viewportRef = ref<HTMLElement | null>(null)
const layerRef = ref<HTMLElement | null>(null)

// ── Node lookup ───────────────────────────────────────────────────────────────
// Depends only on array membership, so position changes don't invalidate it.
const nodeMap = computed(() => {
  const m = new Map<string, CanvasNode>()
  for (const n of schemaStore.nodes) m.set(n.id, n)
  return m
})

// ── Drag (multi-node) ─────────────────────────────────────────────────────────
// While dragging, the store is untouched: the dragged cards' slots get a CSS
// translate() and `dragOffset` feeds the lineage layer. Positions are written
// to the store once, on mouse-up (one reactive update, one autosave trigger).
interface DragState {
  startMouse: { x: number; y: number }
  startPositions: Map<string, { x: number; y: number }>
  ids: Set<string>
  slots: HTMLElement[]
  dx: number
  dy: number
}
let drag: DragState | null = null
const dragOffset = shallowRef<DragOffset | null>(null)

// ── Resize ────────────────────────────────────────────────────────────────────
interface ResizeState {
  id: string
  startMouse: { x: number; y: number }
  startSize: { w: number; h: number }
  direction: 'e' | 's' | 'se'
}
const resize = ref<ResizeState | null>(null)
const resizeDir = computed(() => resize.value?.direction ?? null)

// ── Marquee ───────────────────────────────────────────────────────────────────
interface MarqueeState {
  startX: number; startY: number
  currentX: number; currentY: number
  additive: boolean
  base: ReadonlySet<string> // selected when the drag began
}
const marquee = ref<MarqueeState | null>(null)

const marqueeRect = computed<Rect | null>(() => {
  if (!marquee.value) return null
  const { startX, startY, currentX, currentY } = marquee.value
  return {
    x: Math.min(startX, currentX),
    y: Math.min(startY, currentY),
    w: Math.abs(currentX - startX),
    h: Math.abs(currentY - startY),
  }
})

// Shared with child components; see CanvasView for why it's a plain object.
const view: CanvasView = { pan, zoom, marquee: marqueeRect, dragOffset }

function nodeViewportBounds(node: CanvasNode): Rect {
  const b = getNodeCanvasBounds(node)
  return { x: b.x * zoom.value + pan.value.x, y: b.y * zoom.value + pan.value.y, w: b.w * zoom.value, h: b.h * zoom.value }
}

function sameSet(a: ReadonlySet<string> | null, b: ReadonlySet<string> | null): boolean {
  if (a === b) return true
  if (!a || !b || a.size !== b.size) return false
  for (const v of a) if (!b.has(v)) return false
  return true
}

function updateMarqueeSelection() {
  const r = marqueeRect.value
  if (!r || (r.w < 2 && r.h < 2)) return
  // From what was selected when the drag began, so shrinking the box lets go.
  const next = marquee.value!.additive ? new Set(marquee.value!.base) : new Set<string>()
  for (const node of schemaStore.nodes) {
    if (!hidden.value.has(node.id) && rectsIntersect(r, nodeViewportBounds(node))) next.add(node.id)
  }
  // Only publish when membership changes: every assignment re-renders cards.
  if (!sameSet(selectedIds.value, next)) selectedIds.value = next
}

// ── Viewport ──────────────────────────────────────────────────────────────────
// Applied imperatively so pan/zoom never re-render the canvas template.
watchEffect(() => {
  const el = layerRef.value
  if (!el) return
  el.style.transform = `translate(${pan.value.x}px, ${pan.value.y}px) scale(${zoom.value})`
  markInteracting()
})

// While the viewport is moving, promote the layer to its own compositor layer
// so pan/zoom frames are composited rather than repainted. Dropped shortly
// after the gesture ends so text re-rasterizes crisply at the final zoom.
const SETTLE_MS = 150
let settleTimer: ReturnType<typeof setTimeout> | null = null
function markInteracting() {
  const el = layerRef.value
  if (!el) return
  if (!settleTimer) el.style.willChange = 'transform'
  else clearTimeout(settleTimer)
  settleTimer = setTimeout(() => {
    settleTimer = null
    if (layerRef.value) layerRef.value.style.willChange = ''
  }, SETTLE_MS)
}

// Cached viewport client rect. Reading getBoundingClientRect() on every
// wheel/mousemove forces a style recalc right after we've written a transform.
let vpRect: { left: number; top: number; width: number; height: number } | null = null
function viewportRect() {
  if (!vpRect && viewportRef.value) {
    const r = viewportRef.value.getBoundingClientRect()
    vpRect = { left: r.left, top: r.top, width: r.width, height: r.height }
  }
  return vpRect ?? { left: 0, top: 0, width: 0, height: 0 }
}
function invalidateViewportRect() { vpRect = null }

function applyZoomAt(factor: number, cx: number, cy: number) {
  const newZoom = Math.min(4, Math.max(0.08, zoom.value * factor))
  pan.value = {
    x: cx - (cx - pan.value.x) * (newZoom / zoom.value),
    y: cy - (cy - pan.value.y) * (newZoom / zoom.value),
  }
  zoom.value = newZoom
}

// Wheel bursts (trackpads can outpace the display) are folded into one zoom
// step per frame, anchored at the latest cursor position.
const wheelAcc = { factor: 1, cx: 0, cy: 0 }
const wheelFrame = createFrameScheduler(() => {
  const { factor, cx, cy } = wheelAcc
  wheelAcc.factor = 1
  applyZoomAt(factor, cx, cy)
})

function onWheel(e: WheelEvent) {
  e.preventDefault()
  const delta = e.ctrlKey ? e.deltaY * 0.01 : e.deltaY * 0.001
  const rect = viewportRect()
  wheelAcc.factor *= Math.exp(-delta)
  wheelAcc.cx = e.clientX - rect.left
  wheelAcc.cy = e.clientY - rect.top
  wheelFrame.schedule()
}

useCanvasTouch(viewportRef, {
  panBy: (dx, dy) => { pan.value = { x: pan.value.x + dx, y: pan.value.y + dy } },
  zoomAt: (factor, cx, cy) => {
    invalidateViewportRect()
    const rect = viewportRect()
    applyZoomAt(factor, cx - rect.left, cy - rect.top)
  },
})

function zoomIn() {
  const rect = viewportRef.value ? viewportRect() : null
  applyZoomAt(1.25, rect ? rect.width / 2 : 600, rect ? rect.height / 2 : 400)
}

function zoomOut() {
  const rect = viewportRef.value ? viewportRect() : null
  applyZoomAt(0.8, rect ? rect.width / 2 : 600, rect ? rect.height / 2 : 400)
}

// ── Viewport culling & level of detail ───────────────────────────────────────
/** null until first measured in onMounted (before the first paint). */
const viewportSize = ref<{ w: number; h: number } | null>(null)
function measureViewport() {
  invalidateViewportRect()
  const el = viewportRef.value
  if (!el) return
  const w = el.clientWidth, h = el.clientHeight
  const cur = viewportSize.value
  if (!cur || w !== cur.w || h !== cur.h) viewportSize.value = { w, h }
}

/**
 * Ids within the viewport (+ margin).
 *   'unmeasured' → first frame, mount no cards (avoids mounting every card on
 *                  load only to cull them a tick later)
 *   null         → size is 0 / unknown (hidden, test env): render everything
 */
const visibleIds = shallowRef<ReadonlySet<string> | null | 'unmeasured'>('unmeasured')
/** True during drag/resize: the mounted set is held stable for the gesture. */
const visibilityFrozen = ref(false)

// Geometry only — pan/zoom don't invalidate it, so panning just does rect tests.
const nodeBounds = computed(() => schemaStore.nodes.map(n => ({ id: n.id, b: getNodeCanvasBounds(n) })))

function computeVisible(): Set<string> | null | 'unmeasured' {
  const size = viewportSize.value
  if (!size) return 'unmeasured'
  if (!size.w || !size.h) return null
  const z = zoom.value, p = pan.value
  const area = inflate({ x: -p.x / z, y: -p.y / z, w: size.w / z, h: size.h / z }, CULL_MARGIN)
  const s = new Set<string>()
  for (const { id, b } of nodeBounds.value) if (rectsIntersect(area, b)) s.add(id)
  return s
}

function sameVisible(a: ReadonlySet<string> | null | 'unmeasured', b: ReadonlySet<string> | null | 'unmeasured'): boolean {
  if (a === 'unmeasured' || b === 'unmeasured') return a === b
  return sameSet(a, b)
}

// Re-runs on pan/zoom/resize/node geometry, but only publishes (and so only
// re-renders the canvas) when the mounted set actually changes.
// While frozen this tracks only the flag, so node geometry changes during a
// gesture cost nothing here; unfreezing re-runs it.
watchEffect(() => {
  if (visibilityFrozen.value) return
  const next = computeVisible()
  if (!sameVisible(visibleIds.value, next)) visibleIds.value = next
})

/** Node that currently holds keyboard focus (being edited) — never unmount it. */
const focusedId = ref<string | null>(null)
function syncFocus() {
  const el = document.activeElement as HTMLElement | null
  const slot = el?.closest?.('[data-node-id]') as HTMLElement | null
  const id = slot?.dataset.nodeId ?? null
  if (id !== focusedId.value) focusedId.value = id
}
function onFocusOut() { setTimeout(syncFocus, 0) }

function isPinned(node: CanvasNode): boolean {
  return pinned.has(node.id)
    || node.id === focusedId.value
    || node.id === pendingFullscreenId.value
    || hasActiveTimer(node)
}

const lowDetail = computed(() => zoom.value < LOD_ZOOM)

function isMounted(node: CanvasNode): boolean {
  const vis = visibleIds.value
  if (vis === null) return true
  if (vis !== 'unmeasured' && vis.has(node.id)) return true
  return isPinned(node)
}

/** What's hidden from the canvas. It still takes up its space. */
const hidden = computed(() => hiddenIds(schemaStore.nodes, 'canvas'))
// A hidden card with a timer stays mounted, out of sight, so it keeps running.
const isShown = (node: CanvasNode) => (hidden.value.has(node.id) ? hasActiveTimer(node) : isMounted(node))

// Biggest first, so a section inside another is drawn over it.
const renderedSections = computed(() => (schemaStore.nodes.filter(n => n.kind === 'section' && isShown(n)) as SectionNode[])
  .sort((a, b) => b.w * b.h - a.w * a.h))
const renderedNodes = computed(() => schemaStore.nodes.filter(n => n.kind !== 'section' && isShown(n)))

function usePlaceholder(node: CanvasNode): boolean {
  return lowDetail.value && !isPinned(node)
}

// ── Native text selection ────────────────────────────────────────────────────
// Dragging a card (or shift-clicking one) would otherwise start or extend a
// native text selection that follows the cursor across every card's
// selectable text. Selection inside editable elements is left alone.
const EDITABLE = 'input, textarea, select, [contenteditable=""], [contenteditable="true"], .cm-editor'
function isEditable(target: EventTarget | null): boolean {
  return !!(target as Element | null)?.closest?.(EDITABLE)
}

function inGesture(): boolean {
  return isPanning.value || !!drag || !!resize.value || !!marquee.value
}

function setGesturing(on: boolean) {
  viewportRef.value?.classList.toggle('gesturing', on)
  if (on) {
    const sel = window.getSelection()
    if (sel && sel.rangeCount && !isEditable(sel.anchorNode?.parentElement ?? null)) sel.removeAllRanges()
  }
}

function onSelectStart(e: Event) {
  if (inGesture() && !isEditable(e.target)) e.preventDefault()
}

// Capture phase, before cards see the event: shift-click is "extend
// selection" to the browser. Cards still get the event and start their drag.
function onMouseDownCapture(e: MouseEvent) {
  if (e.shiftKey && e.button === 0 && !isEditable(e.target)) e.preventDefault()
}

let panBySpace = false

// ── Pointer handlers ─────────────────────────────────────────────────────────
function onMouseDown(e: MouseEvent) {
  if (e.button !== 0 && e.button !== 1) return
  const target = e.target as HTMLElement
  if (target.closest('.node-slot')) return
  e.preventDefault()

  // Middle-click or Space+left-click → pan
  if (e.button === 1 || (e.button === 0 && spaceDown.value)) {
    isPanning.value = true
    panBySpace = e.button === 0
    panStart.value = { x: e.clientX - pan.value.x, y: e.clientY - pan.value.y }
    setGesturing(true)
    return
  }

  // Left click on empty canvas → marquee select (viewport-relative coords)
  if (!e.shiftKey) clearSelection()
  invalidateViewportRect()
  const rect = viewportRect()
  const vx = e.clientX - rect.left
  const vy = e.clientY - rect.top
  marquee.value = { startX: vx, startY: vy, currentX: vx, currentY: vy, additive: e.shiftKey, base: new Set(selectedIds.value) }
  setGesturing(true)
}

// Double-click on a resize handle = "Fit to content" (spreadsheet-style).
let lastResizeDown: { id: string; t: number; x: number; y: number } | null = null
const DOUBLE_CLICK_MS = 350

let resizeMembership: Map<string, string[]> | null = null
let resizeSnapshotted = false // one undo step per resize, taken once it changes something

function onCardResizeStart(payload: { id: string; mouseX: number; mouseY: number; startW: number; startH: number; direction: 'e' | 's' | 'se' }) {
  const now = performance.now()
  const prev = lastResizeDown
  lastResizeDown = { id: payload.id, t: now, x: payload.mouseX, y: payload.mouseY }
  if (prev && prev.id === payload.id && now - prev.t < DOUBLE_CLICK_MS &&
      Math.abs(prev.x - payload.mouseX) < 4 && Math.abs(prev.y - payload.mouseY) < 4) {
    lastResizeDown = null
    if (autoSize.fitToContent(payload.id)) return
  }
  resizeSnapshotted = false
  visibilityFrozen.value = true
  setGesturing(true)
  // Which section holds what, before the resize: on release, sections grow to keep their members inside.
  const resized = schemaStore.nodes.find((n) => n.id === payload.id)
  resizeMembership = resized && resized.kind !== 'section' ? sectionMembership(schemaStore.nodes) : null
  resize.value = {
    id: payload.id,
    startMouse: { x: payload.mouseX, y: payload.mouseY },
    startSize: { w: payload.startW, h: payload.startH },
    direction: payload.direction,
  }
}

function onCardDragStart(payload: { id: string; mouseX: number; mouseY: number; shiftKey: boolean }) {
  const { id, mouseX, mouseY, shiftKey } = payload

  if (shiftKey) {
    selectNode(id, true)
    if (!selectedIds.value.has(id)) return // was removed (toggle-off), don't drag
  } else if (!selectedIds.value.has(id)) {
    selectNode(id, false)
  }

  const map = nodeMap.value
  const startPositions = new Map<string, { x: number; y: number }>()
  for (const selId of selectedIds.value) {
    const node = map.get(selId)
    if (node) startPositions.set(selId, { x: node.x, y: node.y })
  }

  // A dragged section takes what's in it, sections and all.
  const membership = sectionMembership(schemaStore.nodes)
  for (const selId of selectedIds.value) {
    for (const id of descendants(membership, selId)) {
      const node = map.get(id)
      if (node && !startPositions.has(id)) startPositions.set(id, { x: node.x, y: node.y })
    }
  }

  const ids = new Set(startPositions.keys())
  const slots: HTMLElement[] = []
  for (const el of Array.from(layerRef.value?.children ?? []) as HTMLElement[]) {
    const nid = el.dataset?.nodeId
    if (nid && ids.has(nid)) { el.classList.add('dragging'); slots.push(el) }
  }
  // Keep the mounted set stable for the duration of the drag so the slots we
  // move are exactly the ones on screen.
  visibilityFrozen.value = true
  drag = { startMouse: { x: mouseX, y: mouseY }, startPositions, ids, slots, dx: 0, dy: 0 }
  setGesturing(true)
}

// Pointer moves are coalesced to one update per frame; mouse-up flushes.
const lastPointer = { x: 0, y: 0 }
const pointerFrame = createFrameScheduler(() => processPointer(lastPointer))

function onMouseMove(e: MouseEvent) {
  if (!isPanning.value && !drag && !resize.value && !marquee.value) return
  lastPointer.x = e.clientX
  lastPointer.y = e.clientY
  pointerFrame.schedule()
}

function processPointer(e: { x: number; y: number }) {
  if (isPanning.value) {
    pan.value = { x: e.x - panStart.value.x, y: e.y - panStart.value.y }
  } else if (drag) {
    const dx = (e.x - drag.startMouse.x) / zoom.value
    const dy = (e.y - drag.startMouse.y) / zoom.value
    drag.dx = dx
    drag.dy = dy
    const t = `translate(${dx}px, ${dy}px)`
    for (const el of drag.slots) el.style.transform = t
    dragOffset.value = { ids: drag.ids, dx, dy }
  } else if (resize.value) {
    const { id, startMouse, startSize, direction } = resize.value
    lastResizeDown = null // an actual drag-resize is never half of a double-click
    const dx = (e.x - startMouse.x) / zoom.value
    const dy = (e.y - startMouse.y) / zoom.value
    const newW = direction !== 's' ? Math.max(160, startSize.w + dx) : startSize.w
    const newH = direction !== 'e' ? Math.max(60,  startSize.h + dy) : startSize.h
    if (!resizeSnapshotted && (newW !== startSize.w || newH !== startSize.h)) {
      schemaStore.snapshot()
      resizeSnapshotted = true
    }
    if (resizeSnapshotted) schemaStore.updateNodeSize(id, newW, newH)
  } else if (marquee.value) {
    const rect = viewportRect()
    marquee.value.currentX = e.x - rect.left
    marquee.value.currentY = e.y - rect.top
    updateMarqueeSelection()
  }
}

function endDrag() {
  const d = drag
  if (!d) return
  drag = null
  if (d.dx !== 0 || d.dy !== 0) {
    const positions = new Map<string, { x: number; y: number }>()
    for (const [selId, start] of d.startPositions) positions.set(selId, { x: start.x + d.dx, y: start.y + d.dy })
    schemaStore.snapshot() // a click that moved nothing isn't an edit
    schemaStore.updatePositions(positions)
  }
  dragOffset.value = null
  visibilityFrozen.value = false
  // Clear the transforms only once Vue has patched the new left/top, so the
  // cards don't flash back to their old position for a frame.
  nextTick(() => {
    for (const el of d.slots) { el.style.transform = ''; el.classList.remove('dragging') }
  })
}

function onMouseUp() {
  pointerFrame.flush()
  isPanning.value = false
  panBySpace = false
  endDrag()
  if (resize.value) {
    visibilityFrozen.value = false
    if (resizeMembership?.size) {
      const { sizes, positions } = growSections(schemaStore.nodes, resizeMembership)
      if (positions.size) schemaStore.updatePositions(positions)
      for (const [id, { w, h }] of sizes) schemaStore.updateNodeSize(id, w, h)
    }
    resizeMembership = null
  }
  resize.value = null
  marquee.value = null
  setGesturing(false)
}

function onKeyDown(e: KeyboardEvent) {
  // The chart preview window is open over the canvas: leave its keys alone.
  if (previewChartId.value) return
  const tag = (document.activeElement as HTMLElement)?.tagName
  const inInput = tag === 'INPUT' || tag === 'TEXTAREA' || (document.activeElement as HTMLElement)?.isContentEditable

  if (e.key === 'Escape') clearSelection()

  if ((e.key === 'Delete' || e.key === 'Backspace') && !inInput && selectedIds.value.size > 0) {
    e.preventDefault()
    emit('delete', [...selectedIds.value])
  }

  if (e.key === ' ' && !e.repeat) {
    // Space presses a button reached with the keyboard.
    if (inInput || document.activeElement?.matches('button:focus-visible, a:focus-visible, select:focus-visible')) return
    e.preventDefault()
    spaceDown.value = true
  }
}

function onKeyUp(e: KeyboardEvent) {
  if (e.key === ' ') {
    spaceDown.value = false
    if (isPanning.value && panBySpace) {
      isPanning.value = false
      panBySpace = false
      setGesturing(false)
    }
  }
}

// Space let go in another window never arrives.
function releaseSpace() {
  spaceDown.value = false
  if (isPanning.value && panBySpace) {
    isPanning.value = false
    panBySpace = false
    setGesturing(false)
  }
}

function fitView() {
  if (!schemaStore.nodes.length || !viewportRef.value) return
  const padding = NARROW ? 16 : 80
  const vw = viewportRef.value.clientWidth
  const vh = viewportRef.value.clientHeight
  if (vw <= 0 || vh <= 0) return
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity
  const shown = schemaStore.nodes.filter((n) => !hidden.value.has(n.id))
  if (!shown.length) return
  for (const n of shown) {
    const b = getNodeCanvasBounds(n)
    if (b.x < minX) minX = b.x
    if (b.y < minY) minY = b.y
    if (b.x + b.w > maxX) maxX = b.x + b.w
    if (b.y + b.h > maxY) maxY = b.y + b.h
  }
  const contentW = Math.max(1, maxX - minX)
  const contentH = Math.max(1, maxY - minY)
  const z = Math.min(4, Math.max(0.08, Math.min((vw - padding * 2) / contentW, (vh - padding * 2) / contentH)))
  zoom.value = z
  pan.value = {
    x: (vw - contentW * z) / 2 - minX * z,
    y: (vh - contentH * z) / 2 - minY * z,
  }
}

function getCenter(): { x: number; y: number } {
  if (!viewportRef.value) return { x: 200, y: 200 }
  const vw = viewportRef.value.clientWidth
  const vh = viewportRef.value.clientHeight
  return {
    x: (vw / 2 - pan.value.x) / zoom.value,
    y: (vh / 2 - pan.value.y) / zoom.value,
  }
}

function focusNode(id: string) {
  const node = nodeMap.value.get(id)
  if (!node || !viewportRef.value) return
  const b = getNodeCanvasBounds(node)
  const vw = viewportRef.value.clientWidth
  const vh = viewportRef.value.clientHeight
  pan.value = {
    x: vw / 2 - (b.x + b.w / 2) * zoom.value,
    y: vh / 2 - (b.y + b.h / 2) * zoom.value,
  }
}

function resetZoom() { zoom.value = 1 }


function getViewportRect(): { x: number; y: number; w: number; h: number } {
  if (!viewportRef.value) return { x: 0, y: 0, w: 1600, h: 900 }
  const vw = viewportRef.value.clientWidth
  const vh = viewportRef.value.clientHeight
  return {
    x: -pan.value.x / zoom.value,
    y: -pan.value.y / zoom.value,
    w: vw / zoom.value,
    h: vh / zoom.value,
  }
}

function getViewport(): { x: number; y: number; zoom: number } {
  return { x: pan.value.x, y: pan.value.y, zoom: zoom.value }
}

function setViewport(x: number, y: number, z: number) {
  pan.value = { x, y }
  zoom.value = z
}

defineExpose({ fitView, resetZoom, zoomIn, zoomOut, getCenter, getViewportRect, getNodeCanvasBounds, focusNode, zoom, pan, getViewport, setViewport })

let resizeObserver: ResizeObserver | null = null

onMounted(() => {
  window.addEventListener('mousemove', onMouseMove)
  window.addEventListener('mouseup', onMouseUp)
  window.addEventListener('keydown', onKeyDown)
  window.addEventListener('keyup', onKeyUp)
  window.addEventListener('blur', releaseSpace)
  window.addEventListener('resize', measureViewport)
  viewportRef.value?.addEventListener('mouseenter', invalidateViewportRect)
  viewportRef.value?.addEventListener('mousedown', onMouseDownCapture, { capture: true })
  document.addEventListener('selectstart', onSelectStart)
  document.addEventListener('focusin', syncFocus)
  document.addEventListener('focusout', onFocusOut)
  if (typeof ResizeObserver !== 'undefined' && viewportRef.value) {
    resizeObserver = new ResizeObserver(measureViewport)
    resizeObserver.observe(viewportRef.value)
  }
  measureViewport()
})

onUnmounted(() => {
  window.removeEventListener('mousemove', onMouseMove)
  window.removeEventListener('mouseup', onMouseUp)
  window.removeEventListener('keydown', onKeyDown)
  window.removeEventListener('keyup', onKeyUp)
  window.removeEventListener('blur', releaseSpace)
  window.removeEventListener('resize', measureViewport)
  document.removeEventListener('focusin', syncFocus)
  document.removeEventListener('focusout', onFocusOut)
  document.removeEventListener('selectstart', onSelectStart)
  resizeObserver?.disconnect()
  pointerFrame.cancel()
  wheelFrame.cancel()
  if (settleTimer) clearTimeout(settleTimer)
})
</script>

<template>
  <div
    ref="viewportRef"
    class="canvas-viewport"
    :class="{ panning: isPanning, 'space-ready': spaceDown && !isPanning, 'resize-e': resizeDir === 'e', 'resize-s': resizeDir === 's', 'resize-se': resizeDir === 'se' }"
    @wheel.prevent="onWheel"
    @mousedown="onMouseDown"
    @contextmenu.prevent="openCanvasMenu($event.clientX, $event.clientY)"
  >
    <CanvasGrid :view="view" />

    <div ref="layerRef" class="canvas-layer">
      <!-- Lineage arrows — rendered below all node cards -->
      <CanvasLineage :view="view" />
      <!-- Sections render first (behind all other nodes) -->
      <div v-for="node in renderedSections" :key="node.id" class="node-slot" :data-node-id="node.id">
        <SectionCard
          :node="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
          @mosaic-contents="emit('mosaicContents', $event)"
          @fit-contents="emit('fitContents', $event)"
        />
      </div>
      <!-- Other nodes -->
      <div v-for="node in renderedNodes" :key="node.id" class="node-slot" :class="{ concealed: hidden.has(node.id) }" :data-node-id="node.id">
        <NodePlaceholder
          v-if="usePlaceholder(node)"
          :node="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
        />
        <TableCard
          v-else-if="node.kind === 'table'"
          :table="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <QueryCard
          v-else-if="node.kind === 'query'"
          :node="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <ChartCard
          v-else-if="node.kind === 'chart'"
          :node="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <MarkdownCard
          v-else-if="node.kind === 'markdown'"
          :node="node"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <DataCard
          v-else-if="node.kind === 'data'"
          :node="(node as DataNode)"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <IngestCard
          v-else-if="node.kind === 'ingest'"
          :node="(node as IngestNode)"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <ExerciseCard
          v-else-if="node.kind === 'exercise'"
          :node="(node as ExerciseNode)"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
        <TestCard
          v-else-if="node.kind === 'test'"
          :node="(node as TestNode)"
          :selected="selectedIds.has(node.id)"
          @drag-start="onCardDragStart"
          @resize-start="onCardResizeStart"
        />
      </div>
    </div>

    <CanvasHud :view="view" />
  </div>
</template>

<style scoped>
.node-slot.concealed { visibility: hidden; pointer-events: none; }
.canvas-viewport {
  position: relative;
  flex: 1;
  overflow: hidden;
  cursor: default;
  /* Fingers are handled by useCanvasTouch; scrolling inside cards is still native. */
  touch-action: none;
  -webkit-touch-callout: none;
  /* Canvas chrome isn't text. Cards opt specific regions back in with
     user-select: text; editable elements stay selectable regardless. The
     -webkit- form is what WKWebView honours (dev CSS isn't prefixed). */
  -webkit-user-select: none;
  user-select: none;
}

/* While dragging / resizing / marquee-selecting / panning, nothing in the
   canvas may be selected. */
.canvas-viewport.gesturing,
.canvas-viewport.gesturing :deep(*) {
  -webkit-user-select: none !important;
  user-select: none !important;
}

.canvas-viewport.space-ready { cursor: grab; }
.canvas-viewport.panning    { cursor: grabbing; }
.canvas-viewport.resize-e   { cursor: ew-resize; }
.canvas-viewport.resize-s   { cursor: ns-resize; }
.canvas-viewport.resize-se  { cursor: se-resize; }


.canvas-layer {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  overflow: visible;
  transform-origin: 0 0;
}

/* Zero-size, unpositioned-offset wrapper owned by the canvas: cards keep their
   own absolute left/top (relative to this box at 0,0). During a drag the slot
   gets a translate() so the card moves without touching the store. No
   z-index, so at rest it creates no stacking context and DOM order still
   decides front-to-back. */
.node-slot {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  overflow: visible;
}

/* Compositor layer only while being dragged (see endDrag). */
.node-slot.dragging { will-change: transform; }




</style>
