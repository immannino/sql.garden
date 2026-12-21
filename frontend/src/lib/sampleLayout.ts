// Section layouts for sample canvases.
//
// Ported to Go in internal/workspace/sample_layout.go (which also mirrors card
// bounds from ./canvasGeometry.ts). Keep both in step when changing section
// grouping, spacing constants, or SAMPLE_LAYOUTS.
//
// Samples are hand-placed twice (Go for desktop, TS for web) and those
// positions don't survive content-fit sizing. Instead, after a sample loads,
// its nodes are grouped into named sections and laid out from their real
// (fitted) sizes:
//
//   'type'  — Overview · then Data | Queries | Charts side by side
//   'story' — Overview | Data · one section per pipeline (query → its charts,
//             left to right) · inline-SQL charts. Reads top to bottom as
//             data → query → chart.
//
// Pure: takes nodes, returns positions and section rects. Re-run whenever
// sizes change during a load's settling window.

import type { CanvasNode } from '../stores/schema'
import { getNodeCanvasBounds } from './canvasGeometry'

export type SampleLayoutStyle = 'type' | 'story'

export const SECTION_PAD = 20
export const SECTION_TOP = 52       // matches App.vue's section title area
const ITEM_GAP = 32
const SECTION_GAP = 48
const CHART_COLS = 2

export interface LaidOutSection { key: string; name: string; x: number; y: number; w: number; h: number }
export interface SampleLayout { positions: Map<string, { x: number; y: number }>; sections: LaidOutSection[] }

/** How a section arranges its members: an optional caption stack on top, then rows. */
interface SectionPlan { key: string; name: string; caption: CanvasNode[]; rows: CanvasNode[][] }

const isIntro = (n: CanvasNode) => n.kind === 'markdown' && /intro/i.test(n.name)
const isPipelineLabel = (n: CanvasNode) => n.kind === 'markdown' && /pipeline/i.test(n.name)
const isInlineLabel = (n: CanvasNode) => n.kind === 'markdown' && /inline/i.test(n.name)

function chunk<T>(xs: T[], n: number): T[][] {
  const out: T[][] = []
  for (let i = 0; i < xs.length; i += n) out.push(xs.slice(i, i + n))
  return out
}

function plan(nodes: CanvasNode[], style: SampleLayoutStyle): SectionPlan[][] {
  const live = nodes.filter((n) => n.kind !== 'section')
  const notes = live.filter((n) => n.kind === 'markdown')
  const intro = notes.filter(isIntro)
  const pipelineLabel = notes.filter(isPipelineLabel)
  const inlineLabel = notes.filter(isInlineLabel)
  const otherNotes = notes.filter((n) => !intro.includes(n) && !pipelineLabel.includes(n) && !inlineLabel.includes(n))
  const data = live.filter((n) => n.kind === 'table' || n.kind === 'data')
  const queries = live.filter((n) => n.kind === 'query')
  const charts = live.filter((n) => n.kind === 'chart')
  const queryIds = new Set(queries.map((q) => q.id))
  const linked = (q: CanvasNode) => charts.filter((c) => c.kind === 'chart' && c.sourceId === q.id)
  const inline = charts.filter((c) => c.kind === 'chart' && !(c.sourceId && queryIds.has(c.sourceId)))
  const rest = live.filter((n) => !['markdown', 'table', 'data', 'query', 'chart'].includes(n.kind))

  const overview: SectionPlan[] = intro.length || otherNotes.length
    ? [{ key: 'overview', name: 'Overview', caption: [], rows: [[...intro, ...otherNotes]] }]
    : []
  const dataSec: SectionPlan[] = data.length ? [{ key: 'data', name: 'Data', caption: [], rows: [data] }] : []
  const restName = rest.every((n) => n.kind === 'test') ? 'Tests' : 'Other'
  const restSec: SectionPlan[] = rest.length ? [{ key: 'other', name: restName, caption: [], rows: [rest] }] : []

  if (style === 'type') {
    const queriesSec: SectionPlan = { key: 'queries', name: 'Queries', caption: pipelineLabel, rows: queries.map((q) => [q]) }
    const chartsSec: SectionPlan = { key: 'charts', name: 'Charts', caption: inlineLabel, rows: chunk(charts, CHART_COLS) }
    return [
      overview,
      [...dataSec.map((d) => ({ ...d, rows: chunk(data, 2) })), ...(queries.length || pipelineLabel.length ? [queriesSec] : []), ...(charts.length ? [chartsSec] : [])],
      restSec,
    ].filter((r) => r.length)
  }

  // story
  const stories: SectionPlan[] = queries.map((q, i) => ({
    key: `story:${q.id}`,
    name: q.name,
    caption: i === 0 ? pipelineLabel : [],
    rows: [[q, ...linked(q)]],
  }))
  const inlineSec: SectionPlan[] = inline.length || inlineLabel.length
    ? [{ key: 'inline', name: 'Inline SQL → Chart', caption: inlineLabel, rows: [inline] }]
    : []
  return [[...overview, ...dataSec], ...stories.map((s) => [s]), inlineSec, restSec].filter((r) => r.length)
}

/** Lay out `nodes` into sections starting at (originX, originY). */
export function layoutSample(nodes: CanvasNode[], style: SampleLayoutStyle, originX = 0, originY = 0): SampleLayout {
  const positions = new Map<string, { x: number; y: number }>()
  const sections: LaidOutSection[] = []
  const size = (n: CanvasNode) => { const b = getNodeCanvasBounds(n); return { w: b.w, h: b.h } }

  let y = originY
  for (const band of plan(nodes, style)) {
    let x = originX
    let bandH = 0
    for (const sec of band) {
      let cy = SECTION_TOP
      let contentW = 0
      for (const c of sec.caption) {
        positions.set(c.id, { x: x + SECTION_PAD, y: y + cy })
        const s = size(c)
        cy += s.h + ITEM_GAP
        contentW = Math.max(contentW, s.w)
      }
      for (const row of sec.rows) {
        let cx = SECTION_PAD
        let rowH = 0
        for (const n of row) {
          positions.set(n.id, { x: x + cx, y: y + cy })
          const s = size(n)
          cx += s.w + ITEM_GAP
          rowH = Math.max(rowH, s.h)
        }
        contentW = Math.max(contentW, cx - ITEM_GAP - SECTION_PAD)
        if (row.length) cy += rowH + ITEM_GAP
      }
      const w = Math.max(240, contentW + SECTION_PAD * 2)
      const h = cy - ITEM_GAP + SECTION_PAD
      sections.push({ key: sec.key, name: sec.name, x, y, w, h })
      x += w + SECTION_GAP
      bandH = Math.max(bandH, h)
    }
    y += bandH + SECTION_GAP
  }
  return { positions, sections }
}

/** Layout style per built-in sample. */
export const SAMPLE_LAYOUTS: Record<string, SampleLayoutStyle> = {
  f1: 'type',
  ecommerce: 'type',
  markets: 'story',
  economy: 'story',
  weather: 'story',
  finance: 'story',
}
