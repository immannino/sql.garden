// What lang-sql doesn't suggest: a column typed without its table's name,
// columns inside a subquery, and tables outside the search path.
import type { Completion, CompletionSource } from '@codemirror/autocomplete'

type Schema = Record<string, readonly string[]>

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
  const one = String.raw`(${TABLE})(?:\s+(?:as\s+)?(${NAME}))?`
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

export function columnSource(schema: Schema): CompletionSource {
  const names = new Map(Object.keys(schema).map((k) => [k.toLowerCase(), k]))
  const columns = (table: string) => schema[table] ?? schema[names.get(table.toLowerCase()) ?? ''] ?? []
  // Tables only reachable as schema.table.
  const hidden = Object.keys(schema).filter((k) => k.includes('.') && !(k.slice(k.indexOf('.') + 1) in schema))

  return (context) => {
    const doc = context.state.doc.toString()
    const clean = blank(doc)
    const pos = context.pos
    if (pos > 0 && clean[pos - 1] === '\0') return null // in a comment or string

    const word = context.matchBefore(/"?\w*/)
    const from = word?.from ?? pos
    const typed = word?.text ?? ''
    const before = clean.slice(0, from)
    const start = before.lastIndexOf(';') + 1
    const end = clean.indexOf(';', pos)
    const statement = clean.slice(start, end < 0 ? clean.length : end)
    const quoted = typed.startsWith('"')
    const column = (name: string, detail?: string): Completion => {
      const label = quoted ? `"${name}"` : name
      const apply = quoted ? label : written(name)
      return { label, type: 'property', ...(detail && { detail }), ...(apply !== label && { apply }) }
    }

    const qualifier = new RegExp(String.raw`(${TABLE})\.$`).exec(before)?.[1]
    if (qualifier) {
      // lang-sql reads the statement's own aliases, but not a subquery's.
      const depth = [...before.slice(start)].reduce((d, c) => d + (c === '(' ? 1 : c === ')' ? -1 : 0), 0)
      const table = depth > 0 ? references(statement).get(unquote(qualifier).toLowerCase()) : undefined
      const options = table ? columns(table).map((c) => column(c)) : []
      return options.length ? { from, options, validFor: /^"?\w*$/ } : null
    }
    if (!typed && !context.explicit) return null

    if (/\b(?:from|join|update|into)\s+$/i.test(before)) {
      const options = hidden.map((k): Completion => {
        const [s, ...t] = k.split('.')
        const apply = `${written(s)}.${written(t.join('.'))}`
        return { label: k, type: 'type', ...(apply !== k && { apply }), boost: -1 }
      })
      return options.length ? { from, options, validFor: /^\w*$/ } : null
    }

    const seen = new Set<string>()
    const options: Completion[] = []
    for (const table of new Set(references(statement).values())) {
      for (const name of columns(table)) {
        if (seen.has(name)) continue
        seen.add(name)
        options.push({ ...column(name, table), boost: 1 })
      }
    }
    return options.length ? { from, options, validFor: /^"?\w*$/ } : null
  }
}
