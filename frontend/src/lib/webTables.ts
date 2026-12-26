/**
 * Table data for the web sandbox, kept in the browser so it survives a reload:
 * each canvas table as Parquet bytes in IndexedDB.
 *
 * A table is saved when it first appears on a canvas, or after SQL that changes
 * data names it. That covers every way of changing one, without each having to
 * remember to save.
 */
import { ref } from 'vue'

/** Larger tables aren't kept: exporting and storing them would stall the page. */
export const MAX_TABLE_BYTES = 100 * 1024 * 1024

/** Why something couldn't be kept, for the window to show. */
export const storageNotice = ref<string | null>(null)

export interface TableStore {
  names(): Promise<string[]>
  get(name: string): Promise<Uint8Array | undefined>
  put(name: string, bytes: Uint8Array): Promise<void>
  delete(name: string): Promise<void>
  clear(): Promise<void>
}

/** What saving needs from DuckDB. */
export interface TableEngine {
  export(name: string): Promise<Uint8Array>
  import(name: string, bytes: Uint8Array): Promise<void>
}

// ── SQL that changes data ─────────────────────────────────────────────────────
const CHANGES = /\b(create|insert|update|delete|alter|drop|truncate|merge|copy)\b/i
let changed: string[] = []

/** Called with all SQL that ran. */
export function noteSql(sql: string): void {
  const code = sql.replace(/--[^\n]*|\/\*[\s\S]*?\*\/|'(?:[^']|'')*'/g, ' ')
  if (CHANGES.test(code)) changed.push(code.toLowerCase())
}

/** Whether sql names the table. Saving one too often is harmless; missing one isn't. */
export function mentions(sql: string, name: string): boolean {
  const n = name.toLowerCase().replace(/"/g, '""').replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return new RegExp(`(?<![\\w])${n}(?![\\w])`).test(sql)
}

// ── Keeping the store in step ─────────────────────────────────────────────────
export function createTableKeeper(store: TableStore, engine: TableEngine) {
  let saved: Set<string> | null = null
  const skipped = new Set<string>() // too big, unreadable or cleared: not retried
  let queue: Promise<unknown> = Promise.resolve()
  const run = <T>(job: () => Promise<T>) => {
    const next = queue.then(job)
    queue = next.catch(() => {})
    return next
  }
  const known = async () => (saved ??= new Set(await store.names()))

  return {
    /** Loads a saved table into DuckDB. False when there's none. */
    restore: (name: string) => run(async () => {
      const bytes = await store.get(name)
      if (!bytes) return false
      await engine.import(name, bytes)
      return true
    }),

    /** names: the tables on any canvas. */
    sync: (names: readonly string[]) => run(async () => {
      const have = await known()
      const sql = changed.splice(0)
      const wanted = new Set(names)
      for (const name of have) {
        if (wanted.has(name)) continue
        await store.delete(name)
        have.delete(name)
      }
      for (const name of wanted) {
        const touched = sql.some((s) => mentions(s, name))
        if (touched) skipped.delete(name)
        if (skipped.has(name) || (have.has(name) && !touched)) continue
        try {
          const bytes = await engine.export(name)
          if (bytes.byteLength > MAX_TABLE_BYTES) throw new Error(`it's over ${MAX_TABLE_BYTES >> 20} MB`)
          await store.put(name, bytes)
          have.add(name)
        } catch (e) {
          skipped.add(name)
          // Gone from DuckDB, dropped or renamed by SQL: forget it too.
          const gone = /does not exist/i.test(String(e))
          if (have.has(name)) { await store.delete(name); have.delete(name) }
          if (!gone) storageNotice.value = `"${name}" won't be here after a reload: ${e instanceof Error ? e.message : e}`
        }
      }
    }),

    /** Forgets everything saved. Tables are saved again when they next change. */
    clear: (names: readonly string[]) => run(async () => {
      await store.clear()
      saved = new Set()
      changed = []
      for (const n of names) skipped.add(n)
    }),
  }
}

// ── IndexedDB ─────────────────────────────────────────────────────────────────
const DB_NAME = 'sql-garden-web-tables'
const STORE = 'tables'

let opening: Promise<IDBDatabase> | null = null
function open(): Promise<IDBDatabase> {
  return (opening ??= new Promise<IDBDatabase>((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1)
    req.onupgradeneeded = () => req.result.createObjectStore(STORE)
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  }).catch((e) => { opening = null; throw e }))
}

async function tx<T>(mode: IDBTransactionMode, job: (s: IDBObjectStore) => IDBRequest): Promise<T> {
  const db = await open()
  return new Promise<T>((resolve, reject) => {
    const t = db.transaction(STORE, mode)
    const req = job(t.objectStore(STORE))
    t.oncomplete = () => resolve(req.result as T)
    t.onabort = t.onerror = () => reject(t.error ?? req.error)
  })
}

export const idbTableStore: TableStore = {
  names: async () => (await tx<IDBValidKey[]>('readonly', (s) => s.getAllKeys())).map(String),
  get: (name) => tx<Uint8Array | undefined>('readonly', (s) => s.get(name)),
  put: async (name, bytes) => { await tx('readwrite', (s) => s.put(bytes, name)) },
  delete: async (name) => { await tx('readwrite', (s) => s.delete(name)) },
  clear: async () => { await tx('readwrite', (s) => s.clear()) },
}
