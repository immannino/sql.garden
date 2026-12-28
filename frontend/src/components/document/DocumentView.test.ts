// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import { clearResultsTableState } from '../../lib/resultsTable'

const executed: Array<{ sql: string; connection?: unknown }> = []
const queryPreviewMock = vi.fn(async (sql: string, _limit?: number, connection?: unknown) => {
  executed.push({ sql, connection })
  return {
    columns: ['val'],
    columnTypes: ['INTEGER'],
    rows: [{ val: executed.length }],
    rowCount: 1,
    durationMs: 3,
    truncated: false,
  }
})
const queryMock = vi.fn(async (sql: string) => {
  executed.push({ sql })
  return { columns: ['val'], rows: [], rowCount: 0, durationMs: 2 }
})
const execMock = vi.fn(async () => {})

vi.mock('../../lib/env', () => ({ IS_DESKTOP: false }))
vi.mock('../../composables/useDuckDB', () => ({
  useDuckDB: () => ({
    isReady: { value: true },
    queryPreview: queryPreviewMock,
    query: queryMock,
    exec: execMock,
  }),
}))
vi.mock('../../composables/useSchemaCompletions', () => ({
  useSchemaCompletions: () => ({ sqlSchema: { value: {} }, onServer: { value: false } }),
}))
vi.mock('../SqlEditor.vue', () => ({
  default: {
    props: ['modelValue'],
    emits: ['update:modelValue', 'run'],
    template: '<textarea class="sql-stub" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  },
}))
vi.mock('../ChartCard.vue', () => ({
  default: {
    props: ['node', 'data', 'preview', 'bare', 'capture'],
    template: '<div class="chart-stub">{{ data ? `rows:${data.rows.length}` : "no-data" }}</div>',
  },
}))

const { default: DocumentView } = await import('./DocumentView.vue')
const { useSchemaStore } = await import('../../stores/schema')
const { useQueryResults } = await import('../../composables/useQueryResults')
const { useChartResults } = await import('../../composables/useChartResults')
const { loadParams, setParamValue } = await import('../../composables/useParams')

describe('DocumentView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-test')
    clearResultsTableState()
    executed.length = 0
    queryPreviewMock.mockClear()
    queryMock.mockClear()
    execMock.mockClear()
    const qr = useQueryResults().results
    for (const k of Object.keys(qr)) delete qr[k]
    const cr = useChartResults().chartResults
    for (const k of Object.keys(cr)) delete cr[k]
  })

  it('never runs queries or charts on open', async () => {
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'n1', name: 'Question', x: 0, y: 0, content: '# Why did latency spike?' })
    store.addQueryNode({ id: 'q1', name: 'slow_queries', x: 0, y: 200, sql: 'SELECT 1 AS a' })
    store.addChartNode({ id: 'c1', name: 'trend', x: 0, y: 500, sourceId: 'q1', sql: '', chartType: 'barY', xColumn: 'a', yColumn: 'a' })
    store.addChartNode({ id: 'c2', name: 'inline_chart', x: 0, y: 800, sourceId: null, sql: 'SELECT 2 AS b', chartType: 'number', xColumn: '', yColumn: 'b' })

    const w = mount(DocumentView)
    await nextTick()

    expect(queryPreviewMock).not.toHaveBeenCalled()
    expect(queryMock).not.toHaveBeenCalled()
    expect(w.text()).toContain('Why did latency spike?')
    expect(w.text()).toContain('Not run yet')
    w.unmount()
  })

  it('runs a single query with bound variables and renders results in ResultsTable', async () => {
    const store = useSchemaStore()
    store.addQueryNode({
      id: 'q1',
      name: 'by_service',
      x: 0,
      y: 0,
      sql: "-- param: svc text = 'api'\nSELECT * FROM logs WHERE service = @svc",
    })
    setParamValue('q1', 'svc', 'billing')

    const w = mount(DocumentView)
    await nextTick()

    const runBtn = w.find('.doc-query button.primary')
    await runBtn.trigger('click')
    await nextTick()

    expect(queryPreviewMock).toHaveBeenCalledTimes(1)
    expect(executed[0].sql).toContain("'billing'")
    expect(w.find('.rt-table tbody td').text()).toBe('1')
    w.unmount()
  })

  it('runs read-only cards top to bottom in order and skips write queries', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'q_second', name: 'second', x: 0, y: 400, sql: 'SELECT 2 AS step' })
    store.addQueryNode({ id: 'q_write', name: 'mutate', x: 0, y: 600, sql: 'DELETE FROM logs' })
    store.addQueryNode({ id: 'q_first', name: 'first', x: 0, y: 100, sql: 'SELECT 1 AS step' })
    store.addChartNode({ id: 'c_inline', name: 'summary', x: 0, y: 800, sourceId: null, sql: 'SELECT 3 AS step', chartType: 'number', xColumn: '', yColumn: 'step' })
    store.addTestNode({ id: 't_check', name: 'no_errors', x: 0, y: 1000, sql: 'SELECT 4 AS step', assertionMode: 'no_rows', interval: 0, history: [] })

    const w = mount(DocumentView)
    await nextTick()

    await w.find('.doc-topbar button.primary').trigger('click')
    // Wait for sequential microtasks
    await new Promise((r) => setTimeout(r, 10))
    await nextTick()

    expect(executed.map((e) => e.sql)).toEqual([
      'SELECT 1 AS step',
      'SELECT 2 AS step',
      'SELECT 3 AS step',
      'SELECT 4 AS step',
    ])
    expect(w.text()).toContain('Skipped by Run all in order')
    expect(w.find('.doc-status').text()).toContain('Ran 4 cards · skipped 1 write query')
    w.unmount()
  })

  it('edits notes in place and appends new cards at the end', async () => {
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'n1', name: 'Note', x: 60, y: 60, content: 'Initial text' })

    const w = mount(DocumentView)
    await nextTick()

    await w.find('.doc-note button.doc-btn').trigger('click')
    await nextTick()
    const ta = w.find('textarea.doc-note-editor')
    await ta.setValue('Updated conclusion')
    await w.find('.doc-note button.doc-btn').trigger('click') // Done
    expect(store.nodes.find((n) => n.id === 'n1')).toMatchObject({ content: 'Updated conclusion' })

    const appendButtons = w.findAll('.doc-append-bar button')
    await appendButtons.find((b) => b.text().includes('+ Query'))!.trigger('click')
    await nextTick()

    expect(store.nodes).toHaveLength(2)
    expect(store.nodes[1].kind).toBe('query')
    expect(store.nodes[1].y).toBeGreaterThan(store.nodes[0].y + 60)
    w.unmount()
  })
})

describe('DocumentView composing', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-compose')
  })

  const names = (w: ReturnType<typeof mount>) =>
    w.findAll('.doc-column [data-doc-node-id]').map((e) => e.attributes('data-doc-node-id'))

  const seeded = () => {
    const store = useSchemaStore()
    store.addSection({ id: 's', name: 'Evidence', x: 0, y: 200, w: 600, h: 400 })
    store.addMarkdownNode({ id: 'a', name: 'a', x: 20, y: 0, content: 'a' })
    store.addMarkdownNode({ id: 'b', name: 'b', x: 20, y: 260, content: 'b' })
    return store
  }

  it('inserts a card where the + is, as one undo step', async () => {
    const store = seeded()
    const w = mount(DocumentView)
    await nextTick()

    // The first gap is above the first card.
    await w.find('.doc-insert-btn').trigger('click')
    await w.find('.doc-insert-menu button').trigger('click')
    await nextTick()

    const added = store.nodes.find((n) => n.name.startsWith('note_'))!.id
    expect(names(w)).toEqual([added, 'a', 's', 'b'])
    store.undo()
    await nextTick()
    expect(names(w)).toEqual(['a', 's', 'b'])
    w.unmount()
  })

  it('inserts at the end of a section', async () => {
    const store = seeded()
    const w = mount(DocumentView)
    await nextTick()

    const gaps = w.find('.doc-section .doc-nested').findAll('.doc-insert-btn')
    await gaps[gaps.length - 1].trigger('click')
    await w.find('.doc-insert-menu button').trigger('click')
    await nextTick()

    const added = store.nodes.find((n) => n.name.startsWith('note_'))!.id
    expect(names(w)).toEqual(['a', 's', 'b', added])
    expect(w.find('.doc-section').text()).toContain('note_')
    w.unmount()
  })

  it('reorders by dragging a handle', async () => {
    seeded()
    const w = mount(DocumentView)
    await nextTick()

    const transfer = { setData: () => {}, setDragImage: () => {}, effectAllowed: '' }
    await w.find('.doc-section .doc-nested .doc-drag').trigger('dragstart', { dataTransfer: transfer })
    await w.find('.doc-insert').trigger('dragover')
    await w.find('.doc-scroll').trigger('drop')
    await nextTick()

    expect(names(w)).toEqual(['b', 'a', 's'])
    w.unmount()
  })
})

describe('DocumentView hidden cards', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-hidden')
    executed.length = 0
  })

  it('leaves out what is hidden from the document, and still runs it', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'setup', name: 'setup_query', x: 0, y: 0, sql: 'SELECT 1 AS a' })
    store.addMarkdownNode({ id: 'n', name: 'finding', x: 0, y: 200, content: 'the finding' })
    store.setHidden(['setup'], 'document', true)
    const w = mount(DocumentView)
    await nextTick()

    expect(w.find('[data-doc-node-id="setup"]').exists()).toBe(false)
    expect(w.text()).toContain('1 hidden')
    await w.find('.doc-topbar button.primary').trigger('click')
    await new Promise((r) => setTimeout(r, 10))
    expect(executed.map((e) => e.sql)).toEqual(['SELECT 1 AS a'])

    store.undo()
    await nextTick()
    expect(w.find('[data-doc-node-id="setup"]').exists()).toBe(true)
    w.unmount()
  })
})

describe('DocumentView query display', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-display')
  })

  it('shows the SQL, the result, or both, and remembers which', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1 AS a' })
    const w = mount(DocumentView)
    await nextTick()
    const pick = (label: string) => w.findAll('.doc-display button').find((b) => b.text() === label)!.trigger('click')

    await pick('Result')
    expect(w.find('.sql-stub').exists()).toBe(false)
    expect(w.find('.doc-results').exists()).toBe(true)
    expect(store.nodes[0].docDisplay).toBe('result')

    await pick('SQL')
    expect(w.find('.sql-stub').exists()).toBe(true)
    expect(w.find('.doc-results').exists()).toBe(false)

    await pick('Both')
    expect('docDisplay' in store.nodes[0]).toBe(false)
    w.unmount()
  })
})

describe('DocumentView query display', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-display')
  })

  it('shows the SQL, the result, or both, and remembers which', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1 AS a' })
    const w = mount(DocumentView)
    await nextTick()
    const pick = (label: string) => w.findAll('.doc-display button').find((b) => b.text() === label)!.trigger('click')

    await pick('Result')
    expect(w.find('.sql-stub').exists()).toBe(false)
    expect(w.find('.doc-results').exists()).toBe(true)
    expect(store.nodes[0].docDisplay).toBe('result')

    await pick('SQL')
    expect(w.find('.sql-stub').exists()).toBe(true)
    expect(w.find('.doc-results').exists()).toBe(false)

    await pick('Both')
    expect('docDisplay' in store.nodes[0]).toBe(false)
    w.unmount()
  })
})

describe('DocumentView query display', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-display')
  })

  it('shows the SQL, the result, or both, and remembers which', async () => {
    const store = useSchemaStore()
    store.addQueryNode({ id: 'q', name: 'q', x: 0, y: 0, sql: 'SELECT 1 AS a' })
    const w = mount(DocumentView)
    await nextTick()
    const pick = (label: string) => w.findAll('.doc-display button').find((b) => b.text() === label)!.trigger('click')

    await pick('Result')
    expect(w.find('.sql-stub').exists()).toBe(false)
    expect(w.find('.doc-results').exists()).toBe(true)
    expect(store.nodes[0].docDisplay).toBe('result')

    await pick('SQL')
    expect(w.find('.sql-stub').exists()).toBe(true)
    expect(w.find('.doc-results').exists()).toBe(false)

    await pick('Both')
    expect('docDisplay' in store.nodes[0]).toBe(false)
    w.unmount()
  })
})

describe('DocumentView insert menu', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    loadParams('doc-menu')
  })

  it('stays open while a menu item is pressed where buttons take no focus, and closes on a press elsewhere', async () => {
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'a', name: 'a', x: 0, y: 0, content: 'a' })
    const w = mount(DocumentView, { attachTo: document.body })
    await nextTick()

    await w.find('.doc-insert-btn').trigger('click')
    await nextTick()
    // What WebKit sends on mousedown: focus leaves for nothing.
    await w.find('.doc-insert-menu button').trigger('focusout', { relatedTarget: null })
    expect(w.find('.doc-insert-menu').exists()).toBe(true)

    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await nextTick()
    expect(w.find('.doc-insert-menu').exists()).toBe(false)
    w.unmount()
  })
})
