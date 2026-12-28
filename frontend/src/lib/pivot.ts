import { classifyColumnType } from './columnType'
import { compareCellValues, formatCellText, type SortDir } from './resultsTable'

export type PivotAgg = 'count' | 'sum' | 'avg' | 'min' | 'max'

export const PIVOT_AGGS: readonly PivotAgg[] = ['count', 'sum', 'avg', 'min', 'max']

export const MAX_PIVOT_COLUMNS = 50

export const OTHER_COLUMN_KEY = '\0other'
const NULL_VALUE_KEY = '\0null'
const SINGLE_VALUE_COL_KEY = '__value__'

export interface PivotSort {
  /** 'row:<index>', 'col:<columnKey>', or 'total'. */
  target: string
  dir: SortDir
}

export interface PivotConfig {
  enabled: boolean
  initialized: boolean
  rows: string[]
  column: string
  value: string
  agg: PivotAgg
  showTotals: boolean
  sort: PivotSort | null
}

export type PivotCellValue = number | string | boolean | Date | null

export interface PivotColumnHeader {
  key: string
  label: string
  isNull: boolean
  isOther: boolean
  rawValue: unknown
}

export interface PivotRowData {
  key: string
  rowValues: unknown[]
  cells: PivotCellValue[]
  total: PivotCellValue
}

export interface PivotResult {
  rowFields: string[]
  columnField: string
  valueField: string
  agg: PivotAgg
  valueColumns: PivotColumnHeader[]
  rows: PivotRowData[]
  columnTotals: PivotCellValue[]
  grandTotal: PivotCellValue
  totalDistinctColumns: number
  omittedColumnCount: number
  columnsCapped: boolean
}

export function createPivotConfig(): PivotConfig {
  return {
    enabled: false,
    initialized: false,
    rows: [],
    column: '',
    value: '',
    agg: 'count',
    showTotals: true,
    sort: null,
  }
}

function isNumericCategory(columnType: string | undefined): boolean {
  const cat = classifyColumnType(columnType).category
  return cat === 'int' || cat === 'float'
}

/** Pick sensible default row/column/value/agg fields for a result schema. */
export function defaultPivotFields(
  columns: readonly string[],
  columnTypes?: readonly string[],
): Pick<PivotConfig, 'rows' | 'column' | 'value' | 'agg'> {
  if (!columns.length) {
    return { rows: [], column: '', value: '', agg: 'count' }
  }

  const numericCols: string[] = []
  const dimCols: string[] = []
  columns.forEach((col, i) => {
    if (isNumericCategory(columnTypes?.[i])) numericCols.push(col)
    else dimCols.push(col)
  })

  const rowField = dimCols[0] ?? columns[0]
  const colField = dimCols.find((c) => c !== rowField) ?? ''
  const valueField = numericCols.find((c) => c !== rowField && c !== colField) ?? numericCols[0] ?? ''
  const agg: PivotAgg = valueField ? 'sum' : 'count'

  return {
    rows: rowField ? [rowField] : [],
    column: colField,
    value: valueField,
    agg,
  }
}

/** Pick a preferred numeric column (falling back to any column) when switching from count(*) to sum/avg/min/max. */
export function pickDefaultValueColumn(
  columns: readonly string[],
  columnTypes?: readonly string[],
  exclude?: readonly string[],
): string {
  if (!columns.length) return ''
  const excluded = new Set(exclude ?? [])
  const numericPreferred = columns.find((c, i) => !excluded.has(c) && isNumericCategory(columnTypes?.[i]))
  if (numericPreferred) return numericPreferred
  const anyNumeric = columns.find((_, i) => isNumericCategory(columnTypes?.[i]))
  if (anyNumeric) return anyNumeric
  const nonExcluded = columns.find((c) => !excluded.has(c))
  return nonExcluded ?? columns[0]
}

/** Reconcile a PivotConfig against the current columns, initializing defaults on first open or schema reset. */
export function reconcilePivotConfig(
  config: PivotConfig,
  columns: readonly string[],
  columnTypes?: readonly string[],
): void {
  const colSet = new Set(columns)
  const hadSelection = config.rows.length > 0 || config.column !== '' || config.value !== ''
  const validRows = config.rows.filter((c) => colSet.has(c))
  const validColumn = config.column && colSet.has(config.column) ? config.column : ''
  const validValue = config.value && colSet.has(config.value) ? config.value : ''

  const allVanished = hadSelection && validRows.length === 0 && !validColumn && !validValue
  if (!config.initialized || allVanished) {
    if (columns.length > 0) {
      const defaults = defaultPivotFields(columns, columnTypes)
      config.rows = defaults.rows
      config.column = defaults.column
      config.value = defaults.value
      config.agg = defaults.agg
      config.sort = null
      config.initialized = true
    } else {
      config.rows = []
      config.column = ''
      config.value = ''
      config.sort = null
    }
    return
  }

  // Keep valid user selections, dropping columns that no longer exist.
  if (validRows.length !== config.rows.length) {
    config.rows = validRows
    config.sort = null
  }
  if (validColumn !== config.column) {
    config.column = validColumn
    config.sort = null
  }
  if (validValue !== config.value) {
    config.value = validValue
    if (!config.value && config.agg !== 'count') {
      config.value = pickDefaultValueColumn(columns, columnTypes, [...config.rows, config.column].filter(Boolean))
    }
  }
}

export function nextPivotSort(current: PivotSort | null, target: string): PivotSort | null {
  if (!current || current.target !== target) return { target, dir: 'asc' }
  if (current.dir === 'asc') return { target, dir: 'desc' }
  return null
}

function toNumeric(v: unknown): number | null {
  if (typeof v === 'number') return Number.isFinite(v) ? v : null
  if (typeof v === 'bigint') {
    const n = Number(v)
    return Number.isFinite(n) ? n : null
  }
  if (typeof v === 'string') {
    const trimmed = v.trim()
    if (!trimmed) return null
    const n = Number(trimmed)
    return Number.isFinite(n) ? n : null
  }
  return null
}

function columnValueKey(v: unknown): string {
  if (v === null || v === undefined) return NULL_VALUE_KEY
  return `v:${formatCellText(v)}`
}

function rowValuesKey(values: unknown[]): string {
  return JSON.stringify(values.map((v) => (v === null || v === undefined ? null : formatCellText(v))))
}

interface BucketAcc {
  count: number
  sum: number
  numericCount: number
  hasMinMax: boolean
  min: unknown
  max: unknown
}

function createAcc(): BucketAcc {
  return { count: 0, sum: 0, numericCount: 0, hasMinMax: false, min: null, max: null }
}

function updateAcc(
  acc: BucketAcc,
  row: Record<string, unknown>,
  valueField: string,
  agg: PivotAgg,
  valueColType: string | undefined,
): void {
  if (agg === 'count') {
    if (!valueField) {
      acc.count += 1
    } else {
      const v = row[valueField]
      if (v !== null && v !== undefined) acc.count += 1
    }
    return
  }

  if (!valueField) return
  const v = row[valueField]
  if (v === null || v === undefined) return

  if (agg === 'sum' || agg === 'avg') {
    const n = toNumeric(v)
    if (n !== null) {
      acc.sum += n
      acc.numericCount += 1
    }
    return
  }

  // min / max
  if (!acc.hasMinMax) {
    acc.hasMinMax = true
    acc.min = v
    acc.max = v
    return
  }
  if (compareCellValues(v, acc.min, valueColType, 'asc') < 0) acc.min = v
  if (compareCellValues(v, acc.max, valueColType, 'asc') > 0) acc.max = v
}

function finalizeAcc(acc: BucketAcc | undefined, agg: PivotAgg): PivotCellValue {
  if (agg === 'count') return acc ? acc.count : 0
  if (!acc) return null
  if (agg === 'sum') return acc.numericCount > 0 ? acc.sum : null
  if (agg === 'avg') return acc.numericCount > 0 ? acc.sum / acc.numericCount : null
  if (agg === 'min') return acc.hasMinMax ? (acc.min as PivotCellValue) : null
  return acc.hasMinMax ? (acc.max as PivotCellValue) : null
}

function comparePivotCellValues(
  a: PivotCellValue,
  b: PivotCellValue,
  agg: PivotAgg,
  valueColType: string | undefined,
  dir: SortDir,
): number {
  if (agg === 'count' || agg === 'sum' || agg === 'avg') {
    return compareCellValues(a, b, 'DOUBLE', dir)
  }
  return compareCellValues(a, b, valueColType, dir)
}

/** Format an aggregated pivot value as plain text (never HTML). Empty/null returns ''. */
export function formatPivotValue(value: PivotCellValue, agg: PivotAgg): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) return ''
    if (Number.isInteger(value)) return String(value)
    if (agg === 'avg') {
      const abs = Math.abs(value)
      if (abs >= 0.001 && abs < 1e9) return String(Number(value.toFixed(4)))
      return String(Number(value.toPrecision(6)))
    }
    if (agg === 'sum') {
      return Math.abs(value) >= 1e12 ? String(value) : String(Number(value.toPrecision(12)))
    }
    return String(value)
  }
  return formatCellText(value)
}

/**
 * Compute a client-side pivot table over the provided rows.
 * Distinct pivot column values are capped at `maxColumns` (default 50), grouping overflow into "Other".
 */
export function buildPivotTable(
  rows: readonly Record<string, unknown>[],
  columns: readonly string[],
  columnTypes: readonly string[] | undefined,
  config: Pick<PivotConfig, 'rows' | 'column' | 'value' | 'agg' | 'sort'>,
  maxColumns: number = MAX_PIVOT_COLUMNS,
): PivotResult {
  const colSet = new Set(columns)
  const rowFields = config.rows.filter((c) => colSet.has(c))
  const columnField = config.column && colSet.has(config.column) ? config.column : ''
  const valueField = config.value && colSet.has(config.value) ? config.value : ''
  const agg = config.agg
  const cap = Math.max(1, maxColumns)

  const colTypeOf = (name: string): string | undefined => {
    const idx = columns.indexOf(name)
    return idx >= 0 ? columnTypes?.[idx] : undefined
  }
  const rowColTypes = rowFields.map(colTypeOf)
  const colFieldType = columnField ? colTypeOf(columnField) : undefined
  const valueColType = valueField ? colTypeOf(valueField) : undefined

  // 1. Discover & cap distinct pivot column values
  let valueColumns: PivotColumnHeader[] = []
  let totalDistinctColumns = 0
  let omittedColumnCount = 0
  let columnsCapped = false
  let keptColKeys: Set<string> | null = null

  if (columnField) {
    const distinct = new Map<string, { header: PivotColumnHeader; count: number }>()
    for (const row of rows) {
      const raw = row[columnField]
      const key = columnValueKey(raw)
      const existing = distinct.get(key)
      if (existing) {
        existing.count += 1
      } else {
        const isNull = raw === null || raw === undefined
        distinct.set(key, {
          header: {
            key,
            label: formatCellText(raw),
            isNull,
            isOther: false,
            rawValue: isNull ? null : raw,
          },
          count: 1,
        })
      }
    }

    totalDistinctColumns = distinct.size
    const entries = Array.from(distinct.values())

    if (totalDistinctColumns <= cap) {
      entries.sort((a, b) => compareCellValues(a.header.rawValue, b.header.rawValue, colFieldType, 'asc'))
      valueColumns = entries.map((e) => e.header)
    } else {
      columnsCapped = true
      omittedColumnCount = totalDistinctColumns - cap
      // Keep the most frequent column values (ties broken by natural sort order), then display in natural order.
      entries.sort((a, b) => {
        if (b.count !== a.count) return b.count - a.count
        return compareCellValues(a.header.rawValue, b.header.rawValue, colFieldType, 'asc')
      })
      const kept = entries.slice(0, cap)
      kept.sort((a, b) => compareCellValues(a.header.rawValue, b.header.rawValue, colFieldType, 'asc'))
      keptColKeys = new Set(kept.map((e) => e.header.key))
      valueColumns = [
        ...kept.map((e) => e.header),
        {
          key: OTHER_COLUMN_KEY,
          label: 'Other',
          isNull: false,
          isOther: true,
          rawValue: null,
        },
      ]
    }
  } else {
    valueColumns = [
      {
        key: SINGLE_VALUE_COL_KEY,
        label: valueField ? `${agg}(${valueField})` : `${agg}(*)`,
        isNull: false,
        isOther: false,
        rawValue: null,
      },
    ]
  }

  if (rows.length === 0) {
    return {
      rowFields,
      columnField,
      valueField,
      agg,
      valueColumns,
      rows: [],
      columnTotals: valueColumns.map(() => finalizeAcc(undefined, agg)),
      grandTotal: finalizeAcc(undefined, agg),
      totalDistinctColumns,
      omittedColumnCount,
      columnsCapped,
    }
  }

  // 2. Aggregate rows into (rowKey, colKey) buckets + row totals + column totals + grand total
  const colIndexByKey = new Map<string, number>()
  valueColumns.forEach((c, idx) => colIndexByKey.set(c.key, idx))

  interface RowGroup {
    key: string
    rowValues: unknown[]
    buckets: (BucketAcc | undefined)[]
    totalAcc: BucketAcc
  }

  const rowGroups = new Map<string, RowGroup>()
  const colTotalAccs: (BucketAcc | undefined)[] = new Array(valueColumns.length).fill(undefined)
  const grandTotalAcc = createAcc()

  for (const row of rows) {
    const rVals = rowFields.map((f) => row[f])
    const rKey = rowValuesKey(rVals)
    let group = rowGroups.get(rKey)
    if (!group) {
      group = {
        key: rKey,
        rowValues: rVals,
        buckets: new Array(valueColumns.length).fill(undefined),
        totalAcc: createAcc(),
      }
      rowGroups.set(rKey, group)
    }

    let cKey = SINGLE_VALUE_COL_KEY
    if (columnField) {
      const rawKey = columnValueKey(row[columnField])
      cKey = keptColKeys && !keptColKeys.has(rawKey) ? OTHER_COLUMN_KEY : rawKey
    }
    const cIdx = colIndexByKey.get(cKey)
    if (cIdx !== undefined) {
      let cellAcc = group.buckets[cIdx]
      if (!cellAcc) {
        cellAcc = createAcc()
        group.buckets[cIdx] = cellAcc
      }
      updateAcc(cellAcc, row, valueField, agg, valueColType)

      let colAcc = colTotalAccs[cIdx]
      if (!colAcc) {
        colAcc = createAcc()
        colTotalAccs[cIdx] = colAcc
      }
      updateAcc(colAcc, row, valueField, agg, valueColType)
    }

    updateAcc(group.totalAcc, row, valueField, agg, valueColType)
    updateAcc(grandTotalAcc, row, valueField, agg, valueColType)
  }

  // 3. Finalize pivot rows
  const outRows: PivotRowData[] = Array.from(rowGroups.values()).map((g) => ({
    key: g.key,
    rowValues: g.rowValues,
    cells: g.buckets.map((acc) => finalizeAcc(acc, agg)),
    total: finalizeAcc(g.totalAcc, agg),
  }))

  // 4. Sort pivot rows
  const compareRowFieldsAsc = (a: PivotRowData, b: PivotRowData): number => {
    for (let i = 0; i < rowFields.length; i++) {
      const cmp = compareCellValues(a.rowValues[i], b.rowValues[i], rowColTypes[i], 'asc')
      if (cmp !== 0) return cmp
    }
    return 0
  }

  const sort = config.sort
  if (sort) {
    if (sort.target.startsWith('row:')) {
      const idx = Number(sort.target.slice(4))
      if (Number.isInteger(idx) && idx >= 0 && idx < rowFields.length) {
        outRows.sort((a, b) => {
          const cmp = compareCellValues(a.rowValues[idx], b.rowValues[idx], rowColTypes[idx], sort.dir)
          return cmp !== 0 ? cmp : compareRowFieldsAsc(a, b)
        })
      } else {
        outRows.sort(compareRowFieldsAsc)
      }
    } else if (sort.target === 'total') {
      outRows.sort((a, b) => {
        const cmp = comparePivotCellValues(a.total, b.total, agg, valueColType, sort.dir)
        return cmp !== 0 ? cmp : compareRowFieldsAsc(a, b)
      })
    } else if (sort.target.startsWith('col:')) {
      const cIdx = colIndexByKey.get(sort.target.slice(4))
      if (cIdx !== undefined) {
        outRows.sort((a, b) => {
          const cmp = comparePivotCellValues(a.cells[cIdx], b.cells[cIdx], agg, valueColType, sort.dir)
          return cmp !== 0 ? cmp : compareRowFieldsAsc(a, b)
        })
      } else {
        outRows.sort(compareRowFieldsAsc)
      }
    } else {
      outRows.sort(compareRowFieldsAsc)
    }
  } else {
    outRows.sort(compareRowFieldsAsc)
  }

  return {
    rowFields,
    columnField,
    valueField,
    agg,
    valueColumns,
    rows: outRows,
    columnTotals: colTotalAccs.map((acc) => finalizeAcc(acc, agg)),
    grandTotal: finalizeAcc(grandTotalAcc, agg),
    totalDistinctColumns,
    omittedColumnCount,
    columnsCapped,
  }
}

function quoteIdent(name: string): string {
  return `"${name.replace(/"/g, '""')}"`
}

function indentLines(text: string, prefix = '  '): string {
  return text
    .split('\n')
    .map((line) => (line.length ? prefix + line : ''))
    .join('\n')
}

function cleanSourceSql(sql: string | undefined): string {
  if (!sql) return ''
  return sql.trim().replace(/;+\s*$/, '').trim()
}

/**
 * Generate a runnable DuckDB PIVOT (or GROUP BY when no column field is picked) SQL statement
 * over the user's query for full-dataset pivoting. Never mutates or rewrites the user's query.
 */
export function buildDuckDbPivotSql(
  config: Pick<PivotConfig, 'rows' | 'column' | 'value' | 'agg'>,
  sourceSql?: string,
): string {
  const cleaned = cleanSourceSql(sourceSql)
  const ctePrefix = cleaned ? `WITH _pivot_src AS (\n${indentLines(cleaned)}\n)\n` : ''
  const srcName = cleaned ? '_pivot_src' : 'your_table'

  const aggExpr = config.value
    ? `${config.agg}(${quoteIdent(config.value)})`
    : 'count(*)'

  if (config.column) {
    const colIdent = quoteIdent(config.column)
    if (config.rows.length > 0) {
      const groupList = config.rows.map(quoteIdent).join(', ')
      return [
        `${ctePrefix}PIVOT ${srcName}`,
        `ON ${colIdent}`,
        `USING ${aggExpr}`,
        `GROUP BY ${groupList}`,
        `ORDER BY ${groupList};`,
      ].join('\n')
    }
    // Without GROUP BY, DuckDB PIVOT groups by all remaining columns in the source.
    // Project only the ON and value columns so the result is a single summary row.
    const needed = [config.column]
    if (config.value && config.value !== config.column) needed.push(config.value)
    const proj = needed.map(quoteIdent).join(', ')
    return [
      `${ctePrefix}PIVOT (`,
      `  SELECT ${proj}`,
      `  FROM ${srcName}`,
      `)`,
      `ON ${colIdent}`,
      `USING ${aggExpr};`,
    ].join('\n')
  }

  // No column field selected: emit a clean DuckDB GROUP BY aggregation.
  const alias = quoteIdent(config.value ? `${config.agg}_${config.value}` : `${config.agg}_rows`)
  if (config.rows.length > 0) {
    const selectCols = [...config.rows.map(quoteIdent), `${aggExpr} AS ${alias}`]
    const groupList = config.rows.map(quoteIdent).join(', ')
    return [
      `${ctePrefix}SELECT`,
      ...selectCols.map((c, i) => `  ${c}${i < selectCols.length - 1 ? ',' : ''}`),
      `FROM ${srcName}`,
      `GROUP BY ${groupList}`,
      `ORDER BY ${groupList};`,
    ].join('\n')
  }

  return [
    `${ctePrefix}SELECT ${aggExpr} AS ${alias}`,
    `FROM ${srcName};`,
  ].join('\n')
}
