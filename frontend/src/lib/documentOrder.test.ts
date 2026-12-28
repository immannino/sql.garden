import { describe, expect, it } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { appendPosition, documentOutline, documentRunnableNodes, partitionReadOnly } from './documentOrder'

const base = { color: '#6366f1', w: 300, h: 120 }
const note = (id: string, x: number, y: number): CanvasNode =>
  ({ ...base, kind: 'markdown', id, name: id, x, y, content: `# ${id}` })
const query = (id: string, x: number, y: number, sql = 'SELECT 1'): CanvasNode =>
  ({ ...base, kind: 'query', id, name: id, x, y, sql })
const chart = (id: string, x: number, y: number, sourceId: string | null, sql = ''): CanvasNode =>
  ({ ...base, kind: 'chart', id, name: id, x, y, sourceId, sql, chartType: 'barY', xColumn: 'a', yColumn: 'b' })
const testNode = (id: string, x: number, y: number, sql = 'SELECT 1'): CanvasNode =>
  ({ ...base, kind: 'test', id, name: id, x, y, sql, assertionMode: 'no_rows', interval: 0, history: [] })
const section = (id: string, name: string, x: number, y: number, w: number, h: number): CanvasNode =>
  ({ color: '#6366f1', kind: 'section', id, name, x, y, w, h })
const dataNode = (id: string, x: number, y: number): CanvasNode =>
  ({ ...base, kind: 'data', id, name: id, x, y, columns: [{ name: 'a', type: 'INT' }] })
const ingest = (id: string, x: number, y: number): CanvasNode =>
  ({ ...base, kind: 'ingest', id, name: id, x, y, mode: 'generator', sql: 'INSERT INTO t VALUES (1)', url: '', targetTable: 't', conflictMode: 'append', interval: 0 })

describe('documentOutline', () => {
  it('preserves array order (canvas.yml order) when nodes share coordinates', () => {
    const nodes = [note('q', 0, 0), query('step1', 0, 0), note('conclusion', 0, 0)]
    const ids = documentOutline(nodes).flatMap((b) => b.nodes.map((n) => n.id))
    expect(ids).toEqual(['q', 'step1', 'conclusion'])
  })

  it('groups section members in reading order', () => {
    const nodes = [
      note('outro', 0, 900),
      section('sec1', 'Investigation', 0, 200, 800, 500),
      chart('c1', 420, 250, 'q1'),
      query('q1', 40, 250),
      note('intro', 0, 0),
    ]
    const out = documentOutline(nodes).map((b) => [b.section?.name ?? null, b.nodes.map((n) => n.id)])
    expect(out).toEqual([
      [null, ['intro']],
      ['Investigation', ['q1', 'c1']],
      [null, ['outro']],
    ])
  })
})

describe('appendPosition', () => {
  it('starts at (60, 60) on an empty canvas', () => {
    expect(appendPosition([])).toEqual({ x: 60, y: 60 })
  })

  it('places an appended card strictly at the end and outside existing sections', () => {
    const nodes: CanvasNode[] = [
      section('sec', 'Triage', 40, 40, 600, 400),
      note('question', 60, 80),
      query('q1', 60, 260),
    ]
    const pos = appendPosition(nodes)
    const appended = query('q_new', pos.x, pos.y)
    const outline = documentOutline([...nodes, appended])
    const flatIds = outline.flatMap((b) => b.nodes.map((n) => n.id))
    expect(flatIds.at(-1)).toBe('q_new')
    // Must not be absorbed into the existing section.
    expect(outline.at(-1)?.section).toBeNull()
    expect(outline.at(-1)?.nodes.map((n) => n.id)).toEqual(['q_new'])
  })
})

describe('documentRunnableNodes & partitionReadOnly', () => {
  it('returns runnable nodes top to bottom and separates write queries', () => {
    const nodes: CanvasNode[] = [
      note('intro', 0, 0),
      query('q_read', 0, 200, 'SELECT * FROM orders'),
      chart('c_linked', 0, 400, 'q_read'), // updates reactively with q_read
      query('q_write', 0, 600, 'DELETE FROM orders WHERE id = 1'),
      dataNode('d_snap', 0, 800),
      chart('c_data', 0, 1000, 'd_snap'),
      chart('c_inline', 0, 1200, null, 'SELECT 42 AS n'),
      ingest('ing', 0, 1400),
      testNode('t_ok', 0, 1600, 'SELECT * FROM orders WHERE total < 0'),
      testNode('t_write', 0, 1800, 'DROP TABLE orders'),
    ]

    expect(documentRunnableNodes(nodes).map((n) => n.id)).toEqual([
      'q_read', 'q_write', 'c_data', 'c_inline', 't_ok', 't_write',
    ])

    const { toRun, skipped } = partitionReadOnly(nodes)
    expect(toRun.map((n) => n.id)).toEqual(['q_read', 'c_data', 'c_inline', 't_ok'])
    expect(skipped.map((n) => n.id)).toEqual(['q_write', 't_write'])
  })
})
