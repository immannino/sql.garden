import { useDuckDB } from './useDuckDB'
import { useQueryResults } from './useQueryResults'
import { useTables } from './useTables'
import { useSchemaStore } from '../stores/schema'
import { addRename, cardsNaming, renameCasts } from '../lib/columns'
import type { Column } from '../stores/schema'

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`

export function useColumnOps() {
  const { exec, getTableInfo, queryPreview } = useDuckDB()
  const schemaStore = useSchemaStore()
  const { setResult } = useQueryResults()

  /** Brings the cards of a table up to date after its column was renamed. */
  async function applyColumnRename(table: string, from: string, to: string): Promise<void> {
    const nodes = schemaStore.canvases.flatMap((c) => c.nodes).filter(
      (n) => (n.kind === 'table' || n.kind === 'data') && n.name.toLowerCase() === table.toLowerCase(),
    )
    if (nodes.length) {
      const columns = (await getTableInfo(table)) as Column[]
      const preview = await queryPreview(`SELECT * FROM ${quote(table)}`)
      for (const node of nodes) {
        if (node.kind !== 'table' && node.kind !== 'data') continue
        node.columns = columns
        node.columnCasts = renameCasts(node.columnCasts, from, to)
        if (node.kind === 'data') node.columnRenames = addRename(node.columnRenames, from, to)
        setResult(node.id, {
          columns: preview.columns, columnTypes: preview.columnTypes, rows: preview.rows,
          totalRows: preview.rowCount, truncated: preview.truncated, error: null, isRunning: false,
        })
      }
    }
    await useTables().invalidate()
  }

  async function renameColumn(table: string, from: string, to: string): Promise<void> {
    await exec(`ALTER TABLE ${quote(table)} RENAME COLUMN ${quote(from)} TO ${quote(to)}`)
    await applyColumnRename(table, from, to)
  }

  const cardsUsing = (table: string, column: string) => cardsNaming(schemaStore.canvases, table, column)

  return { renameColumn, applyColumnRename, cardsUsing }
}
