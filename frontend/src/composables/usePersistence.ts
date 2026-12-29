import { presentation } from '../lib/presentation'
import { toRaw } from 'vue'
import { useExplore } from './useExplore'
import { boundSql } from './useParams'
import { sameCards } from '../lib/sameCards'
import { startDirtyCheckAutosave, type AutoSaver } from '../lib/autosave'
import { useDuckDB } from './useDuckDB'
import { useSchemaStore } from '../stores/schema'
import type { Column, CanvasNode, ChartNode, MarkdownNode, DataNode, IngestNode, ExerciseNode, TestNode } from '../stores/schema'
import { IS_DESKTOP } from '../lib/env'
import { usePersistenceWeb } from './usePersistence.web'
import {
  SaveCanvasState,
  LoadCanvasState,
  SaveTableData,
  DeleteTableData,
  GetTableDataPath,
  ImportFromPath,
  RestoreSavedTables,
  KeepUnsavedCanvas,
  UnapprovedSQL,
  CreateView,
  // Legacy migration only — remove once all users are on SQLite persistence
  ImportFileFromBase64,
} from '../../bindings/sql.garden/app'
import { toBase64 } from './useDuckDB'

// ── Legacy IDB helpers (migration path only) ──────────────────────────────────

const IDB_NAME = 'sql-garden'
const IDB_STORE = 'tables'
const IDB_VERSION = 1
const LEGACY_CANVAS_KEY = 'sql-garden:canvas:v1'

let _idb: IDBDatabase | null = null

function openIDB(): Promise<IDBDatabase> {
  if (_idb) return Promise.resolve(_idb)
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(IDB_NAME, IDB_VERSION)
    req.onupgradeneeded = () => { req.result.createObjectStore(IDB_STORE) }
    req.onsuccess = () => { _idb = req.result; resolve(_idb) }
    req.onerror = () => reject(req.error)
  })
}

function idbGet(key: string): Promise<Uint8Array | undefined> {
  return openIDB().then((db) => new Promise((resolve, reject) => {
    const req = db.transaction(IDB_STORE, 'readonly').objectStore(IDB_STORE).get(key)
    req.onsuccess = () => resolve(req.result as Uint8Array | undefined)
    req.onerror = () => reject(req.error)
  }))
}

// ── Persistence ───────────────────────────────────────────────────────────────

function useDesktopPersistence(options?: PersistenceOptions) {
  const { query, exec, getTableInfo } = useDuckDB()
  const schemaStore = useSchemaStore()

  // Called after a new table is imported — writes its parquet snapshot to disk.
  async function saveTable(name: string): Promise<void> {
    await SaveTableData(name)
  }

  // Called when a table node is deleted from the canvas.
  async function deleteTable(name: string): Promise<void> {
    await DeleteTableData(name)
  }

  function serializeNode(node: CanvasNode): Record<string, unknown> {
    if (node.kind === 'table') {
      const { kind, id, name, x, y, color, columns, columnCasts, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, columns, columnCasts, w, h, viewMode, autoSize }
    }
    if (node.kind === 'data') {
      const { kind, id, name, x, y, color, columns, rowCount, sourceId, sourceSql, sourceConnection, columnCasts, columnRenames, droppedColumns, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, columns, rowCount, sourceId, sourceSql, sourceConnection, columnCasts, columnRenames, droppedColumns, w, h, viewMode, autoSize }
    }
    if (node.kind === 'query') {
      const { kind, id, name, x, y, color, connection, asTable, file, sql, isView, refreshInterval, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, connection, asTable, file, sql, isView, refreshInterval, w, h, viewMode, autoSize }
    }
    if (node.kind === 'markdown') {
      const { kind, id, name, x, y, color, content, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, content, w, h, viewMode, autoSize }
    }
    if (node.kind === 'section') {
      const { kind, id, name, x, y, color, w, h } = node
      return { kind, id, name, x, y, color, w, h }
    }
    if (node.kind === 'ingest') {
      const { kind, id, name, x, y, color, mode, sql, url, targetTable, conflictMode, interval, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, mode, sql, url, targetTable, conflictMode, interval, w, h, viewMode, autoSize }
    }
    if (node.kind === 'exercise') {
      const { kind, id, name, x, y, color, sql, prompt, successText, checks, revealHintsAfter, nextId, w, h, autoSize } = node
      return { kind, id, name, x, y, color, sql, prompt, successText, checks, revealHintsAfter, nextId, w, h, autoSize }
    }
    if (node.kind === 'test') {
      const { kind, id, name, x, y, color, connection, sql, assertionMode, expectedValue, operator, interval, w, h, autoSize } = node
      return { kind, id, name, x, y, color, connection, sql, assertionMode, expectedValue, operator, interval, w, h, autoSize }
    }
    // chart — include all config fields
    const { kind, id, name, x, y, color, connection, sourceId, sql, chartType, xColumn, yColumn, colorColumn, labelColumn,
            chartLabel, trueText, falseText, trueColor, falseColor, conditions, mermaidCode, matrixColumns,
            tableColumnConfigs, w, h, viewMode, autoSize } = node
    return { kind, id, name, x, y, color, connection, sourceId, sql, chartType, xColumn, yColumn, colorColumn, labelColumn,
             chartLabel, trueText, falseText, trueColor, falseColor, conditions, mermaidCode, matrixColumns,
             tableColumnConfigs, w, h, viewMode, autoSize }
  }

  // Serialises all canvases to SQLite. Called by startAutoSave on every change.
  // Serialized persisted shape, read from raw state (no reactive proxies, no
  // dependency tracking) — used both to save and to detect changes.
  function serializeCanvases(): string {
    const canvases = toRaw(schemaStore.canvases)
    return JSON.stringify({
      version: 2,
      activeCanvasId: schemaStore.activeCanvasId,
      exploreTabs: useExplore().snapshot(),
      canvases: canvases.map(tab => ({
        id: tab.id,
        name: tab.name,
        manualOrder: tab.manualOrder || undefined,
        views: tab.views?.length ? tab.views : undefined,
        nodes: tab.nodes.map((n) => ({ ...serializeNode(n), ...presentation(n) })),
      })),
    })
  }

  function writeCanvas(json: string): void {
    SaveCanvasState(json).catch(console.warn)
  }

  async function flushCanvas(): Promise<void> {
    // Only while autosaving: it's off when the canvas failed to load, and
    // writing then would replace what's saved.
    if (_autosave) await SaveCanvasState(serializeCanvases())
  }

  // ── Restore from SQLite ─────────────────────────────────────────────────────

  // Tables already loaded into DuckDB by RestoreSavedTables during this restore.
  let preloadedTables = new Set<string>()

  // Loads a table node's snapshot unless RestoreSavedTables already did.
  // Returns false when the table has no snapshot (the node is skipped).
  async function ensureTableLoaded(name: string): Promise<boolean> {
    if (preloadedTables.has(name)) return true
    const parquetPath = await GetTableDataPath(name)
    if (!parquetPath) return false
    await ImportFromPath(parquetPath, name)
    return true
  }

  // Restores a flat array of node entries into the currently active canvas.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  async function restoreNodeEntries(entries: any[]): Promise<void> {
    for (const entry of entries) {
      const kind: string = entry.kind ?? 'table'
      try {
        if (kind === 'table') {
          if (!(await ensureTableLoaded(entry.name))) continue
          const safeTable = entry.name.replace(/"/g, '""')
          const [columns, countResult] = await Promise.all([
            getTableInfo(entry.name),
            query(`SELECT COUNT(*) AS n FROM "${safeTable}"`),
          ])
          schemaStore.addTable({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color, columns: columns as Column[], columnCasts: entry.columnCasts, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode })
          schemaStore.setRowCount(entry.id, Number(countResult.rows[0]?.n ?? 0))
        } else if (kind === 'query') {
          schemaStore.addQueryNode({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, sql: entry.sql ?? '', connection: entry.connection, asTable: entry.asTable === true || undefined, file: typeof entry.file === 'string' ? entry.file : undefined, color: entry.color, isView: entry.isView ?? false, refreshInterval: entry.refreshInterval, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode })
          if (entry.isView && entry.sql?.trim()) {
            // Awaited: what's restored next may read the view.
            await CreateView(entry.name, boundSql(entry)).catch(console.warn)
          }
        } else if (kind === 'markdown') {
          const m: Omit<MarkdownNode, 'kind' | 'color'> & { color?: string } = {
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            content: entry.content ?? '', w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          }
          schemaStore.addMarkdownNode(m)
        } else if (kind === 'chart') {
          const c: Omit<ChartNode, 'kind' | 'color'> & { color?: string } = {
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            sourceId: entry.sourceId ?? null, sql: entry.sql ?? '', connection: entry.connection,
            chartType: entry.chartType ?? 'barY', xColumn: entry.xColumn ?? '', yColumn: entry.yColumn ?? '',
            colorColumn: entry.colorColumn, labelColumn: entry.labelColumn,
            chartLabel: entry.chartLabel, trueText: entry.trueText, falseText: entry.falseText,
            trueColor: entry.trueColor, falseColor: entry.falseColor, conditions: entry.conditions,
            mermaidCode: entry.mermaidCode, matrixColumns: entry.matrixColumns,
            tableColumnConfigs: entry.tableColumnConfigs,
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          }
          schemaStore.addChartNode(c)
        } else if (kind === 'ingest') {
          schemaStore.addIngestNode({
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color ?? '#6366f1',
            mode: entry.mode ?? 'generator', sql: entry.sql ?? '', url: entry.url ?? '',
            targetTable: entry.targetTable ?? '', conflictMode: entry.conflictMode ?? 'append',
            interval: entry.interval ?? 0, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          } as Omit<IngestNode, 'kind' | 'color'> & { color?: string })
        } else if (kind === 'exercise' || kind === 'assertion') {
          schemaStore.addExerciseNode({
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color ?? '#f59e0b',
            sql: entry.sql ?? '', prompt: entry.prompt ?? '', successText: entry.successText ?? '',
            checks: entry.checks ?? [], revealHintsAfter: entry.revealHintsAfter ?? 0,
            nextId: entry.nextId ?? undefined,
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined,
          } as Omit<ExerciseNode, 'kind' | 'color'> & { color?: string })
        } else if (kind === 'test') {
          schemaStore.addTestNode({
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color ?? '#6366f1',
            sql: entry.sql ?? '', connection: entry.connection,
            assertionMode: entry.assertionMode ?? 'no_rows',
            expectedValue: entry.expectedValue,
            operator: entry.operator,
            interval: entry.interval ?? 0,
            history: [],
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined,
          } as Omit<TestNode, 'kind' | 'color'> & { color?: string })
        } else if (kind === 'section') {
          schemaStore.addSection({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color, w: entry.w ?? 400, h: entry.h ?? 300 })
        } else if (kind === 'data') {
          if (!(await ensureTableLoaded(entry.name))) continue
          const safeTable = entry.name.replace(/"/g, '""')
          if (entry.columnCasts && Object.keys(entry.columnCasts).length > 0) {
            for (const [colName, cast] of Object.entries(entry.columnCasts as Record<string, { type: string; expr: string }>)) {
              const safeCol = colName.replace(/"/g, '""')
              const alterSQL = cast.expr
                ? `ALTER TABLE "${safeTable}" ALTER COLUMN "${safeCol}" TYPE ${cast.type} USING (${cast.expr})`
                : `ALTER TABLE "${safeTable}" ALTER COLUMN "${safeCol}" TYPE ${cast.type}`
              await exec(alterSQL).catch((e: unknown) => console.warn(`Cast restore failed for ${colName}:`, e))
            }
          }
          const [columns, countResult] = await Promise.all([
            getTableInfo(entry.name),
            query(`SELECT COUNT(*) AS n FROM "${safeTable}"`),
          ])
          schemaStore.addDataNode({
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            columns: columns as Column[], rowCount: Number(countResult.rows[0]?.n ?? 0),
            sourceId: entry.sourceId, sourceSql: entry.sourceSql, sourceConnection: entry.sourceConnection, columnCasts: entry.columnCasts, columnRenames: entry.columnRenames, droppedColumns: entry.droppedColumns,
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          } as Omit<DataNode, 'kind' | 'color'> & { color?: string })
        }
      } catch (e) {
        console.warn(`Failed to restore node "${entry.name ?? entry.id}":`, e)
      }
    }
    schemaStore.restorePresentation(entries)
  }

  async function restoreFromSQLite(raw: string): Promise<boolean> {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let saved: any
    try { saved = JSON.parse(raw) } catch { return false }

    // Load every saved table before any node is restored. Samples and MCP's
    // materialize tools save tables that no table/data node refers to, and
    // query/chart nodes start running as soon as they are added.
    try {
      preloadedTables = new Set((await RestoreSavedTables()) ?? [])
    } catch (e) {
      console.warn('Restoring saved tables failed:', e)
      preloadedTables = new Set()
    }

    // ── v2 format: { version: 2, activeCanvasId, canvases: [{id, name, nodes}] }
    if (saved && typeof saved === 'object' && !Array.isArray(saved) && saved.version === 2) {
      const tabs: Array<{ id: string; name: string; manualOrder?: boolean; views?: unknown; nodes: unknown[] }> = saved.canvases ?? []
      if (!tabs.length) return false

      schemaStore.loadCanvases(tabs.map(t => ({ id: t.id, name: t.name, manualOrder: t.manualOrder, views: t.views })), saved.activeCanvasId ?? tabs[0].id)

      let totalNodes = 0
      for (const tab of tabs) {
        schemaStore.switchCanvas(tab.id)
        const entries = Array.isArray(tab.nodes) ? tab.nodes : []
        await restoreNodeEntries(entries)
        totalNodes += entries.length
      }
      schemaStore.switchCanvas(saved.activeCanvasId ?? tabs[0].id)
      schemaStore.resetHistory() // restoring isn't an edit: ⌘Z shouldn't remove restored nodes
      schemaStore.setColorCursor(totalNodes)
      useExplore().restoreTabs(saved.exploreTabs)
      // A template's own Explore tabs.
      if (Array.isArray(saved.explore)) useExplore().offer(saved.explore)
      return totalNodes > 0
    }

    // ── v1 format: flat array of nodes (legacy)
    if (Array.isArray(saved) && saved.length > 0) {
      schemaStore.clear()
      await restoreNodeEntries(saved)
      schemaStore.setColorCursor(saved.length)
      return true
    }

    return false
  }

  // ── One-time migration from localStorage + IDB → SQLite ────────────────────

  async function migrateFromLegacy(): Promise<boolean> {
    const localRaw = localStorage.getItem(LEGACY_CANVAS_KEY)
    if (!localRaw) return false

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let saved: any[]
    try { saved = JSON.parse(localRaw) } catch { return false }

    schemaStore.clear()
    let tablesRestored = 0

    for (const entry of saved) {
      const kind: string = entry.kind ?? 'table'
      try {
        if (kind === 'table') {
          const parquet = await idbGet(entry.name)
          if (!parquet) continue

          // Restore via the old base64 path, then persist the parquet to disk.
          await ImportFileFromBase64(
            toBase64(parquet as unknown as Uint8Array<ArrayBuffer>),
            `__restore_${entry.name}.parquet`,
            entry.name,
          )
          await SaveTableData(entry.name)

          const safeTable = entry.name.replace(/"/g, '""')
          const [columns, countResult] = await Promise.all([
            getTableInfo(entry.name),
            query(`SELECT COUNT(*) AS n FROM "${safeTable}"`),
          ])
          const rowCount = Number(countResult.rows[0]?.n ?? 0)
          const cols: Column[] = columns

          schemaStore.addTable({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color, columns: cols, columnCasts: entry.columnCasts, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode })
          schemaStore.setRowCount(entry.id, rowCount)
          tablesRestored++
        } else if (kind === 'query') {
          schemaStore.addQueryNode({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, sql: entry.sql ?? '', color: entry.color, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode })
        } else if (kind === 'markdown') {
          const m: Omit<MarkdownNode, 'kind' | 'color'> & { color?: string } = {
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            content: entry.content ?? '', w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          }
          schemaStore.addMarkdownNode(m)
        } else if (kind === 'chart') {
          const c: Omit<ChartNode, 'kind' | 'color'> & { color?: string } = {
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            sourceId: entry.sourceId ?? null, sql: entry.sql ?? '', connection: entry.connection,
            chartType: entry.chartType ?? 'barY', xColumn: entry.xColumn ?? '', yColumn: entry.yColumn ?? '',
            colorColumn: entry.colorColumn, labelColumn: entry.labelColumn,
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          }
          schemaStore.addChartNode(c)
        } else if (kind === 'section') {
          schemaStore.addSection({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color, w: entry.w ?? 400, h: entry.h ?? 300 })
        }
      } catch (e) {
        console.warn(`Migration failed for "${entry.name ?? entry.id}":`, e)
      }
    }

    // Persist the migrated canvas to SQLite and clear the localStorage entry.
    await SaveCanvasState(localRaw).catch(console.warn)
    localStorage.removeItem(LEGACY_CANVAS_KEY)

    if (tablesRestored > 0) {
      schemaStore.setColorCursor(saved.length)
      return true
    }
    if (saved.length > 0) {
      schemaStore.setColorCursor(saved.length)
      return true
    }
    return false
  }

  /** The saved canvas state, once any SQL in it that's new to the user has
   *  been reviewed. Nothing may be restored (and so run) before that. */
  async function loadReviewedState(): Promise<string> {
    const raw = await LoadCanvasState()
    const changed = raw ? await UnapprovedSQL(raw) : ''
    if (changed) {
      if (!options) throw new Error('this workspace has SQL waiting for review')
      await options.reviewSQL(raw, changed)
    }
    return raw
  }

  // ── Public entry point ──────────────────────────────────────────────────────

  async function loadAll(): Promise<boolean> {
    // Primary: SQLite
    const sqliteRaw = await loadReviewedState()
    if (sqliteRaw) {
      return restoreFromSQLite(sqliteRaw)
    }

    // Fallback: migrate from localStorage + IDB (runs once, then deletes legacy data)
    return migrateFromLegacy()
  }

  let _autosave: AutoSaver | null = null

  function startAutoSave(): void {
    _autosave?.stop()
    _autosave = startDirtyCheckAutosave(serializeCanvases, writeCanvas, 1000)
  }

  /** Saves the canvas now and stops autosaving (before switching workspace). */
  async function saveAndStopAutoSave(): Promise<void> {
    _autosave?.stop()
    _autosave = null
    await SaveCanvasState(serializeCanvases())
  }

  /**
   * Replaces the canvases with the workspace folder's current files, in place
   * (files changed outside the app; the folder wins). Keeps the active tab
   * and each tab's view. The app's previous version is kept two ways: in
   * .garden/unsaved-canvas.json, and as an undo step on the active tab.
   */
  async function reloadFromStore(): Promise<{ undoable: boolean }> {
    _autosave?.stop()
    _autosave = null
    const before = serializeCanvases()
    const activeId = schemaStore.activeCanvasId
    const activeNodes = schemaStore.serializeNodes()
    const activeCards = schemaStore.nodes.map(serializeNode)
    const views = new Map(schemaStore.canvases.map(c => [c.id, schemaStore.getViewport(c.id)]))
    await KeepUnsavedCanvas(before).catch(console.warn)

    let undoable = false
    try {
      const raw = await loadReviewedState()
      if (raw) await restoreFromSQLite(raw)
      for (const [id, vp] of views) if (vp) schemaStore.saveViewport(id, vp)
      if (schemaStore.canvases.some(c => c.id === activeId)) {
        schemaStore.switchCanvas(activeId)
        schemaStore.resetHistory()
        if (!sameCards(activeCards, schemaStore.nodes.map(serializeNode))) {
          schemaStore.pushUndoState(activeNodes)
          undoable = true
        }
      }
    } finally {
      startAutoSave() // the folder's version is the new baseline
      schemaStore.markReloaded()
    }
    return { undoable }
  }

  /** Stops autosaving without saving (before reloading files changed on disk). */
  function stopAutoSave(): void {
    _autosave?.stop()
    _autosave = null
  }

  return { loadAll, flushCanvas, saveTable, deleteTable, startAutoSave, saveAndStopAutoSave, stopAutoSave, reloadFromStore }
}

export interface PersistenceOptions {
  /** Shows the folder's new cards (JSON); resolves once the user accepts them. */
  reviewSQL: (state: string, changed: string) => Promise<void>
}

export function usePersistence(options?: PersistenceOptions) {
  if (!IS_DESKTOP) return usePersistenceWeb()
  return useDesktopPersistence(options)
}
