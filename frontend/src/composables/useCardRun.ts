// Shared single-card execution path used by Document view blocks and
// "Run all in order" so every query, chart and test goes through the exact same
// binding, server-table, template-lock and read-only checks as canvas cards.
import { connectionKey } from '../lib/connection'
import { isReadOnly } from '../lib/sqlText'
import { boundSql } from './useParams'
import { useDuckDB } from './useDuckDB'
import { useQueryResults } from './useQueryResults'
import { useChartResults } from './useChartResults'
import { markStale } from './useRunAll'
import { fillServerTable, isServerTable, readsTable } from './useServerTables'
import { useSchemaStore, type ChartNode, type QueryNode, type TestNode, type TestOperator } from '../stores/schema'

export interface CardRunOutcome {
  ok: boolean
  error?: string
  passed?: boolean
}

function compareTest(actual: number, op: TestOperator, expected: number): boolean {
  if (op === '==') return actual === expected
  if (op === '>=') return actual >= expected
  if (op === '<=') return actual <= expected
  if (op === '>')  return actual > expected
  return actual < expected
}

export function evaluateTestRows(node: TestNode, rows: Record<string, unknown>[]): boolean {
  const mode = node.assertionMode
  const op = node.operator ?? '=='
  const exp = node.expectedValue ?? 0
  if (mode === 'no_rows') return rows.length === 0
  if (mode === 'scalar_equals') {
    if (!rows.length) return false
    const raw = Object.values(rows[0])[0]
    const actual = Number(raw)
    if (Number.isNaN(actual)) return false
    return compareTest(actual, op, exp)
  }
  return compareTest(rows.length, op, exp)
}

export function useCardRun() {
  const schemaStore = useSchemaStore()
  const { query, queryPreview, exec } = useDuckDB()
  const { setResult } = useQueryResults()
  const { setChartResult } = useChartResults()

  function serverTableReaders(card: QueryNode): string[] {
    return schemaStore.nodes
      .filter((n) => {
        if (n.id === card.id) return false
        if (n.kind !== 'query' && n.kind !== 'test' && !(n.kind === 'chart' && !n.sourceId)) return false
        return !(n.connection && !n.connection.schema) && readsTable(n.sql, card.name)
      })
      .map((n) => n.id)
  }

  /** Runs a query card through the same path as QueryCard's Run button. */
  async function runQueryCard(node: QueryNode, sqlOverride?: string): Promise<CardRunOutcome> {
    const sql = (sqlOverride ?? node.sql).trim()
    if (!sql) return { ok: true }
    if (sqlOverride !== undefined && sqlOverride !== node.sql) {
      schemaStore.updateQuerySql(node.id, sql)
    }

    setResult(node.id, { columns: [], rows: [], error: null, isRunning: true })
    try {
      let result
      if (isServerTable(node)) {
        const started = performance.now()
        await fillServerTable({ ...node, sql }, true)
        result = await queryPreview(`SELECT * FROM "${node.name.replace(/"/g, '""')}"`)
        result = { ...result, durationMs: performance.now() - started }
        markStale(serverTableReaders(node))
      } else {
        const bound = boundSql(node, sql)
        result = await queryPreview(bound, undefined, node.connection)
        if (node.isView && !node.connection && isReadOnly(sql)) {
          await exec(`CREATE OR REPLACE VIEW "${node.name.replace(/"/g, '""')}" AS ${bound}`)
        }
      }
      setResult(node.id, {
        columns: result.columns,
        columnTypes: result.columnTypes,
        rows: result.rows,
        totalRows: result.rowCount,
        more: result.more,
        durationMs: result.durationMs,
        truncated: result.truncated,
        error: null,
        isRunning: false,
      })
      schemaStore.pushQueryHistory(node.id, sql)
      return { ok: true }
    } catch (err) {
      const error = err instanceof Error ? err.message : String(err)
      setResult(node.id, { columns: [], rows: [], error, isRunning: false })
      return { ok: false, error }
    }
  }

  /** Runs a chart card's inline SQL or its linked query/data source. */
  async function runChartCard(node: ChartNode): Promise<CardRunOutcome> {
    if (node.sourceId) {
      const src = schemaStore.nodes.find((n) => n.id === node.sourceId)
      if (!src) return { ok: false, error: 'Source card not found' }
      if (src.kind === 'query') return runQueryCard(src)
      if (src.kind === 'data') {
        setResult(src.id, { columns: [], rows: [], error: null, isRunning: true })
        try {
          const safe = src.name.replace(/"/g, '""')
          const result = await queryPreview(`SELECT * FROM "${safe}"`)
          setResult(src.id, {
            columns: result.columns,
            columnTypes: result.columnTypes,
            rows: result.rows,
            totalRows: result.rowCount,
            more: result.more,
            durationMs: result.durationMs,
            truncated: result.truncated,
            error: null,
            isRunning: false,
          })
          return { ok: true }
        } catch (err) {
          const error = err instanceof Error ? err.message : String(err)
          setResult(src.id, { columns: [], rows: [], error, isRunning: false })
          return { ok: false, error }
        }
      }
      return { ok: true }
    }

    const sql = node.sql.trim()
    if (!sql) return { ok: true }
    setChartResult(node.id, { columns: [], rows: [], error: null, isRunning: true })
    try {
      const result = await queryPreview(boundSql(node, sql), undefined, node.connection)
      setChartResult(node.id, {
        columns: result.columns,
        rows: result.rows,
        totalRows: result.rowCount,
        more: result.more,
        durationMs: result.durationMs,
        truncated: result.truncated,
        error: null,
        isRunning: false,
        sql: `${connectionKey(node.connection)}\n${sql}`,
      })
      return { ok: true }
    } catch (err) {
      const error = err instanceof Error ? err.message : String(err)
      setChartResult(node.id, { columns: [], rows: [], error, isRunning: false })
      return { ok: false, error }
    }
  }

  /** Runs a test card and records its pass/fail outcome in history. */
  async function runTestCard(node: TestNode): Promise<CardRunOutcome> {
    const sql = node.sql.trim()
    if (!sql) return { ok: false, error: 'No SQL configured' }
    try {
      const bound = boundSql(node, sql)
      const result = node.connection
        ? await queryPreview(bound, 1_000_000_000, node.connection)
        : await query(bound)
      const passed = evaluateTestRows(node, result.rows)
      schemaStore.updateTestNode(node.id, {
        history: [...node.history.slice(-19), { ts: Date.now(), passed }],
      })
      return { ok: true, passed }
    } catch (err) {
      const error = err instanceof Error ? err.message : String(err)
      schemaStore.updateTestNode(node.id, {
        history: [...node.history.slice(-19), { ts: Date.now(), passed: false }],
      })
      return { ok: false, error, passed: false }
    }
  }

  return { runQueryCard, runChartCard, runTestCard }
}
