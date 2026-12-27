// Copies a query's result into a DuckDB table, for "→ Data" and its refresh.
import type { Connection } from '../lib/connection'
import { useDuckDB } from './useDuckDB'
import { dropServerTable, ensureServerTables, fillServerTable } from './useServerTables'

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`
let nextTemp = 0

/** Creates or replaces the table name with sql's result, run where the card runs. */
export async function snapshotTable(name: string, sql: string, connection?: Connection): Promise<void> {
  const { exec, queryPreview } = useDuckDB()
  // A newline, so a trailing comment doesn't swallow the bracket.
  const body = `(${sql.trim().replace(/;+$/, '')}\n)`

  if (!connection) {
    await ensureServerTables(sql)
    await exec(`CREATE OR REPLACE TABLE ${quote(name)} AS ${body}`)
  } else if (connection.schema) {
    // In full: unqualified, the table would be made in the connected database.
    await queryPreview(`CREATE OR REPLACE TABLE memory.main.${quote(name)} AS ${body}`, 1, connection)
  } else {
    const temp = `__sqg_snapshot_${Date.now()}_${++nextTemp}`
    try {
      await fillServerTable({ name: temp, sql: sql.replace(/;+\s*$/, ''), connection }, true)
      await exec(`CREATE OR REPLACE TABLE ${quote(name)} AS SELECT * FROM ${quote(temp)}`)
    } finally {
      await dropServerTable(temp).catch(console.warn)
    }
  }
}
