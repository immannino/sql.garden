export const isBlank = (v: unknown) => v === null || v === undefined || String(v).trim() === ''

/** The column type for pasted values. Blanks say nothing about it. */
export function inferSqlType(col: string, rows: Record<string, unknown>[]): string {
  const vals = rows.map((r) => r[col]).filter((v) => !isBlank(v))
  if (vals.length === 0) return 'VARCHAR'
  if (vals.every((v) => typeof v === 'boolean')) return 'BOOLEAN'
  const nums = vals.map((v) => Number(String(v)))
  if (nums.every((n) => Number.isFinite(n))) return nums.every((n) => Number.isInteger(n)) ? 'BIGINT' : 'DOUBLE'
  return 'VARCHAR'
}
