import { useDuckDB } from './useDuckDB'
import { useSchemaStore } from '../stores/schema'
import { usePersistence } from './usePersistence'
import { keepTable } from '../lib/keptTable'

// Drops, and the undo and redo of them, one after another.
let queue: Promise<unknown> = Promise.resolve()
const inTurn = <T>(job: () => Promise<T>) => {
  const next = queue.then(job)
  queue = next.catch((e) => console.warn(e))
  return next
}

export function useTableOps() {
  const { exec } = useDuckDB()
  const schemaStore = useSchemaStore()
  const { deleteTable, saveTable } = usePersistence()

  async function dropTable(id: string, name: string): Promise<void> {
    const safe = name.replace(/"/g, '""')
    schemaStore.removeNode(id)
    // A duplicated canvas has cards on the same table.
    const shared = schemaStore.canvases.some((c) => c.nodes.some((n) => (n.kind === 'table' || n.kind === 'data') && n.name === name))
    if (shared) return
    const drop = async () => {
      await exec(`DROP TABLE IF EXISTS "${safe}"`)
      await deleteTable(name)
    }
    const kept = inTurn(async () => {
      const restore = await keepTable(name)
      await drop().catch((e) => console.warn('DuckDB DROP TABLE failed (card removed from canvas anyway):', e))
      return restore
    })
    // Called before the first await, so the last step is the card's removal.
    schemaStore.alsoUndo({
      undo: () => void inTurn(async () => {
        const restore = await kept
        if (!restore) return
        await restore()
        await saveTable(name)
      }),
      redo: () => void inTurn(drop),
    })
    await kept
  }

  async function renameTable(id: string, oldName: string, newName: string): Promise<void> {
    const safeOld = oldName.replace(/"/g, '""')
    const safeNew = newName.replace(/"/g, '""')
    await exec(`ALTER TABLE "${safeOld}" RENAME TO "${safeNew}"`)
    schemaStore.renameNode(id, newName)
    await deleteTable(oldName).catch(console.warn)
    await saveTable(newName).catch(console.warn)
  }

  return { dropTable, renameTable }
}
