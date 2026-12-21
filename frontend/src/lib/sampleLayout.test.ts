import { describe, it, expect } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { layoutSample, SECTION_PAD, SECTION_TOP, SAMPLE_LAYOUTS } from './sampleLayout'
import { getNodeCanvasBounds, type Rect } from './canvasGeometry'

// Shape shared by every built-in sample.
function sample(): CanvasNode[] {
  const md = (id: string, name: string, h = 120): CanvasNode => ({ kind: 'markdown', id, name, x: 0, y: 0, content: '# x', color: '#000', w: 300, h, autoSize: true })
  const table = (id: string, cols: number): CanvasNode => ({ kind: 'table', id, name: id, x: 0, y: 0, color: '#000', columns: Array.from({ length: cols }, (_, i) => ({ name: `c${i}`, type: 'INT' })) })
  const query = (id: string, w = 720, h = 284): CanvasNode => ({ kind: 'query', id, name: id, x: 0, y: 0, sql: 'SELECT 1', color: '#000', w, h, autoSize: true })
  const chart = (id: string, sourceId: string | null): CanvasNode => ({ kind: 'chart', id, name: id, x: 0, y: 0, color: '#000', sourceId, sql: sourceId ? '' : 'SELECT 1', chartType: 'barY', xColumn: 'a', yColumn: 'b', w: 440, h: 240, autoSize: true })
  return [
    md('intro', 'x_intro', 160), md('pl', 'x_pipeline_label', 100), md('il', 'x_inline_label', 80),
    table('t1', 6), table('t2', 4), table('t3', 9),
    query('q1'), chart('c1', 'q1'),
    query('q2', 500, 200), chart('c2', 'q2'),
    chart('i1', null), chart('i2', null),
  ]
}

function check(style: 'type' | 'story') {
  const nodes = sample()
  const { positions, sections } = layoutSample(nodes, style, 0, 0)
  const placed = nodes.map((n) => ({ n, b: getNodeCanvasBounds({ ...n, ...positions.get(n.id)! } as CanvasNode) }))
  return { nodes, positions, sections, placed }
}

const overlap = (a: Rect, b: Rect) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h
const inside = (r: Rect, s: Rect) => r.x >= s.x + SECTION_PAD - 0.5 && r.y >= s.y + SECTION_TOP - 0.5 && r.x + r.w <= s.x + s.w + 0.5 && r.y + r.h <= s.y + s.h + 0.5

describe.each(['type', 'story'] as const)('layoutSample(%s)', (style) => {
  it('places every node, with no overlaps', () => {
    const { nodes, positions, placed } = check(style)
    expect(positions.size).toBe(nodes.length)
    for (let i = 0; i < placed.length; i++)
      for (let j = i + 1; j < placed.length; j++)
        expect(overlap(placed[i].b, placed[j].b), `${placed[i].n.id} vs ${placed[j].n.id}`).toBe(false)
  })

  it('puts every node inside exactly one section, and sections do not overlap', () => {
    const { sections, placed } = check(style)
    for (const { n, b } of placed) {
      expect(sections.filter((s) => inside(b, s)).length, n.id).toBe(1)
    }
    for (let i = 0; i < sections.length; i++)
      for (let j = i + 1; j < sections.length; j++)
        expect(overlap(sections[i], sections[j])).toBe(false)
  })
})

describe('section plans', () => {
  it('type: Overview, Data, Queries, Charts', () => {
    expect(check('type').sections.map((s) => s.name)).toEqual(['Overview', 'Data', 'Queries', 'Charts'])
  })

  it('story: one section per pipeline, read left to right as query → chart', () => {
    const { sections, positions } = check('story')
    expect(sections.map((s) => s.name)).toEqual(['Overview', 'Data', 'q1', 'q2', 'Inline SQL → Chart'])
    expect(positions.get('c1')!.x).toBeGreaterThan(positions.get('q1')!.x)
    expect(positions.get('c1')!.y).toBe(positions.get('q1')!.y)
    // the pipeline caption sits above the first story's row
    expect(positions.get('pl')!.y).toBeLessThan(positions.get('q1')!.y)
    // stories stack top to bottom: data before pipelines
    const sec = (name: string) => sections.find((s) => s.name === name)!
    expect(sec('Data').y).toBeLessThan(sec('q1').y)
    expect(sec('q1').y).toBeLessThan(sec('q2').y)
  })

  it('a sample\'s tests get their own Tests section', () => {
    const test: CanvasNode = { kind: 'test', id: 't', name: 't', x: 0, y: 0, color: '#000', sql: 'SELECT 1 WHERE false', assertionMode: 'no_rows', interval: 0, history: [] }
    const { sections } = layoutSample([...sample(), test], 'story')
    expect(sections.at(-1)!.name).toBe('Tests')
  })

  it('every built-in sample has a layout style', () => {
    expect(Object.keys(SAMPLE_LAYOUTS).sort()).toEqual(['ecommerce', 'economy', 'f1', 'finance', 'markets', 'weather'])
  })
})
