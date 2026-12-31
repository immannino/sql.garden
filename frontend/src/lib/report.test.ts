// @vitest-environment happy-dom
import { describe, it, expect } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { createHash } from 'node:crypto'
import { buildMarkdown, buildReport, PRINT_SCRIPT, PRINT_SCRIPT_HASH, readingOrder, reportOutline, REPORT_ROW_LIMIT } from './report'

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

describe('a view in the report', () => {
  const note = (id: string) => ({ ...base, kind: 'markdown', id, name: id, x: 0, y: 0, content: id }) as CanvasNode
  const report = (layout: Parameters<typeof buildReport>[0]['layout'], nodes = [note('a'), note('b'), note('c')]) =>
    buildReport({ title: 't', nodes, manualOrder: true, results: {}, charts: {}, generatedAt: new Date(0), layout })

  it('keeps cards side by side with their widths', () => {
    const html = report({ beside: ['b'], widths: { a: 8, b: 4 } })
    expect(html).toContain('repeat(12, minmax(0, 1fr))')
    expect(html).toContain('span 8')
    expect(html).toContain('span 4')
    expect(html.match(/class="row"/g)).toHaveLength(1)
  })

  it('leaves SQL out of a dashboard', () => {
    const query = q('total', 0, 0, 'SELECT 41 + 1')
    expect(report({ dashboard: true }, [query])).not.toContain('SELECT 41 + 1')
    expect(report({}, [query])).toContain('SELECT 41 + 1')
  })

  it('allows only the print script, and only when asked to print', () => {
    expect(report({})).not.toContain('script')
    const html = buildReport({ title: 't', nodes: [], results: {}, charts: {}, generatedAt: new Date(0), print: true })
    expect(html).toContain(`<script>${PRINT_SCRIPT}</script>`)
    expect(PRINT_SCRIPT_HASH).toBe(`sha256-${createHash('sha256').update(PRINT_SCRIPT).digest('base64')}`)
    expect(html).toContain(`script-src '${PRINT_SCRIPT_HASH}'`)
  })
})

describe('buildMarkdown', () => {
  it('has the cards given, in their order, with charts named', () => {
    const chart = { ...base, kind: 'chart', id: 'c', name: 'Trend', x: 0, y: 0, sourceId: 'x', sql: '' } as CanvasNode
    const md = buildMarkdown('Main: Board', [chart, q('x', 0, 0, 'SELECT 2')], true)
    expect(md.startsWith('# Main: Board\n')).toBe(true)
    expect(md.indexOf('## Trend')).toBeLessThan(md.indexOf('## x'))
    expect(md).toContain('Chart of x.')
    expect(md).toContain('```sql\nSELECT 2\n```')
  })
})

describe('cards only worked in the app', () => {
  it('puts an exercise’s question in the report, never its SQL', () => {
    const node = { id: 'e', name: 'Lesson 1', kind: 'exercise', x: 0, y: 0, prompt: 'Count the **rows**', sql: 'SELECT secret_answer', checks: [] } as unknown as CanvasNode
    const html = buildReport({ title: 't', nodes: [node], results: {}, charts: {}, generatedAt: new Date(0) })
    expect(html).toContain('<strong>rows</strong>')
    expect(html).not.toContain('secret_answer')
  })
})
