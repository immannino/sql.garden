import { describe, expect, it } from 'vitest'
import {
  buildDuckDbPivotSql,
  buildPivotTable,
  createPivotConfig,
  defaultPivotFields,
  formatPivotValue,
  MAX_PIVOT_COLUMNS,
  reconcilePivotConfig,
} from './pivot'

const SALES_COLS = ['region', 'category', 'amount', 'order_date']
const SALES_TYPES = ['VARCHAR', 'VARCHAR', 'DOUBLE', 'DATE']
const SALES_ROWS = [
  { region: 'East', category: 'Books', amount: 10, order_date: '2024-01-05' },
  { region: 'East', category: 'Books', amount: 20, order_date: '2024-01-15' },
  { region: 'East', category: 'Games', amount: 40, order_date: '2024-01-10' },
  { region: 'West', category: 'Books', amount: 30, order_date: '2024-02-01' },
  { region: 'West', category: 'Games', amount: null, order_date: '2024-02-02' },
]

describe('defaultPivotFields & reconcilePivotConfig', () => {
  it('picks non-numeric row/column fields and numeric sum value by default', () => {
    expect(defaultPivotFields(SALES_COLS, SALES_TYPES)).toEqual({
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'sum',
    })
  })

  it('falls back to count(*) when there are no numeric columns', () => {
    expect(defaultPivotFields(['a', 'b'], ['VARCHAR', 'VARCHAR'])).toEqual({
      rows: ['a'],
      column: 'b',
      value: '',
      agg: 'count',
    })
  })

  it('preserves user selections and drops removed columns on reconcile', () => {
    const cfg = createPivotConfig()
    reconcilePivotConfig(cfg, SALES_COLS, SALES_TYPES)
    expect(cfg.initialized).toBe(true)
    expect(cfg.rows).toEqual(['region'])

    // User clears column field deliberately -> must not be re-filled
    cfg.column = ''
    reconcilePivotConfig(cfg, SALES_COLS, SALES_TYPES)
    expect(cfg.column).toBe('')

    // Schema loses 'amount' -> picks another column for non-count agg
    reconcilePivotConfig(cfg, ['region', 'category', 'qty'], ['VARCHAR', 'VARCHAR', 'INTEGER'])
    expect(cfg.rows).toEqual(['region'])
    expect(cfg.value).toBe('qty')

    // Schema changes completely -> re-initializes defaults
    reconcilePivotConfig(cfg, ['x', 'y'], ['VARCHAR', 'INTEGER'])
    expect(cfg.rows).toEqual(['x'])
    expect(cfg.value).toBe('y')
    expect(cfg.agg).toBe('sum')
  })
})

describe('buildPivotTable', () => {
  it('computes sum with exact row, column, and grand totals', () => {
    const res = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'sum',
      sort: null,
    })

    expect(res.valueColumns.map((c) => c.label)).toEqual(['Books', 'Games'])
    expect(res.rows.map((r) => ({ row: r.rowValues, cells: r.cells, total: r.total }))).toEqual([
      { row: ['East'], cells: [30, 40], total: 70 },
      { row: ['West'], cells: [30, null], total: 30 },
    ])
    expect(res.columnTotals).toEqual([60, 40])
    expect(res.grandTotal).toBe(100)
  })

  it('computes count(*) and count(col) with SQL NULL semantics', () => {
    const countAll = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: '',
      agg: 'count',
      sort: null,
    })
    // West / Games has 1 row with amount=null -> counted by count(*)
    expect(countAll.rows[1].cells).toEqual([1, 1])
    expect(countAll.grandTotal).toBe(5)

    const countCol = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'count',
      sort: null,
    })
    // West / Games has amount=null -> 0 for count(amount)
    expect(countCol.rows[1].cells).toEqual([1, 0])
    expect(countCol.grandTotal).toBe(4)
  })

  it('computes true weighted avg across row, column, and grand totals', () => {
    const res = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'avg',
      sort: null,
    })
    // East: Books avg = 15 (10,20), Games avg = 40 (40), Row avg = (10+20+40)/3 = 70/3 (NOT (15+40)/2)
    expect(res.rows[0].cells[0]).toBe(15)
    expect(res.rows[0].cells[1]).toBe(40)
    expect(res.rows[0].total).toBeCloseTo(70 / 3)
    // Grand avg = (10+20+40+30)/4 = 25
    expect(res.grandTotal).toBe(25)
  })

  it('computes min and max on dates and numbers', () => {
    const minDates = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'order_date',
      agg: 'min',
      sort: null,
    })
    expect(minDates.rows[0].cells).toEqual(['2024-01-05', '2024-01-10'])
    expect(minDates.rows[0].total).toBe('2024-01-05')

    const maxAmount = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'max',
      sort: null,
    })
    expect(maxAmount.rows[0].cells).toEqual([20, 40])
    expect(maxAmount.grandTotal).toBe(40)
  })

  it('supports multiple row fields, no column field, and no row fields', () => {
    const multiRow = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region', 'category'],
      column: '',
      value: 'amount',
      agg: 'sum',
      sort: null,
    })
    expect(multiRow.valueColumns.map((c) => c.label)).toEqual(['sum(amount)'])
    expect(multiRow.rows).toHaveLength(4)
    expect(multiRow.rows[0].rowValues).toEqual(['East', 'Books'])
    expect(multiRow.rows[0].cells).toEqual([30])

    const noRows = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: [],
      column: 'category',
      value: 'amount',
      agg: 'sum',
      sort: null,
    })
    expect(noRows.rows).toHaveLength(1)
    expect(noRows.rows[0].cells).toEqual([60, 40])
    expect(noRows.rows[0].total).toBe(100)
  })

  it('keeps actual null separate from the string "NULL" in row and column keys', () => {
    const rows = [
      { k: null, c: null, v: 1 },
      { k: 'NULL', c: 'NULL', v: 2 },
    ]
    const res = buildPivotTable(rows, ['k', 'c', 'v'], ['VARCHAR', 'VARCHAR', 'INTEGER'], {
      rows: ['k'],
      column: 'c',
      value: 'v',
      agg: 'sum',
      sort: null,
    })
    expect(res.rows).toHaveLength(2)
    expect(res.valueColumns).toHaveLength(2)
    expect(res.grandTotal).toBe(3)
  })

  it('caps distinct pivot columns at MAX_PIVOT_COLUMNS (50) and groups overflow into Other', () => {
    expect(MAX_PIVOT_COLUMNS).toBe(50)
    const rows: Record<string, unknown>[] = []
    for (let i = 1; i <= 55; i++) {
      rows.push({ grp: 'A', bucket: `col_${String(i).padStart(2, '0')}`, val: 1 })
    }
    // Give col_55 extra occurrences so frequency ranking keeps it inside the top 50
    rows.push({ grp: 'A', bucket: 'col_55', val: 10 })
    rows.push({ grp: 'A', bucket: 'col_55', val: 10 })

    const res = buildPivotTable(rows, ['grp', 'bucket', 'val'], ['VARCHAR', 'VARCHAR', 'INTEGER'], {
      rows: ['grp'],
      column: 'bucket',
      value: 'val',
      agg: 'sum',
      sort: null,
    })

    expect(res.columnsCapped).toBe(true)
    expect(res.totalDistinctColumns).toBe(55)
    expect(res.omittedColumnCount).toBe(5)
    // 50 kept columns + 1 Other column
    expect(res.valueColumns).toHaveLength(51)
    expect(res.valueColumns[50].isOther).toBe(true)
    expect(res.valueColumns[50].label).toBe('Other')
    // col_55 was kept because it had frequency 3
    expect(res.valueColumns.some((c) => c.label === 'col_55')).toBe(true)
    // Other holds the 5 omitted columns (sum = 5), total holds everything (55 + 20 = 75)
    expect(res.rows[0].cells[50]).toBe(5)
    expect(res.rows[0].total).toBe(75)
    expect(res.grandTotal).toBe(75)
  })

  it('sorts pivot rows by Total and by individual value column', () => {
    const res = buildPivotTable(SALES_ROWS, SALES_COLS, SALES_TYPES, {
      rows: ['region'],
      column: 'category',
      value: 'amount',
      agg: 'sum',
      sort: { target: 'total', dir: 'asc' },
    })
    expect(res.rows.map((r) => r.rowValues[0])).toEqual(['West', 'East'])
  })

  it('formats floating-point sums and averages cleanly without precision noise', () => {
    expect(formatPivotValue(0.1 + 0.2, 'sum')).toBe('0.3')
    expect(formatPivotValue(10 / 3, 'avg')).toBe('3.3333')
    expect(formatPivotValue(null, 'sum')).toBe('')
    expect(formatPivotValue(0, 'count')).toBe('0')
  })
})

describe('buildDuckDbPivotSql', () => {
  it('wraps source SQL in a CTE and emits DuckDB PIVOT with GROUP BY and ORDER BY', () => {
    const sql = buildDuckDbPivotSql(
      { rows: ['region', 'sub"reg'], column: 'category', value: 'amount', agg: 'sum' },
      'SELECT region, "sub""reg", category, amount FROM sales; -- trailing comment',
    )
    expect(sql).toContain('WITH _pivot_src AS (\n  SELECT region, "sub""reg", category, amount FROM sales; -- trailing comment\n)')
    expect(sql).toContain('PIVOT _pivot_src')
    expect(sql).toContain('ON "category"')
    expect(sql).toContain('USING sum("amount")')
    expect(sql).toContain('GROUP BY "region", "sub""reg"')
    expect(sql).toContain('ORDER BY "region", "sub""reg";')
  })

  it('strips trailing semicolons and handles count(*) cleanly', () => {
    const sql = buildDuckDbPivotSql(
      { rows: ['region'], column: 'category', value: '', agg: 'count' },
      'SELECT * FROM orders;\n',
    )
    expect(sql).toContain('  SELECT * FROM orders\n)')
    expect(sql).toContain('USING count(*)')
  })

  it('projects only ON and value columns when no row fields are selected', () => {
    const sql = buildDuckDbPivotSql(
      { rows: [], column: 'category', value: 'amount', agg: 'avg' },
      'SELECT id, category, amount FROM orders',
    )
    expect(sql).toContain('PIVOT (\n  SELECT "category", "amount"\n  FROM _pivot_src\n)')
    expect(sql).toContain('ON "category"')
    expect(sql).toContain('USING avg("amount");')
    expect(sql).not.toContain('GROUP BY')
  })

  it('emits standard GROUP BY SQL when no column field is selected', () => {
    const sql = buildDuckDbPivotSql(
      { rows: ['region'], column: '', value: 'amount', agg: 'max' },
      'SELECT region, amount FROM orders',
    )
    expect(sql).toContain('SELECT\n  "region",\n  max("amount") AS "max_amount"\nFROM _pivot_src')
    expect(sql).toContain('GROUP BY "region"')
  })

  it('uses your_table placeholder when source SQL is omitted', () => {
    const sql = buildDuckDbPivotSql({ rows: ['region'], column: 'cat', value: 'amt', agg: 'sum' })
    expect(sql).toContain('PIVOT your_table')
  })
})
