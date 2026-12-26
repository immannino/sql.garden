// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { gridToSvg, largestSvg } from './chartExport'

const ns = 'http://www.w3.org/2000/svg'
const box = (el: Element, x: number, y: number, w: number, h: number) =>
  (el.getBoundingClientRect = () => ({ left: x, top: y, width: w, height: h }) as DOMRect)
const svg = (id: string, size: number) => {
  const el = document.createElementNS(ns, 'svg')
  el.id = id
  box(el, 0, 0, size, size)
  return el
}

describe('chart export', () => {
  it('takes the chart, not a legend swatch before it', () => {
    const el = document.createElement('div')
    el.append(svg('swatch', 8), svg('chart', 300))
    expect(largestSvg(el)!.id).toBe('chart')
  })

  it('puts a matrix grid into one SVG, plots and labels in place', () => {
    const grid = document.createElement('div')
    box(grid, 10, 10, 0, 0)
    const label = document.createElement('div')
    label.textContent = 'price'
    box(label, 10, 10, 60, 60)
    const plot = document.createElement('div')
    plot.append(svg('p', 60))
    box(plot, 74, 10, 60, 60)
    grid.append(label, plot)
    const out = gridToSvg(grid)
    expect([out.getAttribute('width'), out.getAttribute('height')]).toEqual(['124', '60'])
    expect(out.querySelector('text')!.textContent).toBe('price')
    expect(out.querySelector('svg')!.getAttribute('x')).toBe('64')
  })
})
