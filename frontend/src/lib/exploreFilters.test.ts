import { describe, expect, it } from 'vitest'
import {
  affectedPaneIds,
  canBind,
  coerceTabFilterValue,
  collectTabFilters,
  filterPlaceholder,
  hasActiveOverride,
  panesUsingNames,
  validateTabFilters,
} from './exploreFilters'

describe('collectTabFilters', () => {
  it('merges variables with the same name across panes and skips positional params', () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: '-- param: region = US\nSELECT * FROM a WHERE region = @region AND id = $1' },
      { paneId: 'q2', sql: '-- param: region = US\n-- param: limit int = 10\nSELECT * FROM b WHERE region = $region LIMIT @limit' },
      { paneId: 'q3', sql: 'SELECT 1' },
    ])
    expect(filters.map((f) => ({ name: f.name, type: f.type, default: f.default, paneIds: f.paneIds }))).toEqual([
      { name: 'region', type: 'text', default: 'US', paneIds: ['q1', 'q2'] },
      { name: 'limit', type: 'int', default: '10', paneIds: ['q2'] },
    ])
  })

  it('prefers the stricter type when panes share a variable name', () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: 'SELECT * FROM a LIMIT @n' },
      { paneId: 'q2', sql: '-- param: n int = 5\nSELECT * FROM b LIMIT @n' },
    ])
    expect(filters[0].type).toBe('int')
    expect(filters[0].default).toBeUndefined()
    expect(filterPlaceholder(filters[0])).toBe('int')
  })

  it('marks mixed defaults when panes declare different defaults', () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: '-- param: region = US\nSELECT @region' },
      { paneId: 'q2', sql: '-- param: region = EU\nSELECT @region' },
    ])
    expect(filters[0].default).toBeUndefined()
    expect(filters[0].mixedDefaults).toBe(true)
    expect(filterPlaceholder(filters[0])).toBe('default')
  })

  it('handles null and optional sqlc.narg defaults', () => {
    const filters = collectTabFilters([
      { paneId: 'q1', sql: 'SELECT sqlc.narg(tag)' },
      { paneId: 'q2', sql: '-- param: x = null\nSELECT @x' },
    ])
    expect(filterPlaceholder(filters[0])).toBe('NULL')
    expect(filterPlaceholder(filters[1])).toBe('NULL')
  })
})

describe('validateTabFilters', () => {
  const filters = collectTabFilters([
    { paneId: 'q1', sql: '-- param: q text\n-- param: limit int\n-- param: rate number\n-- param: active bool\nSELECT @q, @limit, @rate, @active' },
  ])

  it('accepts valid values for all four types and empty values', () => {
    expect(validateTabFilters(filters, {})).toEqual({})
    expect(validateTabFilters(filters, { q: "O'Brien", limit: '-42', rate: '3.14e-2', active: 'true' })).toEqual({})
    expect(validateTabFilters(filters, { active: 'false' })).toEqual({})
  })

  it('reports clear errors for invalid int, number, bool, and zero-byte text', () => {
    const errors = validateTabFilters(filters, {
      q: 'bad\0text',
      limit: '3.5',
      rate: 'abc',
      active: 'yes',
    })
    expect(errors.q).toContain('zero byte')
    expect(errors.limit).toContain('whole number')
    expect(errors.rate).toContain('number')
    expect(errors.active).toContain('true or false')
  })

  it('validates against all pane types when a variable is shared with different types', () => {
    const mixed = collectTabFilters([
      { paneId: 'q1', sql: 'SELECT @n' },
      { paneId: 'q2', sql: '-- param: n int\nSELECT @n' },
    ])
    expect(validateTabFilters(mixed, { n: 'abc' }).n).toContain('whole number')
    expect(validateTabFilters(mixed, { n: '12' })).toEqual({})
  })
})

describe('affectedPaneIds', () => {
  const filters = collectTabFilters([
    { paneId: 'q1', sql: 'SELECT @region' },
    { paneId: 'q2', sql: 'SELECT @region, @status' },
    { paneId: 'q3', sql: 'SELECT @status' },
  ])

  it('returns only panes using changed variables', () => {
    expect(affectedPaneIds(filters, {}, { region: 'EU' })).toEqual(['q1', 'q2'])
    expect(affectedPaneIds(filters, { region: 'EU' }, { region: 'EU', status: 'open' })).toEqual(['q2', 'q3'])
  })

  it('returns panes using active variables when nothing changed (e.g. saved filters after restart)', () => {
    expect(affectedPaneIds(filters, { region: 'EU' }, { region: 'EU' })).toEqual(['q1', 'q2'])
  })

  it('returns panes whose filter was cleared back to empty', () => {
    expect(affectedPaneIds(filters, { region: 'EU' }, { region: '' })).toEqual(['q1', 'q2'])
  })

  it('returns empty when nothing is changed or active', () => {
    expect(affectedPaneIds(filters, {}, {})).toEqual([])
  })
})

describe('helpers', () => {
  it('checks active overrides and bindability', () => {
    expect(hasActiveOverride('SELECT @region, $1', { region: 'EU' })).toBe(true)
    expect(hasActiveOverride('SELECT @region, $1', { region: '' })).toBe(false)
    expect(hasActiveOverride('SELECT $1', { '$1': 'x' })).toBe(false)
    expect(canBind('-- param: region = US\nSELECT @region', {})).toBe(true)
    expect(canBind('SELECT @region', {})).toBe(false)
    expect(canBind('SELECT @region', { region: 'EU' })).toBe(true)
    expect(panesUsingNames(collectTabFilters([{ paneId: 'p1', sql: 'SELECT @a' }]), new Set(['a']))).toEqual(['p1'])
  })
})

describe('coerceTabFilterValue', () => {
  const filters = collectTabFilters([
    { paneId: 'q1', sql: '-- param: q text\n-- param: limit int\n-- param: rate number\n-- param: active bool\nSELECT @q, @limit, @rate, @active' },
  ])
  const byName = Object.fromEntries(filters.map((f) => [f.name, f]))

  it('converts valid values for text, int, number, and bool', () => {
    expect(coerceTabFilterValue(byName.q, "O'Brien")).toBe("O'Brien")
    expect(coerceTabFilterValue(byName.q, 42)).toBe('42')
    expect(coerceTabFilterValue(byName.q, new Date('2026-01-15T00:00:00.000Z'))).toBe('2026-01-15T00:00:00.000Z')
    expect(coerceTabFilterValue(byName.limit, -7)).toBe('-7')
    expect(coerceTabFilterValue(byName.limit, BigInt(99))).toBe('99')
    expect(coerceTabFilterValue(byName.rate, 3.14)).toBe('3.14')
    expect(coerceTabFilterValue(byName.active, true)).toBe('true')
    expect(coerceTabFilterValue(byName.active, false)).toBe('false')
    expect(coerceTabFilterValue(byName.active, 'TRUE')).toBe('true')
  })

  it('rejects null, undefined, empty string, non-finite numbers, invalid dates, and type mismatches', () => {
    expect(coerceTabFilterValue(byName.q, null)).toBeNull()
    expect(coerceTabFilterValue(byName.q, undefined)).toBeNull()
    expect(coerceTabFilterValue(byName.q, '')).toBeNull()
    expect(coerceTabFilterValue(byName.q, 'bad\0val')).toBeNull()
    expect(coerceTabFilterValue(byName.q, Number.NaN)).toBeNull()
    expect(coerceTabFilterValue(byName.q, Number.POSITIVE_INFINITY)).toBeNull()
    expect(coerceTabFilterValue(byName.q, new Date('invalid'))).toBeNull()
    expect(coerceTabFilterValue(byName.limit, 3.5)).toBeNull()
    expect(coerceTabFilterValue(byName.limit, 'abc')).toBeNull()
    expect(coerceTabFilterValue(byName.limit, true)).toBeNull()
    expect(coerceTabFilterValue(byName.rate, 'abc')).toBeNull()
    expect(coerceTabFilterValue(byName.active, 'yes')).toBeNull()
    expect(coerceTabFilterValue(byName.active, 1)).toBeNull()
  })

  it('enforces all pane types for shared variables', () => {
    const [mixed] = collectTabFilters([
      { paneId: 'q1', sql: 'SELECT @n' },
      { paneId: 'q2', sql: '-- param: n int\nSELECT @n' },
    ])
    expect(coerceTabFilterValue(mixed, 12)).toBe('12')
    expect(coerceTabFilterValue(mixed, 'abc')).toBeNull()
    expect(coerceTabFilterValue(mixed, 1.5)).toBeNull()
  })
})
