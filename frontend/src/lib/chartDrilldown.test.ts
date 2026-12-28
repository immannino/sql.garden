// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import {
  buildDrillSql,
  drillCriteria,
  formatDrillCriteria,
  isDrillableChartType,
  matchDrillFilters,
  singleReadOnlyStatement,
  wireDrillMarks,
} from './chartDrilldown'
import { collectTabFilters } from './exploreFilters'

describe('isDrillableChartType', () => {
  it('enables only the 6 supported chart types', () => {
    for (const t of ['barY', 'barX', 'pie', 'donut', 'cell', 'dot'] as const) {
      expect(isDrillableChartType(t)).toBe(true)
    }
    for (const t of ['lineY', 'areaY', 'histogram', 'boxplot', 'waterfall', 'heatmap', 'sankey', 'scatter-matrix', 'number', 'boolean', 'conditional', 'mermaid', 'table'] as const) {
      expect(isDrillableChartType(t)).toBe(false)
    }
  })
})

describe('drillCriteria', () => {
  const row = { region: 'North', status: 'paid', total: 42, day: 'Mon', hour: 9 }

  it('picks category (+ optional color) for barY and barX', () => {
    expect(drillCriteria('barY', row, { xColumn: 'region', yColumn: 'total' })).toEqual([
      { column: 'region', value: 'North' },
    ])
    expect(drillCriteria('barY', row, { xColumn: 'region', yColumn: 'total', colorColumn: 'status' })).toEqual([
      { column: 'region', value: 'North' },
      { column: 'status', value: 'paid' },
    ])
    expect(drillCriteria('barX', row, { xColumn: 'total', yColumn: 'region' })).toEqual([
      { column: 'region', value: 'North' },
    ])
    expect(drillCriteria('barX', row, { xColumn: 'total', yColumn: 'region', colorColumn: 'status' })).toEqual([
      { column: 'region', value: 'North' },
      { column: 'status', value: 'paid' },
    ])
  })

  it('picks slice category for pie and donut', () => {
    expect(drillCriteria('pie', row, { xColumn: 'region', yColumn: 'total' })).toEqual([
      { column: 'region', value: 'North' },
    ])
    expect(drillCriteria('donut', row, { xColumn: 'region', yColumn: 'total' })).toEqual([
      { column: 'region', value: 'North' },
    ])
  })

  it('picks both axes for cell and dot, deduplicating identical columns', () => {
    expect(drillCriteria('cell', row, { xColumn: 'day', yColumn: 'hour' })).toEqual([
      { column: 'day', value: 'Mon' },
      { column: 'hour', value: 9 },
    ])
    expect(drillCriteria('dot', row, { xColumn: 'hour', yColumn: 'total', colorColumn: 'region' })).toEqual([
      { column: 'hour', value: 9 },
      { column: 'total', value: 42 },
      { column: 'region', value: 'North' },
    ])
    expect(drillCriteria('dot', row, { xColumn: 'total', yColumn: 'total' })).toEqual([
      { column: 'total', value: 42 },
    ])
  })
})

describe('singleReadOnlyStatement', () => {
  it('strips trailing semicolon and preserves semicolons inside strings and comments', () => {
    expect(singleReadOnlyStatement("SELECT 'a;b' AS s FROM t; -- done")).toBe("SELECT 'a;b' AS s FROM t")
    expect(singleReadOnlyStatement('WITH c AS (SELECT 1 AS a) SELECT * FROM c;')).toBe('WITH c AS (SELECT 1 AS a) SELECT * FROM c')
    expect(singleReadOnlyStatement('SELECT $$x;y$$ AS s;')).toBe('SELECT $$x;y$$ AS s')
  })

  it('rejects empty, multi-statement, and write queries', () => {
    expect(singleReadOnlyStatement('')).toBeNull()
    expect(singleReadOnlyStatement('SELECT 1; SELECT 2')).toBeNull()
    expect(singleReadOnlyStatement('DELETE FROM orders RETURNING *')).toBeNull()
    expect(singleReadOnlyStatement('INSERT INTO t VALUES (1) RETURNING *')).toBeNull()
    expect(singleReadOnlyStatement('CREATE TABLE x AS SELECT 1')).toBeNull()
  })
})

describe('buildDrillSql', () => {
  it('wraps read-only SELECT and quotes values using params.ts rules', () => {
    const sql = buildDrillSql(
      'SELECT region, total FROM sales -- trailing comment',
      [{ column: 'region', value: "O'Brien" }],
      'duckdb',
    )
    expect(sql).toBe(
      `SELECT * FROM (\nSELECT region, total FROM sales -- trailing comment\n) AS _sqg_drill\nWHERE "region" = 'O''Brien'`,
    )
  })

  it('uses Postgres E-string escaping for backslashes on server connections', () => {
    const sql = buildDrillSql(
      'SELECT path, n FROM files;',
      [{ column: 'path', value: "a\\b'c" }],
      'postgres',
    )
    expect(sql).toBe(
      `SELECT * FROM (\nSELECT path, n FROM files\n) AS _sqg_drill\nWHERE "path" = E'a\\\\b''c'`,
    )
  })

  it('handles numbers, negative numbers, booleans, empty strings, NULLs, and quoted column names', () => {
    const sql = buildDrillSql(
      'SELECT * FROM t',
      [
        { column: 'a"b', value: -5 },
        { column: 'ratio', value: 1.5 },
        { column: 'ok', value: true },
        { column: 'note', value: '' },
        { column: 'empty', value: null },
      ],
      'duckdb',
    )
    expect(sql).toBe(
      `SELECT * FROM (\nSELECT * FROM t\n) AS _sqg_drill\nWHERE "a""b" = (-5) AND "ratio" = 1.5 AND "ok" = TRUE AND "note" = '' AND "empty" IS NULL`,
    )
  })

  it('rejects NUL bytes in values and refuses to wrap write queries', () => {
    expect(() => buildDrillSql('SELECT a FROM t', [{ column: 'a', value: 'bad\0val' }], 'duckdb')).toThrow(/zero byte/)
    expect(buildDrillSql('DELETE FROM t RETURNING a', [{ column: 'a', value: 'x' }], 'duckdb')).toBeNull()
  })
})

describe('formatDrillCriteria', () => {
  it('formats values and NULLs readably', () => {
    expect(formatDrillCriteria([{ column: 'region', value: 'North' }, { column: 'note', value: null }]))
      .toBe('region = North · note IS NULL')
  })
})

describe('matchDrillFilters', () => {
  const filters = collectTabFilters([
    { paneId: 'q1', sql: '-- param: region text\n-- param: year int\n-- param: active bool\nSELECT @region, @year, @active' },
  ])

  it('matches clicked columns with the same name as tab filters', () => {
    expect(matchDrillFilters([{ column: 'region', value: 'North' }], filters)).toEqual([
      { name: 'region', value: 'North' },
    ])
    expect(
      matchDrillFilters(
        [{ column: 'region', value: 'North' }, { column: 'year', value: 2026 }, { column: 'other', value: 'x' }],
        filters,
      ),
    ).toEqual([
      { name: 'region', value: 'North' },
      { name: 'year', value: '2026' },
    ])
  })

  it('returns empty when no column matches, or value is NULL or rejected by type', () => {
    expect(matchDrillFilters([{ column: 'city', value: 'NYC' }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'region', value: null }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'region', value: undefined }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'region', value: '' }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'year', value: 'not-an-int' }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'year', value: 2.5 }], filters)).toEqual([])
    expect(matchDrillFilters([{ column: 'active', value: 'maybe' }], filters)).toEqual([])
  })

  it('skips NULL or type-rejected criteria while keeping valid matches on multi-column marks', () => {
    expect(
      matchDrillFilters(
        [{ column: 'region', value: 'North' }, { column: 'year', value: null }, { column: 'active', value: 'nope' }],
        filters,
      ),
    ).toEqual([{ name: 'region', value: 'North' }])
  })
})

describe('wireDrillMarks', () => {
  it('supports click, Enter/Space activation, and arrow navigation', () => {
    const ns = 'http://www.w3.org/2000/svg'
    const g = document.createElementNS(ns, 'g')
    const r1 = document.createElementNS(ns, 'rect')
    const r2 = document.createElementNS(ns, 'rect')
    g.append(r1, r2)
    document.body.appendChild(g)

    const onSelect = vi.fn()
    wireDrillMarks(
      g,
      [
        { el: r1, row: { region: 'North', total: 10 } },
        { el: r2, row: { region: 'South', total: 20 } },
      ],
      'barY',
      { xColumn: 'region', yColumn: 'total' },
      onSelect,
    )

    expect(r1.getAttribute('role')).toBe('button')
    expect(r1.getAttribute('tabindex')).toBe('0')
    expect(r1.getAttribute('aria-label')).toBe('region = North')
    expect(r2.getAttribute('tabindex')).toBe('0')

    r1.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: 50, clientY: 60 }))
    expect(onSelect).toHaveBeenLastCalledWith(expect.objectContaining({
      criteria: [{ column: 'region', value: 'North' }],
      clientX: 50,
      clientY: 60,
      anchorEl: r1,
    }))

    r1.focus()
    r1.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    expect(document.activeElement).toBe(r2)

    r2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    expect(onSelect).toHaveBeenLastCalledWith(expect.objectContaining({
      criteria: [{ column: 'region', value: 'South' }],
      anchorEl: r2,
    }))

    g.remove()
  })

  it('uses roving tabindex when there are more than 50 marks', () => {
    const ns = 'http://www.w3.org/2000/svg'
    const g = document.createElementNS(ns, 'g')
    const items = Array.from({ length: 60 }, (_, i) => {
      const c = document.createElementNS(ns, 'circle')
      g.appendChild(c)
      return { el: c, row: { x: i, y: i * 2 } }
    })
    document.body.appendChild(g)

    wireDrillMarks(g, items, 'dot', { xColumn: 'x', yColumn: 'y' }, vi.fn())
    expect(items[0].el.getAttribute('tabindex')).toBe('0')
    expect(items[1].el.getAttribute('tabindex')).toBe('-1')

    items[0].el.focus()
    items[0].el.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    expect(items[0].el.getAttribute('tabindex')).toBe('-1')
    expect(items[1].el.getAttribute('tabindex')).toBe('0')
    expect(document.activeElement).toBe(items[1].el)

    g.remove()
  })
})
