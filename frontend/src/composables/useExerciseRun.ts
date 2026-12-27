import { computed, ref, watch } from 'vue'
import { matchesValue } from '../lib/exerciseCheck'
import { useSchemaStore } from '../stores/schema'
import type { ExerciseNode } from '../stores/schema'
import { useDuckDB } from './useDuckDB'
import { useExerciseResults } from './useExerciseResults'

/** Running one exercise and checking the answer: the card's and the Practice view's. */
export function useExerciseRun(node: () => ExerciseNode) {
  const schemaStore = useSchemaStore()
  const { query: runQuery } = useDuckDB()
  const { recordAttempt, getResult } = useExerciseResults()

  // ── SQL draft ─────────────────────────────────────────────────────────────────
  const sqlDraft = ref(node().sql)
  watch(() => node().sql, (v) => { sqlDraft.value = v })

  // ── Student results ───────────────────────────────────────────────────────────
  const studentRows = ref<Record<string, unknown>[]>([])
  const studentCols = ref<string[]>([])
  const runError = ref<string | null>(null)

  // ── Validation engine ─────────────────────────────────────────────────────────
  interface CheckResult {
    passed: boolean
    message: string
    actual?: string
  }

  const checkResults = ref<Map<string, CheckResult>>(new Map())
  /** The SQL has run, whether or not there are checks to judge it. */
  const hasRan = ref(false)
  const isValidating = ref(false)
  const attemptCount = computed(() => getResult(node().id).attempts)
  const hintsRevealed = ref(false)

  const allPassed = computed(() => {
    if (node().checks.length === 0 || checkResults.value.size === 0) return false
    return node().checks.every((c) => checkResults.value.get(c.id)?.passed === true)
  })

  const anyRan = computed(() => checkResults.value.size > 0)
  const truncatedRows = computed(() => studentRows.value.slice(0, 100))

  function normalizeRow(row: Record<string, unknown>): string {
    return JSON.stringify(Object.values(row).map((v) => (v === null || v === undefined ? null : String(v))))
  }

  function normalizeRows(rows: Record<string, unknown>[]): string[] {
    return rows.map(normalizeRow).sort()
  }

  async function runAndValidate() {
    if (isValidating.value) return

    // Save SQL to node store
    schemaStore.updateExerciseNode(node().id, { sql: sqlDraft.value })

    // Run student query and collect results locally
    runError.value = null
    isValidating.value = true // before the first await, so a second run can't start
    try {
      const result = await runQuery(sqlDraft.value)
      studentRows.value = result.rows ?? []
      studentCols.value = result.columns ?? []
      hasRan.value = true
    } catch (e) {
      runError.value = e instanceof Error ? e.message : String(e)
      studentRows.value = [] // rows of other SQL
      studentCols.value = []
      hasRan.value = false
      checkResults.value = new Map() // the last verdict was about other SQL
      isValidating.value = false
      return
    }

    const studentSql = sqlDraft.value.trim()
    const results = new Map<string, CheckResult>()

    for (const chk of node().checks) {
      let result: CheckResult = { passed: false, message: chk.feedbackOnFail }

      try {
        switch (chk.kind) {
          case 'non_empty':
            result = studentRows.value.length > 0
              ? { passed: true, message: `${studentRows.value.length} rows returned` }
              : { passed: false, message: chk.feedbackOnFail || 'Query returned no rows' }
            break

          case 'row_count': {
            const op = chk.countOperator ?? '=='
            const expected = chk.expectedCount ?? 0
            const actual = studentRows.value.length
            const passed = op === '==' ? actual === expected
              : op === '>=' ? actual >= expected
              : op === '<=' ? actual <= expected
              : op === '>'  ? actual > expected
              : actual < expected
            result = {
              passed,
              message: passed
                ? `${actual} rows — correct`
                : chk.feedbackOnFail || `Expected ${op} ${expected} rows, got ${actual}`,
              actual: String(actual),
            }
            break
          }

          case 'no_nulls': {
            const col = chk.column ?? ''
            if (!col) { result = { passed: false, message: 'No column specified' }; break }
            const nullCount = studentRows.value.filter((r) => r[col] === null || r[col] === undefined).length
            result = {
              passed: nullCount === 0,
              message: nullCount === 0
                ? `No NULLs in "${col}"`
                : chk.feedbackOnFail || `Found ${nullCount} NULL${nullCount > 1 ? 's' : ''} in "${col}"`,
            }
            break
          }

          case 'column_exists': {
            const col = chk.column ?? ''
            const found = studentCols.value.includes(col)
            result = {
              passed: found,
              message: found
                ? `Column "${col}" present`
                : chk.feedbackOnFail || `Column "${col}" not found in result. Got: ${studentCols.value.join(', ')}`,
            }
            break
          }

          case 'set_match': {
            if (!chk.referenceSql?.trim()) { result = { passed: false, message: 'No reference SQL configured' }; break }
            let refRows: Record<string, unknown>[] = []
            try { refRows = (await runQuery(chk.referenceSql)).rows ?? [] }
            catch (e) { result = { passed: false, message: `Reference query error: ${e instanceof Error ? e.message : String(e)}` }; break }
            const expectedNorm = normalizeRows(refRows)
            const actualNorm = normalizeRows(studentRows.value)
            const passed = JSON.stringify(expectedNorm) === JSON.stringify(actualNorm)
            result = {
              passed,
              message: passed
                ? `Matches reference output (${actualNorm.length} rows)`
                : chk.feedbackOnFail || `Result doesn't match. Expected ${expectedNorm.length} rows, got ${actualNorm.length}.`,
            }
            break
          }

          case 'column_value': {
            if (!chk.expression?.trim()) { result = { passed: false, message: 'No expression configured' }; break }
            const wrapSql = `WITH _student AS (${studentSql.replace(/;+\s*$/, '')}) SELECT (${chk.expression}) AS _val FROM _student`
            let valRows: Record<string, unknown>[] = []
            try { valRows = (await runQuery(wrapSql)).rows ?? [] }
            catch (e) { result = { passed: false, message: `Expression error: ${e instanceof Error ? e.message : String(e)}` }; break }
            const actual = valRows[0]?.['_val']
            const expected = chk.expectedValue
            const passed = matchesValue(actual, expected, chk.tolerance)
            result = {
              passed,
              message: passed
                ? `${chk.expression} = ${actual} ✓`
                : chk.feedbackOnFail || `Expected ${chk.expression} = ${expected}, got ${actual}`,
              actual: String(actual),
            }
            break
          }

          case 'sql_pattern': {
            if (!chk.pattern) { result = { passed: false, message: 'No pattern configured' }; break }
            const re = new RegExp(chk.pattern, 'i')
            const matches = re.test(studentSql)
            const mustMatch = chk.mustMatch !== false
            const passed = mustMatch ? matches : !matches
            result = {
              passed,
              message: passed
                ? mustMatch ? `SQL contains required pattern` : `SQL correctly avoids pattern`
                : chk.feedbackOnFail || (mustMatch ? `SQL must include: ${chk.pattern}` : `SQL must not include: ${chk.pattern}`),
            }
            break
          }
        }
      } catch (err) {
        result = { passed: false, message: `Validation error: ${err instanceof Error ? err.message : String(err)}` }
      }

      results.set(chk.id, result)
    }

    checkResults.value = results
    isValidating.value = false

    recordAttempt(node().id, allPassed.value)

    if (
      node().revealHintsAfter > 0 &&
      attemptCount.value >= node().revealHintsAfter &&
      !allPassed.value
    ) {
      hintsRevealed.value = true
    }
  }

  function resetState() {
    checkResults.value = new Map()
    hasRan.value = false
    hintsRevealed.value = false
    studentRows.value = []
    studentCols.value = []
    runError.value = null
  }

  watch(() => node().checks, resetState, { deep: true })

  return {
    sqlDraft, studentRows, studentCols, runError, checkResults, isValidating, attemptCount,
    hintsRevealed, allPassed, anyRan, hasRan, truncatedRows, runAndValidate, resetState,
  }
}
