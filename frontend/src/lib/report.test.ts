// @vitest-environment happy-dom
import { describe, it, expect } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { buildReport, readingOrder, reportOutline, REPORT_ROW_LIMIT } from './report'

const base = { color: '#000', w: 200, h: 100 }
const q = (id: string, x: number, y: number, sql = 'SELECT 1') =>
  ({ ...base, kind: 'query', id, name: id, x, y, sql }) as CanvasNode

describe('readingOrder', () => {
  it('reads rows top to bottom, each row left to right', () => {
    const items = [{ x: 400, y: 10, id: 'b' }, { x: 0, y: 30, id: 'a' }, { x: 0, y: 300, id: 'c' }]
    expect(readingOrder(items).map((i) => i.id)).toEqual(['a', 'b', 'c'])
  })
})

describe('reportOutline', () => {
  it('puts members under their section, loose nodes around it in reading order', () => {
    const nodes = [
      q('after', 0, 900),
      { ...base, kind: 'section', id: 's', name: 'Revenue', x: 0, y: 200, w: 800, h: 500 } as CanvasNode,
      q('inside_right', 400, 260),
      q('inside_left', 20, 250),
      q('first', 0, 0),
    ]
    const out = reportOutline(nodes).map((b) => [b.section?.name ?? null, b.nodes.map((n) => n.id)])
    expect(out).toEqual([
      [null, ['first']],
      ['Revenue', ['inside_left', 'inside_right']],
      [null, ['after']],
    ])
  })
})

describe('buildReport', () => {
  const md = { ...base, kind: 'markdown', id: 'm', name: 'Intro', x: 0, y: 0, content: '# Hello <script>alert(1)</script>' } as CanvasNode
  const query = q('Top <customers>', 0, 200, 'SELECT * FROM t WHERE a < 3')
  const chart = { ...base, kind: 'chart', id: 'c', name: 'Trend', x: 0, y: 400, sourceId: null, sql: 'SELECT 1', chartType: 'barY', xColumn: 'a', yColumn: 'b' } as CanvasNode
  const test = { ...base, kind: 'test', id: 't', name: 'No nulls', x: 0, y: 600, sql: 'SELECT 1', assertionMode: 'no_rows', interval: 0, history: [{ ts: 1, passed: false }] } as CanvasNode
  const rows = Array.from({ length: 150 }, (_, i) => ({ id: i, name: `n<${i}>` }))

  const html = buildReport({
    title: 'Q3 <review>',
    subtitle: 'sales',
    nodes: [md, query, chart, test],
    results: { [query.id]: { columns: ['id', 'name'], rows, totalRows: 1000 } },
    charts: { c: { svg: '<svg id="plot"></svg>' } },
    generatedAt: new Date(0),
  })

  it('escapes names, SQL and cells', () => {
    expect(html).toContain('<title>Q3 &lt;review&gt;</title>')
    expect(html).toContain('<h3>Top &lt;customers&gt;</h3>')
    expect(html).toContain('WHERE a &lt; 3')
    expect(html).toContain('<td>n&lt;0&gt;</td>')
  })

  it('blocks scripts with a content security policy', () => {
    expect(html).toContain("default-src 'none'")
    expect(html).not.toMatch(/script-src/)
  })

  it('limits result rows and says how many there are', () => {
    expect(html.match(/<tr>/g)!.length).toBe(REPORT_ROW_LIMIT + 1) // + header row
    expect(html).toContain('Showing 100 of 1,000 rows.')
    expect(html).toContain('<td class="num">99</td>')
  })

  it('includes charts and test status', () => {
    expect(html).toContain('<figure><svg id="plot"></svg></figure>')
    expect(html).toContain('No nulls <span class="badge fail">Failed</span>')
  })

  it('says when a query has no results yet', () => {
    const out = buildReport({ title: 't', nodes: [q('x', 0, 0)], results: {}, charts: {}, generatedAt: new Date(0) })
    expect(out).toContain('Not run.')
  })
})
