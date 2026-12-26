/**
 * Whether a column_value check's result is the expected one. A number is
 * compared within a tolerance, however it was written: the check editor gives
 * text. NULL is no number, so it never passes as 0.
 */
export function matchesValue(actual: unknown, expected: unknown, tolerance = 0.001): boolean {
  if (String(actual) === String(expected)) return true
  const want = typeof expected === 'string' && expected.trim() !== '' ? Number(expected) : expected
  if (typeof want !== 'number' || Number.isNaN(want) || actual === null || actual === undefined || actual === '') return false
  return Math.abs(Number(actual) - want) <= tolerance
}
