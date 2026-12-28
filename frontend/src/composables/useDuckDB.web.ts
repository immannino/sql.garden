import * as duckdb from '@duckdb/duckdb-wasm'
import duckdb_eh_wasm from '@duckdb/duckdb-wasm/dist/duckdb-eh.wasm?url'
import duckdb_eh_worker_url from '@duckdb/duckdb-wasm/dist/duckdb-browser-eh.worker.js?url'
import type { Column } from '../stores/schema'
import type { QueryResult } from './useDuckDB'
import { noteSql } from '../lib/webTables'

let _db: duckdb.AsyncDuckDB | null = null
let _initPromise: Promise<void> | null = null

async function ensureDB(): Promise<duckdb.AsyncDuckDB> {
  if (_db) return _db
  if (_initPromise) { await _initPromise; return _db! }

  _initPromise = (async () => {
    // Always use the EH bundle: it includes Wasm exception handling (_setThrew etc.)
    // which prevents crashes when DuckDB hits a C++ exception during file parsing.
    // EH does NOT require cross-origin isolation — that's only needed for multithreading.
    // MVP bundle omits exception handling and crashes on any DuckDB C++ exception.
    const workerUrl = duckdb_eh_worker_url
    const wasmUrl   = duckdb_eh_wasm
    // Use a plain classic Worker (not Vite's ?worker transform) so the pre-bundled
    // DuckDB worker script runs as-is without Vite wrapping it in an ES module.
    const worker = new Worker(workerUrl)
    try {
      const db = new duckdb.AsyncDuckDB(new duckdb.VoidLogger(), worker)
      await db.instantiate(wasmUrl)
      _db = db
    } catch (e) {
      worker.terminate()
      _initPromise = null
      throw e
    }
  })()

  await _initPromise
  return _db!
}

function coerce(v: unknown): unknown {
  if (typeof v === 'bigint') return Number(v)
  return v
}

/**
 * Arrow hands back a DECIMAL as its unscaled integer (9.0 as DECIMAL(2,1) is
 * 90), so place the decimal point by the column's scale. A number, like the
 * desktop app sends.
 */
export function decimalToNumber(v: unknown, scale: number): number | null {
  if (v === null || v === undefined) return null
  const s = String(v)
  if (!scale) return Number(s)
  const neg = s.startsWith('-')
  const digits = (neg ? s.slice(1) : s).padStart(scale + 1, '0')
  return Number(`${neg ? '-' : ''}${digits.slice(0, -scale)}.${digits.slice(-scale)}`)
}

/**
 * DuckDB-Wasm gives dates and timestamps as milliseconds. They read as text:
 * a date as 2026-02-01, a timestamp as the desktop app sends it.
 */
export function temporalToText(value: unknown, type: string): unknown {
  if (value === null || value === undefined || !/^(Date|Timestamp)/.test(type)) return value
  const d = value instanceof Date ? value : new Date(Number(value))
  if (Number.isNaN(d.getTime())) return value
  const iso = d.toISOString()
  return type.startsWith('Date') ? iso.slice(0, 10) : iso.replace('.000Z', 'Z')
}

export async function wasmInit(): Promise<void> {
  await ensureDB()
}

export async function wasmQuery(sql: string, maxRows?: number): Promise<QueryResult> {
  const db = await ensureDB()
  const t0 = performance.now()
  const conn = await db.connect()
  try {
    const table = await conn.query(sql)
    noteSql(sql)
    const columns = table.schema.fields.map((f) => f.name)
    const columnTypes = table.schema.fields.map((f) => f.type.toString())
    const total = table.numRows
    // Slice the Arrow table before materializing JS row objects.
    const truncated = maxRows !== undefined && total > maxRows
    const source = truncated ? table.slice(0, maxRows) : table
    const types = new Map(columns.map((c, i) => [c, columnTypes[i]]))
    // DECIMAL columns, by name, with their scale.
    const decimals = new Map<string, number>()
    for (const f of table.schema.fields) {
      const t = f.type as { scale?: number; toString(): string }
      if (t.toString().startsWith('Decimal') && typeof t.scale === 'number') decimals.set(f.name, t.scale)
    }
    const rows: Record<string, unknown>[] = source.toArray().map((row) => {
      const obj: Record<string, unknown> = {}
      for (const col of columns) {
        const scale = decimals.get(col)
        obj[col] = scale === undefined ? temporalToText(coerce(row[col]), types.get(col) ?? '') : decimalToNumber(row[col], scale)
      }
      return obj
    })
    return { columns, columnTypes, rows, rowCount: total, durationMs: performance.now() - t0, truncated }
  } finally {
    await conn.close()
  }
}

export async function wasmExec(sql: string): Promise<void> {
  const db = await ensureDB()
  const conn = await db.connect()
  try { await conn.query(sql); noteSql(sql) } finally { await conn.close() }
}

/** A query's result as Parquet bytes. */
export async function wasmExportParquet(select: string): Promise<Uint8Array> {
  const db = await ensureDB()
  const file = `__out_${Date.now()}_${Math.random().toString(36).slice(2)}.parquet`
  const conn = await db.connect()
  try {
    // Not through wasmExec: saving a table isn't a change to it.
    await conn.query(`COPY (${select}) TO '${file}' (FORMAT parquet)`)
    return await db.copyFileToBuffer(file)
  } finally {
    await conn.close()
    await db.dropFile(file)
  }
}

export async function wasmGetTableInfo(tableName: string): Promise<Column[]> {
  const safe = tableName.replace(/'/g, "''")
  const result = await wasmQuery(`PRAGMA table_info('${safe}')`)
  return result.rows.map((row) => ({
    name: String(row['name'] ?? ''),
    type: String(row['type'] ?? ''),
    primaryKey: row['pk'] === 1 || row['pk'] === true,
    nullable: row['notnull'] === 0 || row['notnull'] === false,
  }))
}

export async function wasmRegisterFile(name: string, buffer: Uint8Array): Promise<void> {
  const db = await ensureDB()
  await db.registerFileBuffer(name, buffer)
}

export async function wasmDropFile(name: string): Promise<void> {
  const db = await ensureDB()
  await db.dropFile(name)
}

let _urlImportSeq = 0

export function inferUrlExt(url: string): 'parquet' | 'json' | 'jsonl' | 'csv' {
  const clean = url.split(/[?#]/)[0]
  const base = clean.slice(clean.lastIndexOf('/') + 1)
  const dot = base.lastIndexOf('.')
  const ext = dot > 0 ? base.slice(dot + 1).toLowerCase() : ''
  if (ext === 'parquet' || ext === 'json' || ext === 'jsonl') return ext
  return 'csv'
}

export async function wasmImportFromUrl(url: string, tableName: string): Promise<void> {
  const safe = tableName.replace(/"/g, '""')
  const ext = inferUrlExt(url)

  if (/^(s3|gcs|r2|hf):\/\//i.test(url)) {
    const clean = url.replace(/'/g, "''")
    const readFn = ext === 'parquet' ? `read_parquet('${clean}')` :
                   (ext === 'json' || ext === 'jsonl') ? `read_json_auto('${clean}')` :
                   `read_csv_auto('${clean}', header=true)`
    await wasmExec(`LOAD httpfs`)
    await wasmExec(`CREATE TABLE "${safe}" AS SELECT * FROM ${readFn}`)
    return
  }

  // HTTP/HTTPS — fetch and register to sidestep CORS issues with DuckDB httpfs
  const resp = await fetch(url)
  if (!resp.ok) throw new Error(`HTTP ${resp.status}: ${url}`)
  const buffer = new Uint8Array(await resp.arrayBuffer())
  const fname = `__imp_${Date.now()}_${++_urlImportSeq}.${ext}`
  await wasmRegisterFile(fname, buffer)
  try {
    const readFn = ext === 'parquet' ? `read_parquet('${fname}')` :
                   (ext === 'json' || ext === 'jsonl') ? `read_json_auto('${fname}')` :
                   `read_csv_auto('${fname}', header=true, sample_size=-1)`
    await wasmExec(`CREATE TABLE "${safe}" AS SELECT * FROM ${readFn}`)
  } finally {
    await wasmDropFile(fname)
  }
}

export async function wasmLoadExtension(name: string): Promise<void> {
  await wasmExec(`LOAD ${name}`)
}
