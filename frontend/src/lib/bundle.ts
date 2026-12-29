/**
 * Reading a .sql.garden.json bundle, and listing the code in it. Queries and
 * charts run as soon as they're on the canvas, so an import shows its code
 * first (ImportReviewModal) and adds nothing until the user accepts.
 */

import { connectionLabel } from './connection'
import { cleanViews } from './views'
import type { CanvasView } from '../stores/schema'

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type BundleNode = Record<string, any>

/** One card's code in the review. */
export interface CodeItem {
  name: string
  kind: string
  code: string
  /** When it runs once the import is accepted. */
  runs: string
  runsAtOnce: boolean
  warnings: string[]
  /** Gives away an exercise's answer: shown folded. */
  spoiler?: boolean
}

const CODE_FIELDS = ['sql', 'url', 'targetTable', 'sourceSql']

/**
 * The nodes of a bundle's JSON. Code fields that aren't text are emptied, so
 * the review and the canvas always see the same thing.
 */
/** The Explore tabs a bundle carries, if it was exported from one. */
export function bundleTabs(text: string): unknown[] {
  const tabs = JSON.parse(text)?.explore
  return Array.isArray(tabs) ? tabs : []
}

/** The named views a bundle carries, if it was exported from a canvas tab. */
export function bundleViews(text: string): CanvasView[] {
  return cleanViews(JSON.parse(text)?.views).slice(0, 20)
}

export function parseBundle(text: string): BundleNode[] {
  const bundle = JSON.parse(text)
  if (bundle?.version !== 1 || !Array.isArray(bundle.nodes)) throw new Error('Not a sql.garden file (expected version 1)')
  return cleanNodes(bundle.nodes)
}

export function cleanNodes(raw: unknown[]): BundleNode[] {
  return raw.filter((n): n is BundleNode => !!n && typeof n === 'object' && !Array.isArray(n)).map((n) => {
    const node = { ...n }
    for (const f of CODE_FIELDS) if (f in node && typeof node[f] !== 'string') node[f] = ''
    if (node.kind === 'exercise') {
      node.checks = (Array.isArray(node.checks) ? node.checks : []).filter((c: unknown) => !!c && typeof c === 'object').map((c: BundleNode) => {
        const check = { ...c }
        for (const f of ['referenceSql', 'expression']) if (f in check && typeof check[f] !== 'string') check[f] = ''
        return check
      })
    }
    // A garbled connection stays one, so the card fails instead of running locally.
    for (const f of ['connection', 'sourceConnection']) {
      if (node[f] === undefined || node[f] === null) continue
      const c = node[f] as BundleNode
      node[f] = { catalog: String(c?.catalog || 'unknown'), schema: typeof c?.schema === 'string' ? c.schema : 'main' }
    }
    if (node.interval !== undefined && !(Number(node.interval) >= 0)) node.interval = 0
    if (node.columnCasts !== undefined) {
      const casts = node.columnCasts && typeof node.columnCasts === 'object' ? Object.entries(node.columnCasts as BundleNode) : []
      node.columnCasts = Object.fromEntries(casts.filter(([, c]) => typeof c?.type === 'string' && (c.expr === undefined || typeof c.expr === 'string')))
    }
    if (node.columnRenames !== undefined) {
      const renames = node.columnRenames && typeof node.columnRenames === 'object' ? Object.entries(node.columnRenames as BundleNode) : []
      node.columnRenames = Object.fromEntries(renames.filter(([, to]) => typeof to === 'string'))
    }
    if (node.droppedColumns !== undefined) {
      node.droppedColumns = Array.isArray(node.droppedColumns) ? node.droppedColumns.filter((c) => typeof c === 'string') : []
    }
    return node
  })
}

const stripComments = (sql: string) => sql.replace(/--[^\n]*|\/\*[\s\S]*?\*\//g, ' ')

const OUTSIDE = /\b(read_\w+|glob|sniff_csv|parquet_\w+|\w+_scan)\s*\(|\b(COPY|ATTACH|INSTALL|LOAD|EXPORT|IMPORT|SECRET)\b|\b(https?|s3|gcs|r2|az|hf):\/\/|\b(FROM|JOIN)\s*['"][^'"]*[./\\][^'"]*['"]/i
const CHANGES = /\b(INSERT|UPDATE|DELETE|MERGE|TRUNCATE|ALTER|DROP|CREATE\s+OR\s+REPLACE)\b/i

/** What to point out about sql. A hint for the reader, not a guarantee. */
export function sqlWarnings(sql: string): string[] {
  const text = stripComments(sql)
  const out: string[] = []
  if (OUTSIDE.test(text)) out.push('Uses files or the network')
  if (CHANGES.test(text)) out.push('Changes data')
  return out
}

function every(seconds: unknown): string {
  const s = Number(seconds) || 0
  return s > 0 ? `Runs every ${s >= 60 && s % 60 === 0 ? `${s / 60} min` : `${s} s`}` : 'Runs when you run it'
}

/** Every piece of code in nodes that the app could run. */
export function codeItems(nodes: BundleNode[]): CodeItem[] {
  const items: CodeItem[] = []
  for (const n of nodes) {
    const add = (code: string | undefined, runs: string, more: Partial<CodeItem> = {}) => {
      const at = n.connection ?? n.sourceConnection
      const on = at ? [`Runs against ${connectionLabel(at)}`] : []
      if (code?.trim()) items.push({ name: String(n.name ?? 'Untitled'), kind: String(n.kind), code: code.trim(), runs, runsAtOnce: false, warnings: [...on, ...sqlWarnings(code)], ...more })
    }
    switch (n.kind) {
      case 'query':
      case 'chart':
        // A query file's card waits to be run.
        add(n.sql, n.file ? 'Runs when you run it' : 'Runs when added', { runsAtOnce: !n.file })
        break
      case 'ingest':
        if (n.mode !== 'generator') add(n.url && `${n.url} → ${n.targetTable || '?'}`, every(n.interval), { warnings: ['Uses files or the network', 'Changes data'] })
        else add(n.sql, every(n.interval))
        break
      case 'test':
        add(n.sql, every(n.interval))
        break
      case 'exercise':
        add(n.sql, 'Runs when you run it')
        for (const c of n.checks ?? []) {
          add(c.referenceSql, 'Runs when you check your answer', { spoiler: true })
          add(c.expression, 'Runs when you check your answer', { spoiler: true })
        }
        break
      case 'data':
      case 'table':
        add(n.sourceSql, 'Runs when you refresh it')
        for (const [col, c] of Object.entries((n.columnCasts ?? {}) as Record<string, { type: string; expr?: string }>))
          add(`${col} → ${c.type}${c.expr ? ` USING (${c.expr})` : ''}`, 'Runs when you refresh it')
        break
    }
  }
  return items
}
