// @vitest-environment happy-dom
/**
 * Characterization tests for Canvas.vue.
 *
 * These pin the *current* observable behaviour of the infinite canvas
 * (bounds, drag, section pull-along, pan/zoom, marquee, resize, lineage,
 * delete, undo) so the performance work (viewport culling, LOD, drag
 * decoupling) can be verified as behaviour-preserving.
 *
 * Card components are replaced by lightweight stubs that read x/y the way
 * real cards do and emit the same drag/resize events.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import { defineComponent, h, nextTick, type PropType } from 'vue'
import Canvas from './Canvas.vue'
import { useSchemaStore, type CanvasNode } from '../stores/schema'
import { useSelection } from '../composables/useSelection'

const dropTable = vi.fn()
vi.mock('../composables/useTableOps', () => ({ useTableOps: () => ({ dropTable }) }))

// ── Card stubs ────────────────────────────────────────────────────────────────
const CARDS: Array<[name: string, cls: string, prop: 'node' | 'table']> = [
  ['TableCard', 'table-card', 'table'],
  ['QueryCard', 'query-card', 'node'],
  ['ChartCard', 'chart-card', 'node'],
  ['MarkdownCard', 'markdown-card', 'node'],
  ['SectionCard', 'section-card', 'node'],
  ['DataCard', 'data-card', 'node'],
  ['IngestCard', 'ingest-card', 'node'],
  ['ExerciseCard', 'exercise-card', 'node'],
  ['TestCard', 'test-card', 'node'],
]

function makeStub(name: string, cls: string, prop: 'node' | 'table') {
  return defineComponent({
    name,
    props: { [prop]: { type: Object as PropType<CanvasNode>, required: true }, selected: Boolean },
    emits: ['drag-start', 'resize-start', 'mosaic-contents', 'fit-contents'],
    setup(props: any, { emit }) {
      return () => {
        const n = props[prop] as CanvasNode
        return h('div', {
          class: cls,
          'data-id': n.id,
          'data-selected': String(props.selected),
          style: { left: `${n.x}px`, top: `${n.y}px` },
          onMousedown: (e: MouseEvent) =>
            emit('drag-start', { id: n.id, mouseX: e.clientX, mouseY: e.clientY, shiftKey: e.shiftKey }),
        })
      }
    },
  })
}
const stubs = Object.fromEntries(CARDS.map(([n, c, p]) => [n, makeStub(n, c, p)]))

// ── Helpers ───────────────────────────────────────────────────────────────────
let wrapper: VueWrapper<any>
let store: ReturnType<typeof useSchemaStore>

// The first frame mounts no cards until onMounted has measured the viewport,
// so wait one tick for the real render.
async function mountCanvas() {
  wrapper = mount(Canvas, { global: { stubs }, attachTo: document.body })
  await nextTick()
  return wrapper
}
function api() { return wrapper.vm as any }
function node(id: string) { return store.nodes.find(n => n.id === id)! }
// Pointer moves and wheel bursts are applied once per animation frame
// (mouse-up flushes), so mid-gesture assertions wait for a frame.
async function frame() {
  await new Promise<void>(r => requestAnimationFrame(() => r()))
  await nextTick()
}
function winMouse(type: string, x: number, y: number, extra: MouseEventInit = {}) {
  window.dispatchEvent(new MouseEvent(type, { clientX: x, clientY: y, bubbles: true, ...extra }))
}
async function cardDown(id: string, x: number, y: number, shiftKey = false) {
  await wrapper.find(`[data-id="${id}"]`).trigger('mousedown', { clientX: x, clientY: y, shiftKey })
}

function seed() {
  store.addQueryNode({ id: 'q1', name: 'q1', x: 0, y: 0, sql: 'SELECT 1' })
  store.addQueryNode({ id: 'q2', name: 'q2', x: 500, y: 0, sql: 'SELECT 2' })
  store.addChartNode({ id: 'c1', name: 'c1', x: 600, y: 300, sourceId: 'q1', sql: '', chartType: 'barY', xColumn: '', yColumn: '' })
  store.addMarkdownNode({ id: 'm1', name: 'm1', x: 2000, y: 2000, content: '# hi' })
}

beforeEach(() => {
  setActivePinia(createPinia())
  store = useSchemaStore()
  useSelection().clearSelection()
  dropTable.mockReset()
})
afterEach(() => { wrapper?.unmount() })

// ── Bounds ────────────────────────────────────────────────────────────────────
describe('getNodeCanvasBounds', () => {
  beforeEach(async () => { await mountCanvas() })
  const b = (n: Partial<CanvasNode> & { kind: CanvasNode['kind'] }) =>
    api().getNodeCanvasBounds({ id: 'x', name: 'x', x: 10, y: 20, color: '#000', ...n })

  it('uses per-kind default sizes', async () => {
    expect(b({ kind: 'query' } as any)).toEqual({ x: 10, y: 20, w: 360, h: 214 })
    expect(b({ kind: 'chart' } as any)).toEqual({ x: 10, y: 20, w: 340, h: 380 })
    expect(b({ kind: 'markdown' } as any)).toEqual({ x: 10, y: 20, w: 300, h: 234 })
    expect(b({ kind: 'ingest' } as any)).toEqual({ x: 10, y: 20, w: 340, h: 200 })
    expect(b({ kind: 'exercise' } as any)).toEqual({ x: 10, y: 20, w: 720, h: 480 })
    expect(b({ kind: 'test' } as any)).toEqual({ x: 10, y: 20, w: 400, h: 320 })
  })
  it('derives table/data height from column count', async () => {
    const cols = [{}, {}, {}]
    expect(b({ kind: 'table', columns: cols } as any)).toEqual({ x: 10, y: 20, w: 240, h: 34 + 3 * 28 + 8 })
    expect(b({ kind: 'data', columns: cols } as any)).toEqual({ x: 10, y: 20, w: 220, h: 34 + 3 * 28 + 34 })
    expect(b({ kind: 'table', columns: [] } as any).h).toBe(60)
  })
  it('collapsed nodes are header-height', async () => {
    expect(b({ kind: 'query', viewMode: 'collapsed' } as any)).toEqual({ x: 10, y: 20, w: 360, h: 34 })
    expect(b({ kind: 'table', viewMode: 'collapsed', columns: [] } as any)).toEqual({ x: 10, y: 20, w: 240, h: 34 })
    expect(b({ kind: 'data', viewMode: 'collapsed', columns: [] } as any)).toEqual({ x: 10, y: 20, w: 220, h: 34 })
    expect(b({ kind: 'ingest', viewMode: 'collapsed' } as any)).toEqual({ x: 10, y: 20, w: 340, h: 34 })
    expect(b({ kind: 'exercise', viewMode: 'collapsed' } as any)).toEqual({ x: 10, y: 20, w: 720, h: 34 })
    expect(b({ kind: 'test', viewMode: 'collapsed' } as any)).toEqual({ x: 10, y: 20, w: 400, h: 34 })
  })
  it('chart-only charts', async () => {
    expect(b({ kind: 'chart', viewMode: 'chart-only', h: 100 } as any)).toEqual({ x: 10, y: 20, w: 340, h: 34 + 100 + 24 })
  })
  it('sections use explicit w/h', async () => {
    expect(b({ kind: 'section', w: 400, h: 300 } as any)).toEqual({ x: 10, y: 20, w: 400, h: 300 })
  })
})

// ── Rendering ─────────────────────────────────────────────────────────────────
describe('rendering', () => {
  it('renders one card per node, sections before other nodes', async () => {
    seed()
    store.addSection({ id: 's1', name: 'S', x: 0, y: 0, w: 100, h: 100 })
    await mountCanvas()
    const ids = wrapper.findAll('[data-id]').map(w => w.attributes('data-id'))
    expect(ids[0]).toBe('s1')
    expect(new Set(ids)).toEqual(new Set(['s1', 'q1', 'q2', 'c1', 'm1']))
  })

  it('applies pan/zoom as a single CSS transform on the layer', async () => {
    await mountCanvas()
    api().setViewport(30, 40, 2)
    await nextTick()
    const style = wrapper.find('.canvas-layer').attributes('style')
    expect(style).toContain('translate(30px, 40px) scale(2)')
    expect(wrapper.find('.zoom-badge').text()).toBe('200%')
  })

  it('draws a bezier lineage path from source right edge to target left edge', async () => {
    seed()
    await mountCanvas()
    const paths = wrapper.findAll('path.lineage-path')
    expect(paths).toHaveLength(1)
    // q1: x=0, default query width 360 → x1=360, y1=20; c1: x2=600, y2=320; dx=max(240*0.4,80)=96
    expect(paths[0].attributes('d')).toBe('M360,20 C456,20 504,320 600,320')
  })

  it('omits the lineage svg when there are no links', async () => {
    store.addQueryNode({ id: 'q1', name: 'q1', x: 0, y: 0, sql: '' })
    await mountCanvas()
    expect(wrapper.find('svg.lineage-svg').exists()).toBe(false)
  })

  it('lineage follows a node while it is being dragged (before commit)', async () => {
    seed(); await mountCanvas()
    await cardDown('q1', 0, 0)
    winMouse('mousemove', 100, 0)
    await frame()
    expect(node('q1').x).toBe(0)
    expect(wrapper.find('path.lineage-path').attributes('d')).toMatch(/^M460,20 /)
    winMouse('mouseup', 100, 0)
    await nextTick()
    expect(wrapper.find('path.lineage-path').attributes('d')).toMatch(/^M460,20 /)
  })

  it('lineage follows the source when it moves', async () => {
    seed()
    await mountCanvas()
    store.updatePositions(new Map([['q1', { x: 100, y: 0 }]]))
    await nextTick()
    expect(wrapper.find('path.lineage-path').attributes('d')).toMatch(/^M460,20 /)
  })
})

// ── Drag ──────────────────────────────────────────────────────────────────────
describe('drag', () => {
  it('drags a single node by mouse delta / zoom and selects it', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 2)
    await cardDown('q2', 100, 100)
    winMouse('mousemove', 140, 160)
    await frame()
    // During the drag the store is untouched; the card's slot is translated.
    expect(node('q2')).toMatchObject({ x: 500, y: 0 })
    expect((wrapper.find('[data-node-id="q2"]').element as HTMLElement).style.transform).toBe('translate(20px, 30px)')
    winMouse('mouseup', 140, 160)
    // Committed once on mouse-up.
    expect(node('q2')).toMatchObject({ x: 520, y: 30 })
    winMouse('mousemove', 300, 300)
    expect(node('q2')).toMatchObject({ x: 520, y: 30 })
    expect([...useSelection().selectedIds.value]).toEqual(['q2'])
  })

  it('drags every selected node together', async () => {
    seed(); await mountCanvas()
    useSelection().selectedIds.value = new Set(['q1', 'q2'])
    await cardDown('q1', 0, 0)
    winMouse('mousemove', 10, 5)
    winMouse('mouseup', 10, 5)
    expect(node('q1')).toMatchObject({ x: 10, y: 5 })
    expect(node('q2')).toMatchObject({ x: 510, y: 5 })
    expect(node('c1')).toMatchObject({ x: 600, y: 300 })
  })

  it('clicking an unselected node replaces the selection', async () => {
    seed(); await mountCanvas()
    useSelection().selectedIds.value = new Set(['q1'])
    await cardDown('q2', 0, 0)
    winMouse('mouseup', 0, 0)
    expect([...useSelection().selectedIds.value]).toEqual(['q2'])
  })

  it('shift-click toggles membership and does not drag when toggled off', async () => {
    seed(); await mountCanvas()
    useSelection().selectedIds.value = new Set(['q1', 'q2'])
    await cardDown('q2', 0, 0, true)
    winMouse('mousemove', 50, 50)
    winMouse('mouseup', 50, 50)
    expect([...useSelection().selectedIds.value]).toEqual(['q1'])
    expect(node('q2')).toMatchObject({ x: 500, y: 0 })
  })

  it('dragging a section pulls along nodes whose center lies inside it', async () => {
    seed()
    // q1 bounds 0,0,360x214 → center (180,107) inside; q2 center (680,107) outside
    store.addSection({ id: 's1', name: 'S', x: -10, y: -10, w: 400, h: 300 })
    await mountCanvas()
    await cardDown('s1', 0, 0)
    winMouse('mousemove', 20, 30)
    winMouse('mouseup', 20, 30)
    expect(node('s1')).toMatchObject({ x: 10, y: 20 })
    expect(node('q1')).toMatchObject({ x: 20, y: 30 })
    expect(node('q2')).toMatchObject({ x: 500, y: 0 })
  })

  it('takes exactly one undo snapshot per drag, and undo restores positions', async () => {
    seed(); await mountCanvas()
    await cardDown('q2', 0, 0)
    for (let i = 1; i <= 10; i++) winMouse('mousemove', i * 10, 0)
    winMouse('mouseup', 100, 0)
    expect(node('q2').x).toBe(600)
    // One snapshot at drag start: a single undo jumps all the way back (a
    // per-mousemove snapshot would land on 590 instead).
    store.undo()
    expect(node('q2').x).toBe(500)
  })
})

describe('undo history', () => {
  it('a click that moves nothing keeps undo and redo', async () => {
    seed(); await mountCanvas()
    store.removeNode('m1')
    store.undo()
    const undoBefore = store.canUndo
    await cardDown('q2', 0, 0)
    winMouse('mouseup', 0, 0)
    expect(store.canRedo).toBe(true)
    expect(store.canUndo).toBe(undoBefore)
  })
})

// ── Pan / zoom ────────────────────────────────────────────────────────────────
describe('pan & zoom', () => {
  it('middle-button drag on empty canvas pans', async () => {
    await mountCanvas()
    const start = { ...api().getViewport() }
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 1, clientX: 10, clientY: 10 })
    winMouse('mousemove', 60, 30)
    winMouse('mouseup', 60, 30)
    expect(api().getViewport()).toEqual({ x: start.x + 50, y: start.y + 20, zoom: 1 })
  })

  it('space + left drag pans', async () => {
    await mountCanvas()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: ' ' }))
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 0, clientY: 0 })
    winMouse('mousemove', -40, 0)
    winMouse('mouseup', -40, 0)
    window.dispatchEvent(new KeyboardEvent('keyup', { key: ' ' }))
    expect(api().getViewport().x).toBe(60)
  })

  it('wheel zooms around the cursor and clamps to [0.08, 4]', async () => {
    await mountCanvas()
    api().setViewport(0, 0, 1)
    await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: -100, clientX: 200, clientY: 100 })
    await frame()
    const vp = api().getViewport()
    const z = Math.exp(0.1)
    expect(vp.zoom).toBeCloseTo(z)
    // the canvas point under the cursor stays put
    expect((200 - vp.x) / vp.zoom).toBeCloseTo(200)
    expect((100 - vp.y) / vp.zoom).toBeCloseTo(100)

    for (let i = 0; i < 50; i++) await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: -100, ctrlKey: true })
    await frame()
    expect(api().getViewport().zoom).toBe(4)
    for (let i = 0; i < 50; i++) await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: 100, ctrlKey: true })
    await frame()
    expect(api().getViewport().zoom).toBe(0.08)
  })

  it('getCenter / getViewportRect convert viewport to canvas space', async () => {
    await mountCanvas()
    const el = wrapper.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(el, 'clientWidth', { value: 800, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: 600, configurable: true })
    api().setViewport(100, 50, 2)
    expect(api().getCenter()).toEqual({ x: 150, y: 125 })
    expect(api().getViewportRect()).toEqual({ x: -50, y: -25, w: 400, h: 300 })
  })

  it('focusNode centers the node bounds', async () => {
    seed(); await mountCanvas()
    const el = wrapper.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(el, 'clientWidth', { value: 800, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: 600, configurable: true })
    api().focusNode('q1') // bounds 0,0,360,214
    expect(api().getViewport()).toEqual({ x: 400 - 180, y: 300 - 107, zoom: 1 })
  })
})

// ── Marquee ───────────────────────────────────────────────────────────────────
describe('marquee selection', () => {
  it('selects nodes whose viewport bounds intersect the rectangle', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 1)
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 300, clientY: 100 })
    winMouse('mousemove', 550, 150)
    await frame()
    expect(wrapper.find('.marquee-rect').exists()).toBe(true)
    winMouse('mouseup', 550, 150)
    await nextTick()
    // 300..550 x 100..150 hits q1 (0..360) and q2 (500..860), not c1 (y≥300) or m1
    expect(new Set(useSelection().selectedIds.value)).toEqual(new Set(['q1', 'q2']))
    expect(wrapper.find('.marquee-rect').exists()).toBe(false)
  })

  it('plain click on empty canvas clears selection; shift-marquee is additive', async () => {
    seed(); await mountCanvas()
    useSelection().selectedIds.value = new Set(['m1'])
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 300, clientY: 100, shiftKey: true })
    winMouse('mousemove', 320, 120)
    winMouse('mouseup', 320, 120)
    expect(new Set(useSelection().selectedIds.value)).toEqual(new Set(['m1', 'q1']))

    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 5000, clientY: 5000 })
    winMouse('mouseup', 5000, 5000)
    expect(useSelection().selectedIds.value.size).toBe(0)
  })
})

// ── Resize ────────────────────────────────────────────────────────────────────
describe('resize', () => {
  it('resizes by delta / zoom with minimums and per-direction axes', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 2)
    const q = wrapper.findComponent({ name: 'QueryCard' })
    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'se' })
    winMouse('mousemove', 100, 40)
    await frame()
    expect(node('q1')).toMatchObject({ w: 410, h: 104 })
    winMouse('mousemove', -1000, -1000)
    await frame()
    expect(node('q1')).toMatchObject({ w: 160, h: 60 })
    winMouse('mouseup', 0, 0)

    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 200, startH: 100, direction: 'e' })
    winMouse('mousemove', 20, 500)
    winMouse('mouseup', 0, 0)
    expect(node('q1')).toMatchObject({ w: 210, h: 100 })
  })
})

describe('fit to content', () => {
  it('double-clicking a resize handle fits the node and keeps it auto-sized', async () => {
    seed(); await mountCanvas()
    store.updateQuerySql('q1', 'SELECT ' + 'some_long_column_name, '.repeat(6) + 'x\nFROM t\nWHERE 1 = 1\nORDER BY 1')
    store.updateNodeSize('q1', 200, 60)
    const q = wrapper.findComponent({ name: 'QueryCard' })
    const press = () => q.vm.$emit('resize-start', { id: 'q1', mouseX: 5, mouseY: 5, startW: 200, startH: 60, direction: 'se' })
    press(); winMouse('mouseup', 5, 5)
    press(); winMouse('mouseup', 5, 5)
    const n = node('q1') as any
    expect(n.autoSize).toBe(true)
    expect(n.w).toBeGreaterThan(360)
    expect(n.h).toBeGreaterThan(60)
  })

  it('a drag-resize between presses is not a double-click', async () => {
    seed(); await mountCanvas()
    const q = wrapper.findComponent({ name: 'QueryCard' })
    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'e' })
    winMouse('mousemove', 40, 0); await frame(); winMouse('mouseup', 40, 0)
    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 400, startH: 84, direction: 'e' })
    winMouse('mouseup', 0, 0)
    expect((node('q1') as any).autoSize).toBeUndefined()
    expect(node('q1')).toMatchObject({ w: 400 })
  })
})

// ── Keyboard ──────────────────────────────────────────────────────────────────
describe('keyboard', () => {
  it('Delete removes selected nodes; tables go through dropTable', async () => {
    seed()
    store.addTable({ id: 't1', name: 'orders', x: 0, y: 0, columns: [] })
    await mountCanvas()
    useSelection().selectedIds.value = new Set(['q1', 't1'])
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete' }))
    expect(store.nodes.find(n => n.id === 'q1')).toBeUndefined()
    expect(dropTable).toHaveBeenCalledWith('t1', 'orders')
    expect(useSelection().selectedIds.value.size).toBe(0)
  })

  it('Escape clears selection', async () => {
    seed(); await mountCanvas()
    useSelection().selectedIds.value = new Set(['q1'])
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(useSelection().selectedIds.value.size).toBe(0)
  })
})

// ── Culling, pins & level of detail (new behaviour) ──────────────────────────
describe('viewport culling', () => {
  function sizeViewport(w = 1000, h = 800) {
    const el = wrapper.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(el, 'clientWidth', { value: w, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: h, configurable: true })
    window.dispatchEvent(new Event('resize'))
  }
  const mountedIds = () => new Set(wrapper.findAll('[data-id]').map(w => w.attributes('data-id')))

  it('renders everything while the viewport size is unknown', async () => {
    seed(); await mountCanvas()
    expect(mountedIds()).toEqual(new Set(['q1', 'q2', 'c1', 'm1']))
  })

  it('mounts only nodes within the viewport plus a half-viewport margin', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 1)
    sizeViewport() // visible area incl. margin: x -500..1500, y -400..1200
    await nextTick()
    expect(mountedIds()).toEqual(new Set(['q1', 'q2', 'c1']))
    api().setViewport(-1800, -1800, 1) // now around m1
    await nextTick()
    expect(mountedIds()).toEqual(new Set(['m1']))
  })

  it('keeps nodes with active timers, pinned ids and the pending fullscreen mounted', async () => {
    seed()
    store.addQueryNode({ id: 'qr', name: 'qr', x: 9000, y: 9000, sql: '' })
    store.setRefreshInterval('qr', 30)
    store.addQueryNode({ id: 'qp', name: 'qp', x: 9500, y: 9000, sql: '' })
    store.addQueryNode({ id: 'qf', name: 'qf', x: 9900, y: 9000, sql: '' })
    await mountCanvas()
    api().setViewport(0, 0, 1)
    sizeViewport()
    const { useCanvasPins } = await import('../composables/useCanvasPins')
    const { usePendingFullscreen } = await import('../composables/usePendingFullscreen')
    useCanvasPins().pin('qp')
    usePendingFullscreen().pendingFullscreenId.value = 'qf'
    await nextTick()
    expect(mountedIds()).toEqual(new Set(['q1', 'q2', 'c1', 'qr', 'qp', 'qf']))
    useCanvasPins().unpin('qp')
    usePendingFullscreen().pendingFullscreenId.value = null
  })

  it('freezes the mounted set during a drag and refreshes it after', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 1)
    sizeViewport()
    await nextTick()
    await cardDown('q2', 0, 0)
    winMouse('mousemove', 5000, 5000)
    winMouse('mouseup', 5000, 5000)
    await nextTick()
    expect(node('q2')).toMatchObject({ x: 5500, y: 5000 })
    expect(mountedIds().has('q2')).toBe(false)
  })
})

describe('culling after gestures', () => {
  it('resumes tracking the viewport after a resize gesture', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 1)
    const el = wrapper.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(el, 'clientWidth', { value: 1000, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: 800, configurable: true })
    window.dispatchEvent(new Event('resize'))
    await nextTick()
    wrapper.findComponent({ name: 'QueryCard' }).vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'se' })
    winMouse('mousemove', 50, 50)
    winMouse('mouseup', 50, 50)
    await nextTick()
    api().setViewport(-1800, -1800, 1)
    await nextTick()
    expect(new Set(wrapper.findAll('[data-id]').map(w => w.attributes('data-id')))).toEqual(new Set(['m1']))
  })
})

describe('level of detail', () => {
  it('renders placeholders below 35% zoom; selection and drag still work', async () => {
    seed(); await mountCanvas()
    api().setViewport(0, 0, 0.3)
    await nextTick()
    expect(wrapper.findAll('[data-id]').map(w => w.attributes('data-id'))).toEqual([])
    expect(wrapper.findAll('.node-placeholder')).toHaveLength(4)
    const ph = wrapper.find('[data-node-id="q2"] .node-placeholder')
    await ph.trigger('mousedown', { button: 0, clientX: 0, clientY: 0 })
    winMouse('mousemove', 30, 0)
    winMouse('mouseup', 30, 0)
    expect(node('q2').x).toBe(600)
    expect([...useSelection().selectedIds.value]).toEqual(['q2'])

    api().setViewport(0, 0, 0.5)
    await nextTick()
    expect(wrapper.findAll('.node-placeholder')).toHaveLength(0)
  })

  it('pinned nodes keep their full card at low zoom', async () => {
    seed()
    store.setRefreshInterval('q1', 10)
    await mountCanvas()
    api().setViewport(0, 0, 0.2)
    await nextTick()
    expect(wrapper.findAll('[data-id]').map(w => w.attributes('data-id'))).toEqual(['q1'])
  })
})

describe('first render', () => {
  it('mounts no cards before the viewport is measured', () => {
    seed()
    wrapper = mount(Canvas, { global: { stubs }, attachTo: document.body })
    // onMounted has measured, but the re-render has not flushed yet
    expect(wrapper.findAll('[data-id]')).toHaveLength(0)
  })
})

describe('frame coalescing', () => {
  it('applies many pointer moves in one frame as a single update', async () => {
    seed(); await mountCanvas()
    const q = wrapper.findComponent({ name: 'QueryCard' })
    let sizeWrites = 0
    store.$onAction(({ name }) => { if (name === 'updateNodeSize') sizeWrites++ })
    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'se' })
    for (let i = 1; i <= 20; i++) winMouse('mousemove', i, i)
    await frame()
    expect(sizeWrites).toBe(1)
    expect(node('q1')).toMatchObject({ w: 380, h: 104 })
    winMouse('mouseup', 20, 20)
  })

  it('mouse-up applies the last pending move synchronously', async () => {
    seed(); await mountCanvas()
    await cardDown('q2', 0, 0)
    winMouse('mousemove', 7, 9)
    winMouse('mouseup', 7, 9)
    expect(node('q2')).toMatchObject({ x: 507, y: 9 })
  })

  it('folds a wheel burst into one zoom step', async () => {
    await mountCanvas()
    api().setViewport(0, 0, 1)
    for (let i = 0; i < 5; i++) await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: -10, clientX: 0, clientY: 0 })
    expect(api().getViewport().zoom).toBe(1)
    await frame()
    expect(api().getViewport().zoom).toBeCloseTo(Math.exp(0.05))
  })
})

describe('grid', () => {
  it('locks the dot pattern to the layer transform', async () => {
    await mountCanvas()
    api().setViewport(30, 40, 2)
    await nextTick()
    const pattern = wrapper.find('pattern')
    expect(pattern.attributes('patterntransform') ?? pattern.attributes('patternTransform')).toBe('translate(30 40) scale(2)')
    // 1px on screen at 100% and closer in…
    expect(wrapper.find('circle').attributes('r')).toBe('0.5')
  })

  it('shrinks the dots with the canvas when zoomed out', async () => {
    await mountCanvas()
    api().setViewport(0, 0, 0.5)
    await nextTick()
    // …and 1 canvas unit below 100%, so 0.5px on screen at 50%.
    expect(wrapper.find('circle').attributes('r')).toBe('1')
  })
})

describe('native text selection', () => {
  it('blocks selectstart during a card drag and clears stray selections', async () => {
    seed(); await mountCanvas()
    const sel = window.getSelection()!
    const range = document.createRange()
    range.selectNodeContents(wrapper.find('[data-id="m1"]').element)
    sel.removeAllRanges(); sel.addRange(range)
    await cardDown('q2', 0, 0)
    expect(sel.rangeCount).toBe(0)
    expect(wrapper.find('.canvas-viewport').classes()).toContain('gesturing')
    const ev = new Event('selectstart', { bubbles: true, cancelable: true })
    wrapper.find('[data-id="m1"]').element.dispatchEvent(ev)
    expect(ev.defaultPrevented).toBe(true)
    winMouse('mouseup', 0, 0)
    expect(wrapper.find('.canvas-viewport').classes()).not.toContain('gesturing')
    const after = new Event('selectstart', { bubbles: true, cancelable: true })
    wrapper.find('[data-id="m1"]').element.dispatchEvent(after)
    expect(after.defaultPrevented).toBe(false)
  })

  it('prevents shift-click selection extension on cards but not in editable fields', async () => {
    seed(); await mountCanvas()
    const card = wrapper.find('[data-id="q1"]').element
    const shiftDown = new MouseEvent('mousedown', { bubbles: true, cancelable: true, shiftKey: true, button: 0 })
    card.dispatchEvent(shiftDown)
    expect(shiftDown.defaultPrevented).toBe(true)
    winMouse('mouseup', 0, 0)
    // the card still received it and started a (shift-toggle) selection
    expect(useSelection().selectedIds.value.has('q1')).toBe(true)

    const input = document.createElement('input')
    card.appendChild(input)
    const inInput = new MouseEvent('mousedown', { bubbles: true, cancelable: true, shiftKey: true, button: 0 })
    input.dispatchEvent(inInput)
    expect(inInput.defaultPrevented).toBe(false)
    winMouse('mouseup', 0, 0)
  })
})

describe('pan input', () => {
  it('does not cancel a middle-click pan when Space is released', async () => {
    await mountCanvas()
    api().setViewport(0, 0, 1)
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 1, clientX: 10, clientY: 10 })
    window.dispatchEvent(new KeyboardEvent('keyup', { key: ' ' }))
    winMouse('mousemove', 60, 40)
    await frame()
    expect(api().getViewport()).toEqual({ x: 50, y: 30, zoom: 1 })
    winMouse('mouseup', 60, 40)
  })
})
