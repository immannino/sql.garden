import { useDuckDB } from './useDuckDB'
import { useQueryResults } from './useQueryResults'
import { useTables } from './useTables'
import { useSchemaStore } from '../stores/schema'
import { addDrop, addRename, cardsNaming, defaultCastExpr, renameCasts } from '../lib/columns'
import type { Column, DataNode, TableNode } from '../stores/schema'

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`

export function useColumnOps() {
  const { exec, getTableInfo, queryPreview } = useDuckDB()
  const schemaStore = useSchemaStore()
  const { setResult } = useQueryResults()

  /** Brings every card of a table up to date after its columns changed. */
  async function refreshCards(table: string, change: (node: TableNode | DataNode) => void): Promise<void> {
    const nodes = schemaStore.canvases.flatMap((c) => c.nodes).filter(
      (n): n is TableNode | DataNode => (n.kind === 'table' || n.kind === 'data') && n.name.toLowerCase() === table.toLowerCase(),
    )
    if (nodes.length) {
      const columns = (await getTableInfo(table)) as Column[]
      const preview = await queryPreview(`SELECT * FROM ${quote(table)}`)
      for (const node of nodes) {
        node.columns = columns
        change(node)
        setResult(node.id, {
          columns: preview.columns, columnTypes: preview.columnTypes, rows: preview.rows,
          totalRows: preview.rowCount, truncated: preview.truncated, error: null, isRunning: false,
        })
      }
    }
    await useTables().invalidate()
  }

  const applyColumnRename = (table: string, from: string, to: string) => refreshCards(table, (node) => {
    node.columnCasts = renameCasts(node.columnCasts, from, to)
    if (node.kind === 'data') node.columnRenames = addRename(node.columnRenames, from, to)
  })

  const applyColumnType = (table: string, column: string, type: string, expr: string) => refreshCards(table, (node) => {
    node.columnCasts = { ...node.columnCasts, [column]: { type, expr } }
  })

  async function renameColumn(table: string, from: string, to: string): Promise<void> {
    await exec(`ALTER TABLE ${quote(table)} RENAME COLUMN ${quote(from)} TO ${quote(to)}`)
    await applyColumnRename(table, from, to)
  }

  async function changeType(table: string, column: string, type: string): Promise<void> {
    const from = ((await getTableInfo(table)) as Column[]).find((c) => c.name === column)?.type ?? ''
    const expr = defaultCastExpr(column, from, type)
    await exec(`ALTER TABLE ${quote(table)} ALTER COLUMN ${quote(column)} TYPE ${type}${expr ? ` USING (${expr})` : ''}`)
    await applyColumnType(table, column, type, expr)
  }

  async function dropColumn(table: string, column: string): Promise<void> {
    await exec(`ALTER TABLE ${quote(table)} DROP COLUMN ${quote(column)}`)
    await refreshCards(table, (node) => {
      if (node.columnCasts) node.columnCasts = Object.fromEntries(Object.entries(node.columnCasts).filter(([c]) => c !== column))
      if (node.kind === 'data') Object.assign(node, addDrop(node, column))
    })
  }

  const cardsUsing = (table: string, column: string) => cardsNaming(schemaStore.canvases, table, column)

  return { renameColumn, changeType, dropColumn, applyColumnRename, applyColumnType, cardsUsing }
}
