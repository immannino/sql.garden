// Renaming a column: what else holds its name.

import type { CanvasTab } from '../stores/schema'

export type Casts = Record<string, { type: string; expr: string }>
/** A data card's renames: the column's name in its source SQL → its name now. */
export type Renames = Record<string, string>

const quote = (s: string) => `"${s.replace(/"/g, '""')}"`
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

// Strings and comments are kept as they are; then quoted and bare names.
const TOKEN = /'(?:[^']|'')*'|--[^\n]*|\/\*[\s\S]*?\*\/|"(?:[^"]|"")*"|[A-Za-z_]\w*/g

/** The names used in sql: quoted or bare, not in strings or comments. */
function names(sql: string): string[] {
  return (sql.match(TOKEN) ?? [])
    .filter((t) => !/^('|--|\/\*)/.test(t))
    .map((t) => (t.startsWith('"') ? t.slice(1, -1).replace(/""/g, '"') : t))
}

/** sql with the column's name replaced. A bare word before "(" is a function. */
export function renameInSql(sql: string, from: string, to: string): string {
  return sql.replace(TOKEN, (t: string, at: number) => {
    if (t.startsWith('"')) return same(t.slice(1, -1).replace(/""/g, '"'), from) ? quote(to) : t
    if (/^('|--|\/\*)/.test(t) || !same(t, from) || /^\s*\(/.test(sql.slice(at + t.length))) return t
    return quote(to)
  })
}

export function renameCasts(casts: Casts | undefined, from: string, to: string): Casts | undefined {
  if (!casts) return undefined
  return Object.fromEntries(Object.entries(casts).map(([column, c]) => [
    same(column, from) ? to : column,
    { type: c.type, expr: renameInSql(c.expr ?? '', from, to) },
  ]))
}

export function addRename(renames: Renames | undefined, from: string, to: string): Renames | undefined {
  const next = { ...renames }
  const original = Object.keys(next).find((k) => same(next[k], from)) ?? from
  delete next[original]
  if (original !== to) next[original] = to
  return Object.keys(next).length ? next : undefined
}

export const COLUMN_TYPES = ['VARCHAR', 'DOUBLE', 'DECIMAL(18,2)', 'BIGINT', 'DATE', 'TIMESTAMP', 'BOOLEAN']

/**
 * The USING expression for a type change: text read as a number loses its
 * currency signs, commas and spaces. Anything else that isn't a number, a
 * minus sign's stand-in like (12) included, fails rather than changing value.
 */
export function defaultCastExpr(column: string, from: string, to: string): string {
  if (!/^VARCHAR/i.test(from) || !/^(DOUBLE|BIGINT|DECIMAL)/.test(to)) return ''
  return `regexp_replace(${quote(column)}, '[$€£¥%,\\s]', '', 'g')::${to}`
}

/** What a data card remembers about its columns, to repeat on a fresh copy. */
export interface Reshape { columnRenames?: Renames; droppedColumns?: string[] }

/** Records a dropped column under its name in the source. */
export function addDrop(shape: Reshape, column: string): Reshape {
  const renames = { ...shape.columnRenames }
  const original = Object.keys(renames).find((k) => same(renames[k], column)) ?? column
  delete renames[original]
  return {
    columnRenames: Object.keys(renames).length ? renames : undefined,
    droppedColumns: [...(shape.droppedColumns ?? []), original],
  }
}

/** The SQL that drops and renames a freshly copied table's columns again. */
export function reshapeStatements(table: string, shape: Reshape): string[] {
  return [
    ...(shape.droppedColumns ?? []).map((c) => `ALTER TABLE ${quote(table)} DROP COLUMN ${quote(c)}`),
    ...renameStatements(table, shape.columnRenames),
  ]
}

/** The SQL that renames a freshly copied table's columns again. */
export function renameStatements(table: string, renames: Renames | undefined): string[] {
  const entries = Object.entries(renames ?? {})
  const rename = (from: string, to: string) => `ALTER TABLE ${quote(table)} RENAME COLUMN ${quote(from)} TO ${quote(to)}`
  // By way of a spare name, so that two columns can have swapped.
  return [
    ...entries.map(([from], i) => rename(from, `__renaming_${i}`)),
    ...entries.map(([, to], i) => rename(`__renaming_${i}`, to)),
  ]
}

/** The cards whose SQL names both the table and the column. */
export function cardsNaming(canvases: CanvasTab[], table: string, column: string): string[] {
  const out: string[] = []
  for (const canvas of canvases) {
    for (const node of canvas.nodes) {
      if (!('sql' in node) || typeof node.sql !== 'string') continue
      if ('connection' in node && node.connection) continue // runs on a server
      const used = names(node.sql)
      if (used.some((n) => same(n, table)) && used.some((n) => same(n, column))) out.push(node.name)
    }
  }
  return out
}
