import { presentation } from '../lib/presentation'
import { useExplore } from './useExplore'
import { toRaw } from 'vue'
import { startDirtyCheckAutosave, type AutoSaver } from '../lib/autosave'
import { useSchemaStore } from '../stores/schema'
import { storageNotice } from '../lib/webTables'
import { webTables } from './useWebTables'
import { useDuckDB } from './useDuckDB'
import type { CanvasNode, ChartNode, MarkdownNode, IngestNode, ExerciseNode, TestNode, Column } from '../stores/schema'

const WEB_CANVAS_KEY = 'sql-garden:canvas:v3'

/** A kept table, loaded again. Empty when it couldn't be. */
interface RestoredTable { columns?: Column[]; rowCount?: number }

export function usePersistenceWeb() {
  const schemaStore = useSchemaStore()
  const { query, getTableInfo } = useDuckDB()

  function serializeNode(node: CanvasNode): Record<string, unknown> {
    if (node.kind === 'table') {
      const { kind, id, name, x, y, color, columns, columnCasts, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, columns, columnCasts, w, h, viewMode, autoSize }
    }
    if (node.kind === 'data') {
      const { kind, id, name, x, y, color, columns, rowCount, sourceId, sourceSql, sourceConnection, columnCasts, columnRenames, droppedColumns, w, h, viewMode, autoSize } = node
      return { kind, id, name, x, y, color, columns, rowCount, sourceId, sourceSql, sourceConnection, columnCasts, columnRenames, droppedColumns, w, h, viewMode, autoSize }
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
    const { kind, id, name, x, y, color, connection, sourceId, sql, chartType, xColumn, yColumn, colorColumn, labelColumn,
            chartLabel, trueText, falseText, trueColor, falseColor, conditions, mermaidCode, matrixColumns,
            tableColumnConfigs, w, h, viewMode, autoSize } = node
    return { kind, id, name, x, y, color, connection, sourceId, sql, chartType, xColumn, yColumn, colorColumn, labelColumn,
             chartLabel, trueText, falseText, trueColor, falseColor, conditions, mermaidCode, matrixColumns,
             tableColumnConfigs, w, h, viewMode, autoSize }
  }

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
    try {
      localStorage.setItem(WEB_CANVAS_KEY, json)
    } catch { /* storage full or denied — silent */ }
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  function restoreNodeEntries(entries: any[], tables: Map<string, RestoredTable>) {
    for (const entry of entries) {
      const kind: string = entry.kind ?? 'table'
      const table = tables.get(entry.name)
      if ((kind === 'table' || kind === 'data') && !table) continue // its data wasn't kept
      try {
        if (kind === 'table' || kind === 'data') {
          const shared = {
            id: entry.id, name: entry.name, x: entry.x, y: entry.y, color: entry.color,
            columns: table!.columns ?? entry.columns ?? [], columnCasts: entry.columnCasts,
            w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode,
          }
          if (kind === 'table') schemaStore.addTable(shared)
          else schemaStore.addDataNode({ ...shared, rowCount: table!.rowCount ?? entry.rowCount, sourceId: entry.sourceId, sourceSql: entry.sourceSql, sourceConnection: entry.sourceConnection, columnRenames: entry.columnRenames, droppedColumns: entry.droppedColumns })
          const rows = table!.rowCount ?? entry.rowCount
          if (rows !== undefined) schemaStore.setRowCount(entry.id, rows)
        } else if (kind === 'query') {
          schemaStore.addQueryNode({ id: entry.id, name: entry.name, x: entry.x, y: entry.y, sql: entry.sql ?? '', connection: entry.connection, asTable: entry.asTable === true || undefined, file: typeof entry.file === 'string' ? entry.file : undefined, color: entry.color, isView: entry.isView ?? false, refreshInterval: entry.refreshInterval, w: entry.w, h: entry.h, autoSize: entry.autoSize === true || undefined, viewMode: entry.viewMode })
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
        }
      } catch (e) {
        console.warn(`Failed to restore node "${entry.name ?? entry.id}":`, e)
      }
    }
    schemaStore.restorePresentation(entries)
  }

  // Puts kept tables back into DuckDB, before anything queries them.
  async function restoreTables(entries: any[]): Promise<Map<string, RestoredTable>> {
    const out = new Map<string, RestoredTable>()
    for (const entry of entries) {
      const kind: string = entry.kind ?? 'table'
      if ((kind !== 'table' && kind !== 'data') || out.has(entry.name)) continue
      try {
        if (!(await webTables.restore(entry.name))) continue
        const safe = String(entry.name).replace(/"/g, '""')
        const count = await query(`SELECT COUNT(*) AS n FROM "${safe}"`)
        out.set(entry.name, { columns: await getTableInfo(entry.name), rowCount: Number(count.rows[0]?.n ?? 0) })
      } catch (e) {
        // The node stays, and so does what was saved, for another try.
        out.set(entry.name, {})
        storageNotice.value = `Couldn't load "${entry.name}": ${e instanceof Error ? e.message : e}`
      }
    }
    return out
  }

  async function loadAll(): Promise<boolean> {
    const raw = localStorage.getItem(WEB_CANVAS_KEY)
    if (!raw) return false

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let saved: any
    try { saved = JSON.parse(raw) } catch { return false }

    // v2 multi-canvas format
    if (saved && typeof saved === 'object' && !Array.isArray(saved) && saved.version === 2) {
      const tabs: Array<{ id: string; name: string; manualOrder?: boolean; views?: unknown; nodes: unknown[] }> = saved.canvases ?? []
      if (!tabs.length) return false
      schemaStore.loadCanvases(tabs.map(t => ({ id: t.id, name: t.name, manualOrder: t.manualOrder, views: t.views })), saved.activeCanvasId ?? tabs[0].id)
      const tables = await restoreTables(tabs.flatMap(t => (Array.isArray(t.nodes) ? t.nodes : [])))
      let total = 0
      for (const tab of tabs) {
        schemaStore.switchCanvas(tab.id)
        const entries = Array.isArray(tab.nodes) ? tab.nodes : []
        restoreNodeEntries(entries, tables)
        total += entries.length
      }
      schemaStore.switchCanvas(saved.activeCanvasId ?? tabs[0].id)
      useExplore().restoreTabs(saved.exploreTabs)
      schemaStore.resetHistory() // restoring isn't an edit: ⌘Z shouldn't remove restored nodes
      schemaStore.setColorCursor(total)
      return total > 0
    }

    // Legacy flat-array format
    if (Array.isArray(saved) && saved.length > 0) {
      const tables = await restoreTables(saved)
      schemaStore.clear()
      restoreNodeEntries(saved, tables)
      schemaStore.setColorCursor(saved.length)
      return saved.length > 0
    }

    return false
  }

  async function saveTable(_name: string): Promise<void> {}
  async function deleteTable(_name: string): Promise<void> {}

  let _autosave: AutoSaver | null = null

  const tableNames = () => toRaw(schemaStore.canvases)
    .flatMap((tab) => tab.nodes)
    .filter((n) => n.kind === 'table' || n.kind === 'data')
    .map((n) => n.name)

  let _tableSync: ReturnType<typeof setInterval> | null = null
  const stopTableSync = () => { if (_tableSync) clearInterval(_tableSync); _tableSync = null }

  function startAutoSave(): void {
    _autosave?.stop()
    _autosave = startDirtyCheckAutosave(serializeCanvases, writeCanvas, 1000)
    stopTableSync()
    // Storage can be blocked (private windows): then nothing is kept, quietly.
    _tableSync = setInterval(() => { webTables.sync(tableNames()).catch(console.warn) }, 1000)
  }

  // Workspace folders are desktop-only; these keep the API the same as desktop.
  async function saveAndStopAutoSave(): Promise<void> {
    _autosave?.flush()
    _autosave?.stop()
    _autosave = null
    stopTableSync()
  }
  function stopAutoSave(): void {
    _autosave?.stop()
    _autosave = null
    stopTableSync()
  }

  // Folders aren't watched in the browser; kept so the API matches desktop.
  async function reloadFromStore(): Promise<{ undoable: boolean }> {
    return { undoable: false }
  }

  async function flushCanvas(): Promise<void> {
    writeCanvas(serializeCanvases())
  }

  return { loadAll, flushCanvas, saveTable, deleteTable, startAutoSave, saveAndStopAutoSave, stopAutoSave, reloadFromStore }
}
