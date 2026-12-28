import { describe, expect, it } from 'vitest'
import {
  affectedPaneIds,
  canBind,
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
