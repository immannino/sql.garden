/** The chart itself: the largest SVG (Plot legends add small swatch SVGs). */
export function largestSvg(el: Element | null | undefined): SVGSVGElement | null {
  let best: SVGSVGElement | null = null, area = -1
  for (const svg of Array.from(el?.querySelectorAll('svg') ?? []) as SVGSVGElement[]) {
    const r = svg.getBoundingClientRect(), a = r.width * r.height
    if (a > area) { best = svg; area = a }
  }
  return best
}

/** One SVG of a scatter matrix, which is a grid of small plots and labels. */
export function gridToSvg(grid: HTMLElement): SVGSVGElement {
  const ns = 'http://www.w3.org/2000/svg'
  const origin = grid.getBoundingClientRect()
  const out = document.createElementNS(ns, 'svg')
  let width = 0, height = 0
  for (const cell of Array.from(grid.children) as HTMLElement[]) {
    const r = cell.getBoundingClientRect()
    const x = r.left - origin.left, y = r.top - origin.top
    width = Math.max(width, x + r.width)
    height = Math.max(height, y + r.height)
    const plot = largestSvg(cell)
    if (plot) {
      const copy = plot.cloneNode(true) as SVGSVGElement
      copy.setAttribute('x', String(x))
      copy.setAttribute('y', String(y))
      copy.setAttribute('overflow', 'visible')
      out.appendChild(copy)
      continue
    }
    const label = document.createElementNS(ns, 'text')
    label.setAttribute('x', String(x + r.width / 2))
    label.setAttribute('y', String(y + r.height / 2))
    label.setAttribute('text-anchor', 'middle')
    label.setAttribute('dominant-baseline', 'middle')
    label.setAttribute('font-size', '9')
    label.setAttribute('fill', '#8b949e')
    label.textContent = cell.textContent
    out.appendChild(label)
  }
  out.setAttribute('width', String(width))
  out.setAttribute('height', String(height))
  return out
}
