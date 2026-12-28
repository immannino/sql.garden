// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { hiddenIds, presentation } from './presentation'
import { buildReport } from './report'

const note = (id: string, y: number, extra = {}): CanvasNode =>
  ({ kind: 'markdown', id, name: id, x: 20, y, w: 200, h: 100, content: `about ${id}`, color: '#000', ...extra })
const section = (extra = {}): CanvasNode =>
  ({ kind: 'section', id: 's', name: 'Setup', x: 0, y: 200, w: 400, h: 300, color: '#000', ...extra })

describe('hidden cards', () => {
  it('hides by view, and a section with what it holds', () => {
    const nodes = [note('a', 0, { hideOnCanvas: true }), section({ hideInDocument: true }), note('b', 250)]
    expect([...hiddenIds(nodes, 'canvas')]).toEqual(['a'])
    expect([...hiddenIds(nodes, 'document')]).toEqual(['s', 'b'])
  })

  it('saves only the flags that are set', () => {
    expect(presentation({ hideOnCanvas: false })).toEqual({})
    expect(presentation({ hideInDocument: true })).toEqual({ hideInDocument: true })
  })

  it('leaves what is hidden from the document out of the report', () => {
    const nodes = [note('a', 0, { hideOnCanvas: true }), section({ hideInDocument: true }), note('b', 250)]
    const html = buildReport({ nodes, title: 't', generatedAt: new Date(0), results: {}, charts: {} } as never)
    expect(html).toContain('about a')
    expect(html).not.toContain('about b')
    expect(html).not.toContain('Setup')
  })
})
