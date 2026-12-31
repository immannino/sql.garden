// A table's data held in memory, so deleting its card can be undone.
import { IS_DESKTOP } from './env'
import { MAX_TABLE_BYTES } from './webTables'
import { CopyTableToParquet, ImportFileFromBase64 } from '../../bindings/sql.garden/app'

const quoted = (name: string) => `"${name.replace(/"/g, '""')}"`

/** Returns how to load the table again, or null when it's too big to hold or unreadable. */
export async function keepTable(name: string): Promise<(() => Promise<void>) | null> {
  try {
    if (IS_DESKTOP) {
      const data = await CopyTableToParquet(name)
      if (data.length * 0.75 > MAX_TABLE_BYTES) return null
      return () => ImportFileFromBase64(data, 'kept.parquet', name)
    }
    const web = await import('../composables/useDuckDB.web')
    const bytes = await web.wasmExportParquet(`SELECT * FROM ${quoted(name)}`)
    if (bytes.byteLength > MAX_TABLE_BYTES) return null
    return async () => {
      const file = `__undo_${Date.now()}_${Math.random().toString(36).slice(2)}.parquet`
      // A copy: registering hands the buffer to the worker.
      await web.wasmRegisterFile(file, bytes.slice())
      try {
        await web.wasmExec(`CREATE TABLE ${quoted(name)} AS SELECT * FROM read_parquet('${file}')`)
      } finally {
        await web.wasmDropFile(file)
      }
    }
  } catch (e) {
    console.warn(`Couldn't keep ${name} for undo:`, e)
    return null
  }
}
