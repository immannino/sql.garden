// Query variables: $1, $name, @name and sqlc.arg(name).
//
// A variable is replaced by a literal in the SQL before it runs, so a query
// with variables works everywhere a query does: views, copies and server
// queries included. internal/params/params.go is the same thing for the CLI;
// internal/params/testdata/cases.json holds what both must do.

export type Dialect = 'duckdb' | 'postgres'
export type ParamType = 'text' | 'int' | 'number' | 'bool'

export interface Param {
  name: string
  type: ParamType
  default?: string
  /** The default is NULL. */
  null?: boolean
  /** sqlc.narg: empty means NULL. */
  optional?: boolean
}

interface Ref { start: number; end: number; name: string; optional?: boolean }

const sqlcRef = /sqlc\.(n?arg)\(\s*(?:'([A-Za-z_]\w*)'|"([A-Za-z_]\w*)"|([A-Za-z_]\w*))\s*\)/iy
const named = /[$@]([A-Za-z_]\w*)/y
const ordinal = /\$[0-9]+/y
const dollar = /\$(?:[A-Za-z_]\w*)?\$/y
const header = /^--[ \t]*param:[ \t]*(\$?\w+)(?:[ \t]+(text|int|number|bool))?[ \t]*(?:=[ \t]*(.*?))?[ \t\r]*$/
const numeric = /^-?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/
const integer = /^-?\d+$/

const isWord = (c: string) => /[\w\u0080-\uffff]/.test(c)

function at(re: RegExp, sql: string, i: number): RegExpExecArray | null {
  re.lastIndex = i
  return re.exec(sql)
}

/** Finds the variables and the param headers, skipping strings, quoted names and comments. */
function scan(sql: string): { refs: Ref[]; headers: Map<string, Param> } {
  const refs: Ref[] = []
  const headers = new Map<string, Param>()
  const n = sql.length
  const add = (start: number, m: RegExpExecArray, name: string, optional?: boolean) => {
    refs.push({ start, end: start + m[0].length, name, optional })
    return start + m[0].length
  }
  for (let i = 0; i < n;) {
    const c = sql[i]
    const prev = sql[i - 1] ?? ''
    let m: RegExpExecArray | null
    if (c === "'" || c === '"') {
      // E'…' takes backslash escapes.
      const escapes = c === "'" && (prev === 'e' || prev === 'E') && !isWord(sql[i - 2] ?? '')
      for (i++; i < n; i++) {
        if (escapes && sql[i] === '\\') { i++; continue }
        if (sql[i] !== c) continue
        if (sql[i + 1] === c) { i++; continue }
        i++
        break
      }
    } else if (sql.startsWith('--', i)) {
      let end = sql.indexOf('\n', i)
      if (end < 0) end = n
      const line = sql.slice(i, end)
      const h = header.exec(line)
      if (h) {
        const p: Param = { name: h[1], type: (h[2] as ParamType) || 'text' }
        if (line.includes('=')) {
          let v = h[3] ?? ''
          if (v.toLowerCase() === 'null') p.null = true
          else {
            if (v.length >= 2 && v.startsWith("'") && v.endsWith("'")) v = v.slice(1, -1).replaceAll("''", "'")
            p.default = v
          }
        }
        headers.set(p.name, p)
      }
      i = end
    } else if (sql.startsWith('/*', i)) {
      let depth = 1
      for (i += 2; i < n && depth > 0;) {
        if (sql.startsWith('/*', i)) { depth++; i += 2 }
        else if (sql.startsWith('*/', i)) { depth--; i += 2 }
        else i++
      }
    } else if (c === '$' && !isWord(prev)) {
      if ((m = at(dollar, sql, i))) {
        const close = sql.indexOf(m[0], i + m[0].length)
        i = close < 0 ? n : close + m[0].length
      } else if ((m = at(ordinal, sql, i))) i = add(i, m, m[0])
      else if ((m = at(named, sql, i))) i = add(i, m, m[1])
      else i++
    } else if (c === '@' && !isWord(prev) && prev !== '@' && prev !== '<') {
      if ((m = at(named, sql, i))) i = add(i, m, m[1])
      else i++
    } else if ((c === 's' || c === 'S') && !isWord(prev) && prev !== '.') {
      if ((m = at(sqlcRef, sql, i))) i = add(i, m, m[2] ?? m[3] ?? m[4], m[1].toLowerCase() === 'narg')
      else i++
    } else i++
  }
  // A prepared statement's $1 belongs to the database.
  return { refs: /^\s*prepare\b/i.test(sql) ? [] : refs, headers }
}

function collect(refs: Ref[], headers: Map<string, Param>): Param[] {
  const out = new Map<string, Param>()
  for (const r of refs) {
    let p = out.get(r.name)
    if (!p) {
      p = { ...(headers.get(r.name) ?? { name: r.name, type: 'text' as const }), optional: true }
      out.set(r.name, p)
    }
    // Optional only if every use is.
    p.optional = p.optional && !!r.optional
  }
  return [...out.values()]
}

/** A query's variables, in the order they first appear. */
export function listParams(sql: string): Param[] {
  const { refs, headers } = scan(sql)
  return collect(refs, headers)
}

function literal(p: Param, v: string, dialect: Dialect): string {
  if (p.type === 'int' || p.type === 'number') {
    const s = v.trim()
    if ((p.type === 'int' && !integer.test(s)) || !numeric.test(s)) {
      throw new Error(`${p.name} must be a ${p.type === 'int' ? 'whole number' : 'number'}, not "${v}"`)
    }
    // Bracketed, so that 5-@x with a negative x isn't a comment.
    return s.startsWith('-') ? `(${s})` : s
  }
  if (p.type === 'bool') {
    const s = v.trim().toLowerCase()
    if (s === 'true' || s === 'false') return s.toUpperCase()
    throw new Error(`${p.name} must be true or false, not "${v}"`)
  }
  if (v.includes('\0')) throw new Error(`${p.name} can't contain a zero byte`)
  // Untyped, so the database reads it as whatever type it's compared with.
  // E'…' reads the same however the server treats backslashes.
  if (dialect === 'postgres' && v.includes('\\')) return `E'${v.replaceAll('\\', '\\\\').replaceAll("'", "''")}'`
  return `'${v.replaceAll("'", "''")}'`
}

/** Formats a single typed value as a SQL literal using the query-variable quoting rules. */
export function formatParamLiteral(type: ParamType, value: string, dialect: Dialect = 'duckdb'): string {
  return literal({ name: 'value', type }, value, dialect)
}

/**
 * Replaces each variable with a literal: the value given for it, else its
 * default. SQL without variables comes back unchanged.
 */
export function bindParams(sql: string, values: Readonly<Record<string, string>> = {}, dialect: Dialect = 'duckdb'): string {
  const { refs, headers } = scan(sql)
  if (!refs.length) return sql
  const literals = new Map<string, string>()
  const missing: string[] = []
  for (const p of collect(refs, headers)) {
    let v = Object.hasOwn(values, p.name) ? values[p.name] : ''
    if (v === '') {
      if (p.default !== undefined) v = p.default
      else if (p.null || p.optional) { literals.set(p.name, 'NULL'); continue }
      else { missing.push(p.name); continue }
    }
    literals.set(p.name, literal(p, v, dialect))
  }
  if (missing.length) throw new Error(`set a value for ${missing.join(', ')}`)
  let out = ''
  let last = 0
  for (const r of refs) {
    out += sql.slice(last, r.start) + literals.get(r.name)
    last = r.end
  }
  return out + sql.slice(last)
}
