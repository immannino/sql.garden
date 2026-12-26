// The web sandbox's kept tables, tied to its DuckDB and browser storage.
// DuckDB-Wasm is loaded when first needed: the desktop build imports this too.
import { createTableKeeper, idbTableStore } from '../lib/webTables'

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`

export const webTables = createTableKeeper(idbTableStore, {
  export: async (name) => (await import('./useDuckDB.web')).wasmExportParquet(`SELECT * FROM ${quote(name)}`),
  async import(name, bytes) {
    const web = await import('./useDuckDB.web')
    const file = `__keep_${Date.now()}_${Math.random().toString(36).slice(2)}.parquet`
    // A copy: registering hands the buffer to the worker.
    await web.wasmRegisterFile(file, bytes.slice())
    try {
      await web.wasmExec(`CREATE OR REPLACE TABLE ${quote(name)} AS SELECT * FROM read_parquet('${file}')`)
    } finally {
      await web.wasmDropFile(file)
    }
  },
})
