/**
 * Canvas performance harness (happy-dom). Numbers are *relative* — happy-dom
 * is not a browser, so use them to compare before/after on the same machine,
 * and use the stress fixture in the real app (Safari Web Inspector) for FPS.
 *
 * Measures, for N nodes:
 *   - cards mounted (target of viewport culling)
 *   - card renders per drag step (target of drag decoupling)
 *   - ms per drag / pan / zoom step, including the reactive flush and an
 *     autosave-equivalent deep watcher on the canvases (as usePersistence does)
 *
 * Writes perf/results/<label>.json. Label via PERF_LABEL env (default "current").
 */
import { it } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import { defineComponent, h, nextTick, watch, toRaw, type PropType } from 'vue'
import { writeFileSync, mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
import Canvas from '../src/components/Canvas.vue'
import { useSchemaStore, type CanvasNode } from '../src/stores/schema'
import { useSelection } from '../src/composables/useSelection'
import { stressNodes } from './stressNodes'

// Animation frames as microtasks: one event per step models 60 Hz input, and
// coalesced work (pointer, wheel) runs before the step's nextTick resolves.
let rafId = 0
const rafQueue = new Map<number, FrameRequestCallback>()
globalThis.requestAnimationFrame = (cb: FrameRequestCallback) => {
  const id = ++rafId
  rafQueue.set(id, cb)
  queueMicrotask(() => { const f = rafQueue.get(id); rafQueue.delete(id); f?.(performance.now()) })
  return id
}
globalThis.cancelAnimationFrame = (id: number) => { rafQueue.delete(id) }

vi.mock('../src/composables/useTableOps', () => ({ useTableOps: () => ({ dropTable: () => {} }) }))

let cardRenders = 0
const CARDS: Array<[string, string, 'node' | 'table']> = [
  ['TableCard', 'table-card', 'table'], ['QueryCard', 'query-card', 'node'], ['ChartCard', 'chart-card', 'node'],
  ['MarkdownCard', 'markdown-card', 'node'], ['SectionCard', 'section-card', 'node'], ['DataCard', 'data-card', 'node'],
  ['IngestCard', 'ingest-card', 'node'], ['ExerciseCard', 'exercise-card', 'node'], ['TestCard', 'test-card', 'node'],
]
const stubs = Object.fromEntries(CARDS.map(([name, cls, prop]) => [name, defineComponent({
  name,
  props: { [prop]: { type: Object as PropType<CanvasNode>, required: true }, selected: Boolean },
  emits: ['drag-start', 'resize-start', 'mosaic-contents', 'fit-contents'],
  setup(props: any, { emit }) {
    return () => {
      cardRenders++
      const n = props[prop] as CanvasNode
      // Real cards are ~50-200 elements; approximate with a small subtree.
      return h('div', {
        class: cls, 'data-id': n.id, style: { left: `${n.x}px`, top: `${n.y}px` },
        onMousedown: (e: MouseEvent) => emit('drag-start', { id: n.id, mouseX: e.clientX, mouseY: e.clientY, shiftKey: false }),
      }, Array.from({ length: 20 }, (_, i) => h('span', { class: 'c' }, String(i))))
    }
  },
})]))

function seedStore(store: ReturnType<typeof useSchemaStore>, count: number) {
  for (const n of stressNodes({ count }) as any[]) {
    if (n.kind === 'query') store.addQueryNode(n)
    else if (n.kind === 'chart') store.addChartNode(n)
    else if (n.kind === 'markdown') store.addMarkdownNode(n)
    else if (n.kind === 'table') store.addTable(n)
    else if (n.kind === 'section') store.addSection(n)
  }
}

async function timeSteps(steps: number, fn: (i: number) => void) {
  const t0 = performance.now()
  for (let i = 0; i < steps; i++) { fn(i); await nextTick() }
  return (performance.now() - t0) / steps
}

const results: Record<string, unknown> = { label: process.env.PERF_LABEL ?? 'current', date: new Date().toISOString(), sizes: {} }

for (const N of [100, 500, 1000]) {
  it(`canvas @ ${N} nodes`, async () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    seedStore(store, N)
    // AUTOSAVE=watch reproduces the old deep watcher (baseline runs);
    // default measures the dirty-check autosave now used by usePersistence.
    let watcherRuns = 0
    const legacyWatch = process.env.AUTOSAVE === 'watch'
    const stop = legacyWatch ? watch(() => store.canvases, () => { watcherRuns++ }, { deep: true }) : () => {}

    // Give the viewport a real size from its first measurement, as in the app.
    const proto = HTMLElement.prototype as any
    const cw = Object.getOwnPropertyDescriptor(proto, 'clientWidth')
    const ch = Object.getOwnPropertyDescriptor(proto, 'clientHeight')
    useSelection().clearSelection()
    Object.defineProperty(proto, 'clientWidth', { configurable: true, get() { return this.classList?.contains('canvas-viewport') ? 1440 : 0 } })
    Object.defineProperty(proto, 'clientHeight', { configurable: true, get() { return this.classList?.contains('canvas-viewport') ? 900 : 0 } })
    const el = document.createElement('div'); document.body.appendChild(el)
    let w: ReturnType<typeof mount> | null = null
    try {
    cardRenders = 0
    const t0 = performance.now()
    w = mount(Canvas, { global: { stubs }, attachTo: el })
    await nextTick()
    const mountMs = performance.now() - t0
    const vp = w.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(vp, 'clientWidth', { value: 1440, configurable: true })
    Object.defineProperty(vp, 'clientHeight', { value: 900, configurable: true })
    window.dispatchEvent(new Event('resize')) // lets viewport culling see the size
    ;(w.vm as any).setViewport(0, 0, 1)
    await nextTick()

    const cardsMounted = w.findAll('[data-id]').length
    const domElements = el.querySelectorAll('*').length

    // Drag a 10-node selection (includes a lineage source)
    const sel = store.nodes.filter(n => n.kind !== 'section').slice(0, 10).map(n => n.id)
    useSelection().selectedIds.value = new Set(sel)
    await nextTick()
    await w.find(`[data-id="${sel[0]}"]`).trigger('mousedown', { clientX: 0, clientY: 0 })
    cardRenders = 0; watcherRuns = 0
    const STEPS = 60
    const dragMs = await timeSteps(STEPS, i => window.dispatchEvent(new MouseEvent('mousemove', { clientX: i + 1, clientY: i + 1 })))
    const dragRendersPerStep = cardRenders / STEPS
    const watcherRunsPerStep = watcherRuns / STEPS
    window.dispatchEvent(new MouseEvent('mouseup'))

    // Pan
    await w.find('.canvas-viewport').trigger('mousedown', { button: 1, clientX: 0, clientY: 0 })
    cardRenders = 0
    const panMs = await timeSteps(STEPS, i => window.dispatchEvent(new MouseEvent('mousemove', { clientX: -i * 20, clientY: 0 })))
    const panRendersPerStep = cardRenders / STEPS
    window.dispatchEvent(new MouseEvent('mouseup'))

    // Zoom out then in
    cardRenders = 0
    const zoomMs = await timeSteps(STEPS, i => vp.dispatchEvent(new WheelEvent('wheel', { deltaY: i < 30 ? 40 : -40, clientX: 700, clientY: 450 })))
    const zoomRendersPerStep = cardRenders / STEPS

    // Wheel burst: 4 events per frame (fast trackpad)
    const burstMs = await timeSteps(STEPS, i => {
      for (let k = 0; k < 4; k++) vp.dispatchEvent(new WheelEvent('wheel', { deltaY: i % 2 ? 10 : -10, clientX: 700, clientY: 450 }))
    })
    ;(w.vm as any).setViewport(0, 0, 1)
    await nextTick()

    // Resize a node through the card's resize-start event
    const target = store.nodes.find(n => n.kind === 'query')!
    const card = w.findAllComponents({ name: 'QueryCard' }).find(c => (c.props() as any).node.id === target.id)!
    card.vm.$emit('resize-start', { id: target.id, mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'se' })
    watcherRuns = 0
    const resizeMs = await timeSteps(STEPS, i => window.dispatchEvent(new MouseEvent('mousemove', { clientX: i + 1, clientY: i + 1 })))
    const resizeWatcherRunsPerStep = watcherRuns / STEPS
    window.dispatchEvent(new MouseEvent('mouseup'))

    // Typing: a debounced content commit (what MarkdownCard/QueryCard do),
    // with and without the autosave-equivalent deep watcher.
    const md = store.nodes.find(n => n.kind === 'markdown')!
    const typingMs = await timeSteps(STEPS, i => store.updateMarkdownContent(md.id, `text ${i}`))
    stop()
    const typingNoWatchMs = await timeSteps(STEPS, i => store.updateMarkdownContent(md.id, `text2 ${i}`))

    // Undo snapshot and autosave serialization (per call)
    let t1 = performance.now()
    for (let i = 0; i < 20; i++) store.snapshot()
    const snapshotMs = (performance.now() - t1) / 20
    t1 = performance.now()
    for (let i = 0; i < 20; i++) JSON.stringify({ canvases: legacyWatch ? store.canvases : toRaw(store.canvases) })
    const serializeMs = (performance.now() - t1) / 20

    ;(results.sizes as any)[N] = {
      mountMs: +mountMs.toFixed(1), cardsMounted, domElements,
      dragMsPerStep: +dragMs.toFixed(3), dragCardRendersPerStep: dragRendersPerStep, dragAutosaveWatcherRunsPerStep: watcherRunsPerStep,
      panMsPerStep: +panMs.toFixed(3), panCardRendersPerStep: panRendersPerStep,
      zoomMsPerStep: +zoomMs.toFixed(3), zoomCardRendersPerStep: zoomRendersPerStep,
      wheelBurstMsPerFrame: +burstMs.toFixed(3),
      resizeMsPerStep: +resizeMs.toFixed(3), resizeAutosaveWatcherRunsPerStep: resizeWatcherRunsPerStep,
      typingMsPerCommit: +typingMs.toFixed(3), typingMsPerCommitWithoutAutosaveWatcher: +typingNoWatchMs.toFixed(3),
      undoSnapshotMs: +snapshotMs.toFixed(3), saveSerializeMs: +serializeMs.toFixed(3),
    }
    console.log(`N=${N}`, (results.sizes as any)[N])
    } finally {
      stop()
      useSelection().clearSelection()
      w?.unmount(); el.remove()
      if (cw) Object.defineProperty(proto, 'clientWidth', cw); else delete proto.clientWidth
      if (ch) Object.defineProperty(proto, 'clientHeight', ch); else delete proto.clientHeight
    }
  })
}

it('write results', () => {
  const dir = resolve(__dirname, 'results'); mkdirSync(dir, { recursive: true })
  writeFileSync(resolve(dir, `${results.label}.json`), JSON.stringify(results, null, 2) + '\n')
})
