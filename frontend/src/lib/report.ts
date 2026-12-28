import { renderMarkdown } from './markdown'
import type { CanvasNode, SectionNode } from '../stores/schema'
import { getNodeCanvasBounds } from './canvasGeometry'
import { sectionMembership } from './sectionGrow'
import { hiddenIds } from './presentation'

/**
 * A canvas as one self-contained HTML page: notes, query results, charts
 * and test status in reading order (sections first-class, top to bottom,
 * left to right). It prints cleanly, so Print → Save as PDF gives a PDF.
 */

/** What a chart card hands over for the report (see useReportCapture). */
export type ChartCapture =
  | { svg: string }       // drawn chart, already self-contained
  | { html: string }      // stat value, badge
  | { table: true }       // table chart: built here from its data
  | { error: string }

export interface ReportData {
  columns: string[]
  rows: Record<string, unknown>[]
  totalRows?: number
  error?: string | null
}

export interface ReportInput {
  title: string
  nodes: readonly CanvasNode[]
  /** The canvas's order was arranged in the sidebar. */
  manualOrder?: boolean
  /** Results by node id: query results, and chart data (its own or its source's). */
  results: Record<string, ReportData | undefined>
  charts: Record<string, ChartCapture | undefined>
  generatedAt: Date
  /** Subtitle line, e.g. the workspace and environment. */
  subtitle?: string
}

/** Rows a results table shows before "showing N of M". */
export const REPORT_ROW_LIMIT = 100

const ROW_TOLERANCE = 60

type Placed = { node: CanvasNode; x: number; y: number }

/** Top to bottom, then left to right; nodes within ROW_TOLERANCE of a row's top share it. */
export function readingOrder<T extends { x: number; y: number }>(items: readonly T[]): T[] {
  const byY = [...items].sort((a, b) => a.y - b.y || a.x - b.x)
  const out: T[] = []
  let row: T[] = []
  let rowTop = -Infinity
  for (const it of byY) {
    if (it.y - rowTop > ROW_TOLERANCE) {
      out.push(...row.sort((a, b) => a.x - b.x))
      row = []
      rowTop = it.y
    }
    row.push(it)
  }
  out.push(...row.sort((a, b) => a.x - b.x))
  return out
}

/** A card, or a section with what's directly in it. */
export interface OutlineItem {
  node: CanvasNode
  children: OutlineItem[]
}

/**
 * The canvas as nested sections and cards. In reading order (by position), or
 * with `manual` in the order of `nodes`, which is the order the user arranged
 * in the sidebar.
 */
export function outlineTree(nodes: readonly CanvasNode[], manual = false): OutlineItem[] {
  const list = [...nodes]
  const membership = sectionMembership(list)
  const inSection = new Set([...membership.values()].flat())
  const byId = new Map(list.map((n) => [n.id, n]))
  const index = new Map(list.map((n, i) => [n.id, i]))
  // A section sits where the first of it or its contents does.
  const first = (n: CanvasNode): number =>
    Math.min(index.get(n.id)!, ...(membership.get(n.id) ?? []).map((id) => first(byId.get(id)!)))
  const place = (n: CanvasNode): Placed => {
    const b = getNodeCanvasBounds(n)
    return { node: n, x: b.x, y: b.y }
  }
  const arrange = (items: CanvasNode[]) =>
    manual ? [...items].sort((a, b) => first(a) - first(b)) : readingOrder(items.map(place)).map((p) => p.node)
  const item = (node: CanvasNode): OutlineItem => ({
    node,
    children: arrange((membership.get(node.id) ?? []).map((id) => byId.get(id)!)).map(item),
  })
  return arrange(list.filter((n) => !inSection.has(n.id))).map(item)
}

/** A heading with its cards, or a run of cards under none of its own. */
export interface ReportBlock {
  section: SectionNode | null
  nodes: CanvasNode[]
  /** How many sections this is inside. */
  depth: number
}

/** The outline as a flat run of blocks, for the report and Document view. */
export function reportOutline(nodes: readonly CanvasNode[], manual = false): ReportBlock[] {
  const blocks: ReportBlock[] = []
  const walk = (items: OutlineItem[], depth: number) => {
    for (const { node, children } of items) {
      if (node.kind === 'section') {
        blocks.push({ section: node, nodes: [], depth })
        walk(children, depth + 1)
        continue
      }
      // Join the heading just above, or a run of cards at the same depth.
      const last = blocks[blocks.length - 1]
      if (last && last.depth === (last.section ? depth - 1 : depth)) last.nodes.push(node)
      else blocks.push({ section: null, nodes: [node], depth })
    }
  }
  walk(outlineTree(nodes, manual), 0)
  return blocks
}

export function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function cellText(v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v === 'object') return JSON.stringify(v)
  return String(v)
}

function tableHtml(d: ReportData): string {
  if (d.error) return `<p class="error">${escapeHtml(d.error)}</p>`
  if (!d.columns.length) return '<p class="muted">No results.</p>'
  const rows = d.rows.slice(0, REPORT_ROW_LIMIT)
  const total = d.totalRows ?? d.rows.length
  const head = d.columns.map((c) => `<th>${escapeHtml(c)}</th>`).join('')
  const body = rows.map((r) =>
    `<tr>${d.columns.map((c) => {
      const v = r[c]
      return `<td${typeof v === 'number' || typeof v === 'bigint' ? ' class="num"' : ''}>${escapeHtml(cellText(v))}</td>`
    }).join('')}</tr>`).join('\n')
  const note = total > rows.length
    ? `<p class="muted">Showing ${rows.length.toLocaleString()} of ${total.toLocaleString()} rows.</p>`
    : `<p class="muted">${total.toLocaleString()} ${total === 1 ? 'row' : 'rows'}</p>`
  return `<div class="table-wrap"><table><thead><tr>${head}</tr></thead><tbody>\n${body}\n</tbody></table></div>${note}`
}

function nodeHtml(n: CanvasNode, input: ReportInput): string {
  const title = `<h3>${escapeHtml(n.name)}</h3>`
  switch (n.kind) {
    case 'markdown':
      return `<div class="note">${renderMarkdown(n.content)}</div>`
    case 'query': {
      const d = input.results[n.id]
      const code = `<pre><code>${escapeHtml(n.sql)}</code></pre>`
      if (n.docDisplay === 'sql') return `${title}${code}`
      const sql = n.docDisplay === 'result' ? '' : `<details><summary>SQL</summary>${code}</details>`
      return `${title}${d ? tableHtml(d) : '<p class="muted">Not run.</p>'}${sql}`
    }
    case 'chart': {
      const c = input.charts[n.id]
      if (!c) return `${title}<p class="muted">Chart not drawn.</p>`
      if ('error' in c) return `${title}<p class="error">${escapeHtml(c.error)}</p>`
      if ('svg' in c) return `${title}<figure>${c.svg}</figure>`
      if ('html' in c) return `${title}${c.html}`
      const d = input.results[n.id]
      return `${title}${d ? tableHtml(d) : '<p class="muted">No data.</p>'}`
    }
    case 'test': {
      const last = n.history[n.history.length - 1]
      const status = !last ? '<span class="badge">Not run</span>'
        : last.passed ? '<span class="badge pass">Passed</span>' : '<span class="badge fail">Failed</span>'
      return `<h3>${escapeHtml(n.name)} ${status}</h3><details><summary>SQL</summary><pre><code>${escapeHtml(n.sql)}</code></pre></details>`
    }
    case 'data':
    case 'table': {
      const rows = n.rowCount != null ? ` · ${n.rowCount.toLocaleString()} rows` : ''
      const cols = n.columns.map((c) => `<code>${escapeHtml(c.name)}</code> <span class="muted">${escapeHtml(c.type)}</span>`).join(', ')
      return `${title}<p class="muted">Table${rows}</p><p>${cols}</p>`
    }
    default:
      return '' // exercises and ingest nodes aren't part of a report
  }
}

const STYLE = `
:root { color-scheme: light; }
body { font: 15px/1.55 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #1f2328; background: #fff; max-width: 960px; margin: 40px auto; padding: 0 24px; }
header { border-bottom: 1px solid #d0d7de; margin-bottom: 24px; }
header h1 { margin: 0 0 4px; font-size: 28px; }
header p { margin: 0 0 16px; color: #656d76; font-size: 13px; }
h2 { font-size: 21px; margin: 36px 0 12px; padding-bottom: 4px; border-bottom: 1px solid #eaeef2; }
h3 { font-size: 16px; margin: 24px 0 8px; }
.block { break-inside: avoid; }
section section { margin-left: 20px; }
.note h1 { font-size: 22px; } .note h2 { font-size: 19px; border: 0; margin-top: 16px; }
.muted { color: #656d76; font-size: 12px; margin: 4px 0; }
.error { color: #cf222e; font-family: ui-monospace, monospace; font-size: 12px; }
.table-wrap { overflow-x: auto; }
table { border-collapse: collapse; font-size: 12px; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
th, td { border: 1px solid #d0d7de; padding: 3px 8px; text-align: left; white-space: nowrap; }
th { background: #f6f8fa; }
td.num { text-align: right; }
pre { background: #f6f8fa; padding: 10px 12px; border-radius: 6px; overflow-x: auto; font-size: 12px; }
details summary { cursor: pointer; color: #656d76; font-size: 12px; }
figure { margin: 8px 0; } figure svg { max-width: 100%; height: auto; }
.stat { font-size: 40px; font-weight: 600; }
.badge { display: inline-block; font-size: 12px; font-weight: 600; padding: 2px 8px; border-radius: 10px; background: #eaeef2; vertical-align: middle; }
.badge.pass { background: #dafbe1; color: #1a7f37; } .badge.fail { background: #ffebe9; color: #cf222e; }
footer { margin-top: 48px; color: #8c959f; font-size: 11px; }
@media print { body { margin: 0; max-width: none; } a { color: inherit; } }
`

/** The whole report page. Scripts can't run in it (CSP), whatever the notes or charts contain. */
export function buildReport(input: ReportInput): string {
  // Sections are nested as they are on the canvas, so what follows an inner
  // one reads as part of the outer one.
  const render = (items: OutlineItem[], depth: number): string => items.map(({ node, children }) => {
    if (hidden.has(node.id)) return ''
    if (node.kind === 'section') {
      const level = Math.min(2 + depth, 4)
      return `<section><h${level}>${escapeHtml(node.name)}</h${level}>\n${render(children, depth + 1)}</section>`
    }
    const html = nodeHtml(node, input)
    return html ? `<div class="block">${html}</div>` : ''
  }).filter(Boolean).join('\n')
  const hidden = hiddenIds(input.nodes, 'document')
  const sections = render(outlineTree(input.nodes, input.manualOrder), 0)
  const when = input.generatedAt.toLocaleString()
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data: https:; font-src data:">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHtml(input.title)}</title>
<style>${STYLE}</style>
</head>
<body>
<header><h1>${escapeHtml(input.title)}</h1><p>${input.subtitle ? `${escapeHtml(input.subtitle)} · ` : ''}${escapeHtml(when)}</p></header>
<main>
${sections}
</main>
<footer>Made with sql.garden</footer>
</body>
</html>
`
}
