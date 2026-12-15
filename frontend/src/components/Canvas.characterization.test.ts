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

function mountCanvas() {
  wrapper = mount(Canvas, { global: { stubs }, attachTo: document.body })
  return wrapper
}
function api() { return wrapper.vm as any }
function node(id: string) { return store.nodes.find(n => n.id === id)! }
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
  beforeEach(() => mountCanvas())
  const b = (n: Partial<CanvasNode> & { kind: CanvasNode['kind'] }) =>
    api().getNodeCanvasBounds({ id: 'x', name: 'x', x: 10, y: 20, color: '#000', ...n })

  it('uses per-kind default sizes', () => {
    expect(b({ kind: 'query' } as any)).toEqual({ x: 10, y: 20, w: 360, h: 214 })
    expect(b({ kind: 'chart' } as any)).toEqual({ x: 10, y: 20, w: 340, h: 380 })
    expect(b({ kind: 'markdown' } as any)).toEqual({ x: 10, y: 20, w: 300, h: 234 })
    expect(b({ kind: 'ingest' } as any)).toEqual({ x: 10, y: 20, w: 340, h: 200 })
    expect(b({ kind: 'exercise' } as any)).toEqual({ x: 10, y: 20, w: 720, h: 480 })
    expect(b({ kind: 'test' } as any)).toEqual({ x: 10, y: 20, w: 400, h: 320 })
  })
  it('derives table/data height from column count', () => {
    const cols = [{}, {}, {}]
    expect(b({ kind: 'table', columns: cols } as any)).toEqual({ x: 10, y: 20, w: 240, h: 34 + 3 * 28 + 8 })
    expect(b({ kind: 'data', columns: cols } as any)).toEqual({ x: 10, y: 20, w: 220, h: 34 + 3 * 28 + 34 })
    expect(b({ kind: 'table', columns: [] } as any).h).toBe(60)
  })
  it('collapsed nodes are header-height', () => {
    expect(b({ kind: 'query', viewMode: 'collapsed' } as any)).toEqual({ x: 10, y: 20, w: 280, h: 34 })
    expect(b({ kind: 'table', viewMode: 'collapsed', columns: [] } as any)).toEqual({ x: 10, y: 20, w: 240, h: 34 })
  })
  it('chart-only charts', () => {
    expect(b({ kind: 'chart', viewMode: 'chart-only', h: 100 } as any)).toEqual({ x: 10, y: 20, w: 340, h: 34 + 100 + 24 })
  })
  it('sections use explicit w/h', () => {
    expect(b({ kind: 'section', w: 400, h: 300 } as any)).toEqual({ x: 10, y: 20, w: 400, h: 300 })
  })
})

// ── Rendering ─────────────────────────────────────────────────────────────────
describe('rendering', () => {
  it('renders one card per node, sections before other nodes', () => {
    seed()
    store.addSection({ id: 's1', name: 'S', x: 0, y: 0, w: 100, h: 100 })
    mountCanvas()
    const ids = wrapper.findAll('[data-id]').map(w => w.attributes('data-id'))
    expect(ids[0]).toBe('s1')
    expect(new Set(ids)).toEqual(new Set(['s1', 'q1', 'q2', 'c1', 'm1']))
  })

  it('applies pan/zoom as a single CSS transform on the layer', async () => {
    mountCanvas()
    api().setViewport(30, 40, 2)
    await nextTick()
    const style = wrapper.find('.canvas-layer').attributes('style')
    expect(style).toContain('translate(30px, 40px) scale(2)')
    expect(wrapper.find('.zoom-badge').text()).toBe('200%')
  })

  it('draws a bezier lineage path from source right edge to target left edge', () => {
    seed()
    mountCanvas()
    const paths = wrapper.findAll('path.lineage-path')
    expect(paths).toHaveLength(1)
    // q1: x=0, default query width 360 → x1=360, y1=20; c1: x2=600, y2=320; dx=max(240*0.4,80)=96
    expect(paths[0].attributes('d')).toBe('M360,20 C456,20 504,320 600,320')
  })

  it('omits the lineage svg when there are no links', () => {
    store.addQueryNode({ id: 'q1', name: 'q1', x: 0, y: 0, sql: '' })
    mountCanvas()
    expect(wrapper.find('svg.lineage-svg').exists()).toBe(false)
  })

  it('lineage follows the source when it moves', async () => {
    seed()
    mountCanvas()
    store.updatePositions(new Map([['q1', { x: 100, y: 0 }]]))
    await nextTick()
    expect(wrapper.find('path.lineage-path').attributes('d')).toMatch(/^M460,20 /)
  })
})

// ── Drag ──────────────────────────────────────────────────────────────────────
describe('drag', () => {
  it('drags a single node by mouse delta / zoom and selects it', async () => {
    seed(); mountCanvas()
    api().setViewport(0, 0, 2)
    await cardDown('q2', 100, 100)
    winMouse('mousemove', 140, 160)
    expect(node('q2')).toMatchObject({ x: 520, y: 30 })
    winMouse('mouseup', 140, 160)
    winMouse('mousemove', 300, 300)
    expect(node('q2')).toMatchObject({ x: 520, y: 30 })
    expect([...useSelection().selectedIds.value]).toEqual(['q2'])
  })

  it('drags every selected node together', async () => {
    seed(); mountCanvas()
    useSelection().selectedIds.value = new Set(['q1', 'q2'])
    await cardDown('q1', 0, 0)
    winMouse('mousemove', 10, 5)
    winMouse('mouseup', 10, 5)
    expect(node('q1')).toMatchObject({ x: 10, y: 5 })
    expect(node('q2')).toMatchObject({ x: 510, y: 5 })
    expect(node('c1')).toMatchObject({ x: 600, y: 300 })
  })

  it('clicking an unselected node replaces the selection', async () => {
    seed(); mountCanvas()
    useSelection().selectedIds.value = new Set(['q1'])
    await cardDown('q2', 0, 0)
    winMouse('mouseup', 0, 0)
    expect([...useSelection().selectedIds.value]).toEqual(['q2'])
  })

  it('shift-click toggles membership and does not drag when toggled off', async () => {
    seed(); mountCanvas()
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
    mountCanvas()
    await cardDown('s1', 0, 0)
    winMouse('mousemove', 20, 30)
    winMouse('mouseup', 20, 30)
    expect(node('s1')).toMatchObject({ x: 10, y: 20 })
    expect(node('q1')).toMatchObject({ x: 20, y: 30 })
    expect(node('q2')).toMatchObject({ x: 500, y: 0 })
  })

  it('takes exactly one undo snapshot per drag, and undo restores positions', async () => {
    seed(); mountCanvas()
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

// ── Pan / zoom ────────────────────────────────────────────────────────────────
describe('pan & zoom', () => {
  it('middle-button drag on empty canvas pans', async () => {
    mountCanvas()
    const start = { ...api().getViewport() }
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 1, clientX: 10, clientY: 10 })
    winMouse('mousemove', 60, 30)
    winMouse('mouseup', 60, 30)
    expect(api().getViewport()).toEqual({ x: start.x + 50, y: start.y + 20, zoom: 1 })
  })

  it('space + left drag pans', async () => {
    mountCanvas()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: ' ' }))
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 0, clientY: 0 })
    winMouse('mousemove', -40, 0)
    winMouse('mouseup', -40, 0)
    window.dispatchEvent(new KeyboardEvent('keyup', { key: ' ' }))
    expect(api().getViewport().x).toBe(60)
  })

  it('wheel zooms around the cursor and clamps to [0.08, 4]', async () => {
    mountCanvas()
    api().setViewport(0, 0, 1)
    await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: -100, clientX: 200, clientY: 100 })
    const vp = api().getViewport()
    const z = Math.exp(0.1)
    expect(vp.zoom).toBeCloseTo(z)
    // the canvas point under the cursor stays put
    expect((200 - vp.x) / vp.zoom).toBeCloseTo(200)
    expect((100 - vp.y) / vp.zoom).toBeCloseTo(100)

    for (let i = 0; i < 50; i++) await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: -100, ctrlKey: true })
    expect(api().getViewport().zoom).toBe(4)
    for (let i = 0; i < 50; i++) await wrapper.find('.canvas-viewport').trigger('wheel', { deltaY: 100, ctrlKey: true })
    expect(api().getViewport().zoom).toBe(0.08)
  })

  it('getCenter / getViewportRect convert viewport to canvas space', () => {
    mountCanvas()
    const el = wrapper.find('.canvas-viewport').element as HTMLElement
    Object.defineProperty(el, 'clientWidth', { value: 800, configurable: true })
    Object.defineProperty(el, 'clientHeight', { value: 600, configurable: true })
    api().setViewport(100, 50, 2)
    expect(api().getCenter()).toEqual({ x: 150, y: 125 })
    expect(api().getViewportRect()).toEqual({ x: -50, y: -25, w: 400, h: 300 })
  })

  it('focusNode centers the node bounds', () => {
    seed(); mountCanvas()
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
    seed(); mountCanvas()
    api().setViewport(0, 0, 1)
    await wrapper.find('.canvas-viewport').trigger('mousedown', { button: 0, clientX: 300, clientY: 100 })
    winMouse('mousemove', 550, 150)
    await nextTick()
    expect(wrapper.find('.marquee-rect').exists()).toBe(true)
    winMouse('mouseup', 550, 150)
    await nextTick()
    // 300..550 x 100..150 hits q1 (0..360) and q2 (500..860), not c1 (y≥300) or m1
    expect(new Set(useSelection().selectedIds.value)).toEqual(new Set(['q1', 'q2']))
    expect(wrapper.find('.marquee-rect').exists()).toBe(false)
  })

  it('plain click on empty canvas clears selection; shift-marquee is additive', async () => {
    seed(); mountCanvas()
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
    seed(); mountCanvas()
    api().setViewport(0, 0, 2)
    const q = wrapper.findComponent({ name: 'QueryCard' })
    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 360, startH: 84, direction: 'se' })
    winMouse('mousemove', 100, 40)
    expect(node('q1')).toMatchObject({ w: 410, h: 104 })
    winMouse('mousemove', -1000, -1000)
    expect(node('q1')).toMatchObject({ w: 160, h: 60 })
    winMouse('mouseup', 0, 0)

    q.vm.$emit('resize-start', { id: 'q1', mouseX: 0, mouseY: 0, startW: 200, startH: 100, direction: 'e' })
    winMouse('mousemove', 20, 500)
    winMouse('mouseup', 0, 0)
    expect(node('q1')).toMatchObject({ w: 210, h: 100 })
  })
})

// ── Keyboard ──────────────────────────────────────────────────────────────────
describe('keyboard', () => {
  it('Delete removes selected nodes; tables go through dropTable', async () => {
    seed()
    store.addTable({ id: 't1', name: 'orders', x: 0, y: 0, columns: [] })
    mountCanvas()
    useSelection().selectedIds.value = new Set(['q1', 't1'])
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete' }))
    expect(store.nodes.find(n => n.id === 'q1')).toBeUndefined()
    expect(dropTable).toHaveBeenCalledWith('t1', 'orders')
    expect(useSelection().selectedIds.value.size).toBe(0)
  })

  it('Escape clears selection', () => {
    seed(); mountCanvas()
    useSelection().selectedIds.value = new Set(['q1'])
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(useSelection().selectedIds.value.size).toBe(0)
  })
})
