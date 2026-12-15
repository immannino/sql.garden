/**
 * Deterministic stress-canvas generator shared by the perf harness and the
 * fixture script. Produces a grid of mixed node kinds; every 4th query feeds a
 * chart (lineage edge), and the grid is grouped into sections.
 */
export interface StressOpts { count: number; cols?: number; gapX?: number; gapY?: number }

export function stressNodes({ count, cols = 25, gapX = 420, gapY = 460 }: StressOpts) {
  const nodes: Record<string, unknown>[] = []
  const kinds = ['query', 'chart', 'markdown', 'table', 'query'] as const
  let lastQuery: string | null = null
  for (let i = 0; i < count; i++) {
    const x = (i % cols) * gapX
    const y = Math.floor(i / cols) * gapY
    const kind = kinds[i % kinds.length]
    const id = `${kind}_${i}`
    const base = { id, name: `${kind}_${i}`, x, y }
    if (kind === 'query') {
      nodes.push({ kind, ...base, sql: `SELECT ${i} AS n, 'row ' || ${i} AS label` })
      lastQuery = id
    } else if (kind === 'chart') {
      nodes.push({ kind, ...base, sourceId: i % 4 === 1 ? lastQuery : null, sql: `SELECT ${i} AS x, ${i * 2} AS y`, chartType: 'barY', xColumn: 'x', yColumn: 'y' })
    } else if (kind === 'markdown') {
      nodes.push({ kind, ...base, content: `## Note ${i}\n\nSome **markdown** with a [link](https://example.com).` })
    } else {
      nodes.push({ kind, ...base, columns: Array.from({ length: 6 }, (_, c) => ({ name: `col_${c}`, type: 'INTEGER' })), rowCount: 100 })
    }
  }
  // One section per 5x5 block of the grid
  const rows = Math.ceil(count / cols)
  for (let r = 0; r < rows; r += 5) {
    for (let c = 0; c < cols; c += 5) {
      nodes.unshift({ kind: 'section', id: `section_${r}_${c}`, name: `Block ${r},${c}`, x: c * gapX - 20, y: r * gapY - 40, w: 5 * gapX, h: 5 * gapY })
    }
  }
  return nodes
}
