// Server cards set to "Use as table": their result is a DuckDB table named after
// the card. It's pulled when a DuckDB query first needs it, so it's there after
// a restart and for cards that haven't been on screen.
import type { Connection } from '../lib/connection'
import { boundSql } from './useParams'
import { IS_DESKTOP } from '../lib/env'

export interface ServerTableCard { id?: string; name: string; sql: string; connection?: Connection; asTable?: boolean }

let source: () => readonly ServerTableCard[] = () => []
/** Where the cards are looked up; set by the app. */
export function setServerTableSource(cards: typeof source): void { source = cards }

export const isServerTable = (c: ServerTableCard) => !!c.asTable && !!c.connection && !c.connection.schema

/**
 * Whether sql reads from the table name: after FROM, JOIN and the like, or in a
 * list. Comments and text in quotes don't count, nor does schema.name.
 */
export function readsTable(sql: string, name: string): boolean {
  const code = sql.replace(/--[^\n]*|\/\*[\s\S]*?\*\/|'(?:[^']|'')*'/g, ' ')
  const n = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const quoted = `"${n.replace(/"/g, '""')}"`
  const bare = /^[A-Za-z_]\w*$/.test(name) ? `|${n}(?![\\w".])` : ''
  // What may come before it in a FROM list: tables or functions, maybe aliased.
  // A comma anywhere else separates columns or values.
  const item = `(?:"(?:[^"]|"")*"|[\\w.]+)(?:\\s*\\([^()]*\\))?(?:\\s+(?:as\\s+)?(?!(?:where|group|order|having|limit|join|on|union|window|qualify)\\b)\\w+)?`
  return new RegExp(`\\b(?:from|join|table|describe|summarize|pivot|unpivot)\\s+(?:${item}\\s*,\\s*)*(?:${quoted}${bare})`, 'i').test(code)
}

/** Fills a card's table from its server; refresh pulls it again. */
export async function fillServerTable(card: ServerTableCard, refresh: boolean): Promise<void> {
  const { MaterializeServer } = await import('../../bindings/sql.garden/app')
  await MaterializeServer(card.connection!.catalog, card.name, boundSql(card).trim(), refresh)
}

export async function dropServerTable(name: string): Promise<void> {
  if (!IS_DESKTOP) return
  const { DropServerTable } = await import('../../bindings/sql.garden/app')
  await DropServerTable(name)
}

/** Pulls whatever server tables sql reads and DuckDB doesn't have yet. */
export async function ensureServerTables(sql: string): Promise<void> {
  if (!IS_DESKTOP) return
  for (const card of source()) {
    if (!isServerTable(card) || !card.sql.trim() || !readsTable(sql, card.name)) continue
    try {
      await fillServerTable(card, false)
    } catch (e) {
      throw new Error(`${card.name}: ${e instanceof Error ? e.message : String(e)}`)
    }
  }
}
