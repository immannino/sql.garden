// Renaming a card from anywhere: its own title, its document block or its row
// in Layers. A name can also be a table, view or server table in a database,
// which has to be renamed with it.

import { nextTick } from 'vue'
import { useSchemaStore, type CanvasNode } from '../stores/schema'
import { IS_DESKTOP } from '../lib/env'
import { DeleteTableData, SaveTableData } from '../../bindings/sql.garden/app'
import { useDuckDB } from './useDuckDB'
import { boundSql, moveParamValues } from './useParams'
import { dropServerTable } from './useServerTables'
import { useTableOps } from './useTableOps'

const quoted = (name: string) => `"${name.replace(/"/g, '""')}"`

export function useRenameCard() {
  const schemaStore = useSchemaStore()
  const { exec } = useDuckDB()
  const { renameTable } = useTableOps()

  /** Renaming in a database isn't a change to cards, so it is its own undo step. */
  function recordRename(node: CanvasNode, oldName: string, newName: string) {
    const canvasId = schemaStore.activeCanvasId
    const to = (from: string, name: string) => () => {
      const found = schemaStore.nodes.find((n) => n.name === from && n.kind === node.kind)
      if (found) void renameCard(found, name, false).then((failed) => { if (failed) console.warn(`Couldn't rename ${from}: ${failed}`) })
    }
    schemaStore.record({ canvasId, undo: to(newName, oldName), redo: to(oldName, newName) })
  }

  /**
   * Returns why it couldn't, or '' once renamed (or left as it was).
   * `record` is off when the rename is itself an undo or redo.
   */
  async function renameCard(node: CanvasNode, newName: string, record = true): Promise<string> {
    const name = newName.trim()
    const oldName = node.name
    const oldId = node.id
    if (!name || name === oldName) return ''
    // A card's id becomes its name, so two can't share one.
    if (schemaStore.nodes.some((n) => n.id !== oldId && (n.name === name || n.id === name))) return `There's already a card called ${name}`
    // The same cards the store's renameNode leaves out of undo, and data cards.
    const inDatabase = node.kind === 'table' || node.kind === 'data' || (node.kind === 'query' && (!!node.isView || !!node.asTable))
    try {
      if (node.kind === 'table') {
        await renameTable(oldId, oldName, name)
      } else if (node.kind === 'data') {
        await exec(`ALTER TABLE ${quoted(oldName)} RENAME TO ${quoted(name)}`)
        schemaStore.updateDataNode(oldId, { name })
        if (IS_DESKTOP) {
          await DeleteTableData(oldName).catch(() => {})
          await SaveTableData(name).catch(() => {})
        }
      } else if (node.kind === 'ingest') {
        schemaStore.updateIngestNode(oldId, { name })
      } else {
        if (node.kind === 'query') {
          if (node.isView) {
            if (node.sql.trim()) await exec(`CREATE OR REPLACE VIEW ${quoted(name)} AS ${boundSql(node, node.sql.trim())}`)
            await exec(`DROP VIEW IF EXISTS ${quoted(oldName)}`)
          }
          if (node.asTable) await dropServerTable(oldName)
          moveParamValues(oldId, name)
        }
        await nextTick()
        schemaStore.renameNode(oldId, name)
      }
      if (record && inDatabase) recordRename(node, oldName, name)
      return ''
    } catch (e) {
      return e instanceof Error ? e.message : String(e)
    }
  }

  return { renameCard }
}
