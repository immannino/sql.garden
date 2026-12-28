import { describe, it, expect } from 'vitest'
import type { CanvasNode } from '../stores/schema'
import { sectionMembership, growSections, SECTION_PAD } from './sectionGrow'
import { getNodeCanvasBounds } from './canvasGeometry'

const section = (id: string, x: number, y: number, w: number, h: number): CanvasNode =>
  ({ kind: 'section', id, name: id, x, y, w, h, color: '#000' }) as CanvasNode
const md = (id: string, x: number, y: number, w = 200, h = 100): CanvasNode =>
  ({ kind: 'markdown', id, name: id, x, y, w, h, content: '', color: '#000' }) as CanvasNode

describe('sectionMembership', () => {
  it('assigns nodes by centre, innermost section first', () => {
    const nodes = [section('outer', 0, 0, 1000, 1000), section('inner', 100, 100, 400, 400), md('a', 150, 150), md('b', 600, 600), md('c', 2000, 2000)]
    const m = sectionMembership(nodes)
    expect(m.get('inner')).toEqual(['a'])
    expect(m.get('outer')).toEqual(['inner', 'b']) // a smaller section is in it too
    expect([...m.values()].flat()).not.toContain('c')
  })
})

describe('growSections', () => {
  it('grows a section right and down to fit a member that got bigger', () => {
    const nodes = [section('s', 0, 0, 300, 220), md('a', 20, 52, 260, 100)]
    const membership = sectionMembership(nodes)
    const grown = nodes.map((n) => (n.id === 'a' ? { ...n, w: 500, h: 300 } as CanvasNode : n))
    const { sizes } = growSections(grown, membership)
    const b = getNodeCanvasBounds(grown[1])
    expect(sizes.get('s')).toEqual({ w: b.x + b.w + SECTION_PAD, h: b.y + b.h + SECTION_PAD })
  })

  it('never shrinks', () => {
    const nodes = [section('s', 0, 0, 900, 900), md('a', 20, 52)]
    expect(growSections(nodes, sectionMembership(nodes)).sizes.size).toBe(0)
  })

  it('keeps a sibling that was pushed past the edge as a member', () => {
    const nodes = [section('s', 0, 0, 500, 200), md('a', 20, 52, 200, 100), md('b', 260, 52, 200, 100)]
    const membership = sectionMembership(nodes)
    // a grew and pushed b far right: b's centre is now outside the section
    const after = nodes.map((n) => (n.id === 'a' ? { ...n, w: 600 } as CanvasNode : n.id === 'b' ? { ...n, x: 660 } as CanvasNode : n))
    const { sizes } = growSections(after, membership)
    const b = getNodeCanvasBounds(after[2])
    expect(sizes.get('s')!.w).toBe(b.x + b.w + SECTION_PAD)
  })

  it('pushes the section to its right, with its members, when it grows into it', () => {
    const nodes = [section('left', 0, 0, 300, 200), md('a', 20, 52, 260, 100), section('right', 340, 0, 300, 200), md('r', 360, 52, 260, 100)]
    const membership = sectionMembership(nodes)
    const after = nodes.map((n) => (n.id === 'a' ? { ...n, w: 520 } as CanvasNode : n))
    const { sizes, positions } = growSections(after, membership)
    const leftW = sizes.get('left')!.w
    const rightPos = positions.get('right')!
    expect(rightPos.x).toBeGreaterThanOrEqual(leftW)          // no longer overlapping
    expect(positions.get('r')!.x - rightPos.x).toBe(360 - 340) // member moved with it
  })

  it('leaves unrelated sections alone', () => {
    const nodes = [section('top', 0, 0, 300, 200), md('a', 20, 52, 260, 100), section('far', 2000, 2000, 300, 200)]
    const membership = sectionMembership(nodes)
    const after = nodes.map((n) => (n.id === 'a' ? { ...n, w: 400 } as CanvasNode : n))
    expect(growSections(after, membership).positions.has('far')).toBe(false)
  })
})
