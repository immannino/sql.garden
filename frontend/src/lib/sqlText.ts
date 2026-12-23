// What kind of SQL this is, for Explore's timed re-runs: only reads repeat.
const WRITES = /\b(insert|update|delete|merge|create|drop|alter|truncate|copy|attach|detach|export|import|install|load|call|set|reset|use|vacuum|checkpoint|begin|commit|rollback|nextval)\b/i

/** Comments and quoted text removed, so words inside them don't count. */
export function bare(sql: string): string {
  return sql.replace(/--[^\n]*|\/\*[\s\S]*?\*\/|'(?:[^']|'')*'|"(?:[^"]|"")*"/g, ' ')
}

/**
 * Whether every statement only reads. A guard against a timer repeating a
 * write, not a guarantee: a function a query calls can still have effects.
 */
export function isReadOnly(sql: string): boolean {
  const statements = bare(sql).split(';').map((s) => s.trim()).filter(Boolean)
  return statements.length > 0 && statements.every((s) => /^\(*\s*(select|with|from|values|show|describe|summarize|explain)\b/i.test(s) && !WRITES.test(s))
}
