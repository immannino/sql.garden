// What lang-sql doesn't suggest: a column typed without its table's name,
// columns inside a subquery or from a CTE, and tables outside the search path.
import type { Completion, CompletionSource } from '@codemirror/autocomplete'
import { toRaw } from 'vue'

type Schema = Record<string, readonly string[]>

/** A table by both its names: `bare` where search_path finds it. */
export interface TableName { full: string; bare?: string }

/** What a server knows beyond its names. */
export interface SchemaExtras {
  /** Foreign keys: `from.columns[i]` refers to `to.references[i]`. */
  joins: { from: TableName; columns: string[]; to: TableName; references: string[] }[]
  enums: { table: TableName; column: string; values: string[] }[]
  functions: string[]
}

const extras = new WeakMap<object, SchemaExtras>()
/** Attached to the schema itself, so editors need nothing more passed to them. */
export const setExtras = (schema: Schema, more: SchemaExtras) => extras.set(schema, more)

const isNamed = (t: TableName, name: string) =>
  [t.full, t.bare].some((n) => n?.toLowerCase() === name.toLowerCase())

const NAME = String.raw`(?:"[^"]+"|[A-Za-z_]\w*)`
const TABLE = String.raw`${NAME}(?:\.${NAME})?`
// Words that can follow a table name and so aren't its alias.
const NOT_ALIAS = new Set('where on using join left right inner outer full cross natural lateral group order having limit offset union intersect except set values select returning window for as and or'.split(' '))

const unquote = (s: string) => s.replace(/"/g, '')
/** A name as it has to be written: quoted unless it's plain lower case. */
const written = (s: string) => (/^[a-z_][a-z0-9_]*$/.test(s) ? s : `"${s}"`)

/** The SQL with comments and strings blanked, so their words aren't read. */
function blank(sql: string): string {
  return sql.replace(/--[^\n]*|\/\*[\s\S]*?(\*\/|$)|'(?:[^']|'')*('|$)/g, (m) => '\0'.repeat(m.length))
}

/** Tables the statement reads or writes, by the names it can call them. */
function references(statement: string): Map<string, string> {
  const out = new Map<string, string>()
  const one = String.raw`(?:only\s+)?(${TABLE})(?:\s+(?:as\s+)?(${NAME}))?`
  const list = new RegExp(String.raw`\b(?:from|join|update|into)\s+`, 'gi')
  const item = new RegExp(String.raw`^\s*${one}\s*(,)?`, 'i')
  for (const m of statement.matchAll(list)) {
    let rest = statement.slice(m.index + m[0].length)
    for (let next = item.exec(rest); next; next = item.exec(rest)) {
      const [all, table, alias, comma] = next
      const name = unquote(table)
      out.set(name.split('.').pop()!.toLowerCase(), name)
      if (alias && !NOT_ALIAS.has(alias.toLowerCase())) out.set(unquote(alias).toLowerCase(), name)
      if (!comma) break
      rest = rest.slice(all.length)
    }
  }
  return out
}

/** The text inside the parentheses opening at `open`, and where they close. */
function group(sql: string, open: number): [string, number] {
  for (let i = open, depth = 0; i < sql.length; i++) {
    if (sql[i] === '(') depth++
    else if (sql[i] === ')' && !--depth) return [sql.slice(open + 1, i), i]
  }
  return [sql.slice(open + 1), sql.length]
}

/** What a query's select list calls its columns; `*` is returned as written. */
function selected(body: string): string[] {
  const items: string[] = []
  const start = /^\s*select\s+(?:distinct\s+)?/i.exec(body)?.[0].length
  if (start === undefined) return []
  let item = ''
  for (let i = start, depth = 0; i < body.length; i++) {
    const c = body[i]
    if (c === '(') depth++
    else if (c === ')') depth--
    if (!depth && /^\s(from|union|intersect|except)\b/i.test(body.slice(i))) break
    if (!depth && c === ',') { items.push(item); item = '' }
    else item += c
  }
  items.push(item)
  return items.flatMap((raw) => {
    const t = raw.trim()
    if (t === '*' || t.endsWith('.*')) return ['*']
    // "expr AS name", "expr name", or a column by itself.
    const named = new RegExp(String.raw`(?:\bas\s+|[\w")\]]\s+)(${NAME})$`, 'i').exec(t) ?? new RegExp(String.raw`^(?:${NAME}\.)*(${NAME})$`).exec(t)
    return named && !/^(end|null|true|false)$/i.test(named[1]) ? [unquote(named[1])] : []
  })
}

/** The statement's CTEs, by lower-cased name, with their columns. */
function ctes(statement: string, columns: (table: string) => readonly string[]): Map<string, { name: string; columns: string[]; from: number; to: number }> {
  const out = new Map<string, { name: string; columns: string[]; from: number; to: number }>()
  const head = new RegExp(String.raw`(?:\bwith\s+(?:recursive\s+)?|\)\s*,\s*)(${NAME})\s*(\([^()]*\))?\s*as\s*(?:(?:not\s+)?materialized\s*)?\(`, 'gi')
  for (const m of statement.matchAll(head)) {
    const open = m.index + m[0].length - 1
    const [body, close] = group(statement, open)
    const listed = m[2]?.slice(1, -1).split(',').map((c) => unquote(c.trim()))
    // An earlier CTE can be read by a later one.
    const read = (t: string) => out.get(t.toLowerCase())?.columns ?? columns(t)
    const found = listed ?? selected(body).flatMap((c) =>
      c === '*' ? [...new Set(references(body).values())].flatMap((t) => [...read(t)]) : [c])
    out.set(unquote(m[1]).toLowerCase(), { name: unquote(m[1]), columns: [...new Set(found)], from: open + 1, to: close })
  }
  return out
}

export function columnSource(schema: Schema): CompletionSource {
  const names = new Map(Object.keys(schema).map((k) => [k.toLowerCase(), k]))
  const stored = (table: string) => schema[table] ?? schema[names.get(table.toLowerCase()) ?? ''] ?? []
  // Tables only reachable as schema.table.
  const hidden = Object.keys(schema).filter((k) => k.includes('.') && !(k.slice(k.indexOf('.') + 1) in schema))

  const more = extras.get(toRaw(schema))

  /** The names a statement calls each table by, its alias where it has one. */
  function called(statement: string): [string, string][] {
    const out = new Map<string, string>()
    for (const [name, table] of references(statement)) out.set(table, name === table.split('.').pop()!.toLowerCase() ? table : name)
    return [...out].map(([table, name]) => [table, name])
  }

  /** Join conditions the foreign keys give between the statement's tables. */
  function conditions(statement: string): Completion[] {
    const tables = called(statement)
    const side = (name: string, columns: string[]) => columns.map((c) => `${name.split('.').map(written).join('.')}.${written(c)}`)
    const found = (more?.joins ?? []).flatMap((join) =>
      tables.filter(([t]) => isNamed(join.from, t)).flatMap(([, from]) =>
        tables.filter(([t, to]) => isNamed(join.to, t) && to !== from).map(([, to]) => {
          const theirs = side(to, join.references)
          return side(from, join.columns).map((c, i) => `${c} = ${theirs[i]}`).join(' AND ')
        })))
    return [...new Set(found)].map((label) => ({ label, type: 'text', detail: 'foreign key', boost: 3 }))
  }

  /** The values of an enum column, inside the quotes it's compared with. */
  function values(before: string, statement: string) {
    const typed = /'((?:[^']|'')*)$/.exec(before)?.[1]
    if (typed === undefined) return null
    const head = before.slice(0, before.length - typed.length - 1)
    const column = new RegExp(String.raw`(?:(${NAME})\.)?(${NAME})\s*(?:=|<>|!=|\bin\s*\((?:\s*'(?:[^']|'')*'\s*,)*)\s*$`, 'i').exec(head)
    if (!column) return null
    const [, qualifier, name] = column
    const refs = references(statement)
    const tables = qualifier ? [refs.get(unquote(qualifier).toLowerCase()) ?? ''] : [...new Set(refs.values())]
    const options = (more?.enums ?? [])
      .filter((e) => e.column === unquote(name) && tables.some((t) => isNamed(e.table, t)))
      .flatMap((e) => e.values)
      .map((v): Completion => ({ label: v, type: 'enum', apply: v.replace(/'/g, "''") }))
    return options.length ? { from: before.length - typed.length, options } : null
  }

  const functions = (more?.functions ?? []).map((label): Completion => ({ label, type: 'function', detail: 'server', boost: -1 }))

  return (context) => {
    const doc = context.state.doc.toString()
    const clean = blank(doc)
    const pos = context.pos
    if (pos > 0 && clean[pos - 1] === '\0') {
      // In a comment or string: only an enum's value is worth suggesting.
      if (!more?.enums.length) return null
      let open = pos - 1
      while (open > 0 && clean[open - 1] === '\0') open--
      if (doc[open] !== "'") return null
      const start = clean.lastIndexOf(';', open) + 1
      const end = clean.indexOf(';', pos)
      return values(doc.slice(0, pos), clean.slice(start, end < 0 ? clean.length : end))
    }

    const word = context.matchBefore(/"?\w*/)
    const from = word?.from ?? pos
    const typed = word?.text ?? ''
    const before = clean.slice(0, from)
    const start = before.lastIndexOf(';') + 1
    const end = clean.indexOf(';', pos)
    const statement = clean.slice(start, end < 0 ? clean.length : end)
    const own = ctes(statement, stored)
    const columns = (table: string) => own.get(table.toLowerCase())?.columns ?? stored(table)
    const quoted = typed.startsWith('"')
    const column = (name: string, detail?: string): Completion => {
      const label = quoted ? `"${name}"` : name
      const apply = quoted ? label : written(name)
      return { label, type: 'property', ...(detail && { detail }), ...(apply !== label && { apply }) }
    }

    const qualifier = new RegExp(String.raw`(${TABLE})\.$`).exec(before)?.[1]
    if (qualifier) {
      // lang-sql reads the statement's own aliases, but not a subquery's or a CTE's.
      const depth = [...before.slice(start)].reduce((d, c) => d + (c === '(' ? 1 : c === ')' ? -1 : 0), 0)
      const named = references(statement).get(unquote(qualifier).toLowerCase())
      const table = named && (depth > 0 || own.has(named.toLowerCase())) ? named : undefined
      const options = table ? columns(table).map((c) => column(c)) : []
      return options.length ? { from, options, validFor: /^"?\w*$/ } : null
    }
    if (!typed && !context.explicit) return null

    if (/\b(?:from|join|update|into)\s+$/i.test(before)) {
      const local = [...own.values()].map((c): Completion => ({ ...column(c.name), type: 'type' }))
      const options = local.concat(hidden.map((k): Completion => {
        const [s, ...t] = k.split('.')
        const apply = `${written(s)}.${written(t.join('.'))}`
        return { label: k, type: 'type', ...(apply !== k && { apply }), boost: -1 }
      }))
      return options.length ? { from, options, validFor: /^\w*$/ } : null
    }

    const seen = new Set<string>()
    const options: Completion[] = /\bon\s+$/i.test(before) ? conditions(statement) : []
    // What another CTE reads isn't in reach here.
    let visible = statement
    for (const c of own.values()) {
      if (pos - start < c.from || pos - start > c.to) visible = visible.slice(0, c.from) + ' '.repeat(c.to - c.from) + visible.slice(c.to)
    }
    for (const table of new Set(references(visible).values())) {
      for (const name of columns(table)) {
        if (seen.has(name)) continue
        seen.add(name)
        options.push({ ...column(name, table), boost: 1 })
      }
    }
    if (typed.length >= 2) options.push(...functions)
    // No validFor below two letters, so the server's functions join at the second.
    return options.length ? { from, options, ...(typed.length >= 2 || !functions.length ? { validFor: /^"?\w*$/ } : {}) } : null
  }
}
