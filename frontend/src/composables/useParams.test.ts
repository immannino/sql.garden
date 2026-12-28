// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import {
  boundSql,
  clearParamValues,
  copyParamValues,
  loadParams,
  paramValues,
  setParamValue,
  setParamValues,
  tabParams,
  withHeaders,
} from './useParams'

describe('typed values', () => {
  beforeEach(() => { localStorage.clear(); loadParams('test') })

  it('are kept per workspace', () => {
    setParamValue('a', 'x', '1')
    loadParams('other')
    expect(paramValues('a')).toEqual({})
    loadParams('test')
    expect(paramValues('a')).toEqual({ x: '1' })
  })

  it('follow the SQL to a new card', () => {
    setParamValue('pane:1', 'x', '1')
    copyParamValues('pane:1', 'card')
    expect(boundSql({ id: 'card', sql: 'SELECT @x' })).toBe("SELECT '1'")
  })

  it('a selection keeps the types and defaults of the whole query', () => {
    const whole = '-- param: n int = 3\nSELECT 1;\nSELECT @n'
    expect(boundSql({ sql: whole }, withHeaders('SELECT @n', whole))).toBe('-- param: n int = 3\nSELECT 3')
    expect(withHeaders(whole, whole)).toBe(whole)
    expect(withHeaders('-- param: n int = 3\nSELECT @n', whole)).toBe('-- param: n int = 3\nSELECT @n')
  })

  it('are quoted for Postgres on a server connection', () => {
    setParamValue('a', 'x', 'a\\b')
    expect(boundSql({ id: 'a', sql: 'SELECT @x', connection: { catalog: 'db', schema: '' } })).toBe("SELECT E'a\\\\b'")
  })

  it('prefers non-empty overrides over card values, and falls back when empty', () => {
    setParamValue('a', 'region', 'US')
    setParamValue('a', 'limit', '10')
    const sql = '-- param: region = ALL\n-- param: limit int = 5\nSELECT @region, @limit'
    expect(boundSql({ id: 'a', sql }, sql, { region: 'EU', limit: '' })).toBe(
      "-- param: region = ALL\n-- param: limit int = 5\nSELECT 'EU', 10",
    )
    expect(boundSql({ id: 'a', sql, connection: { catalog: 'db', schema: '' } }, sql, { region: 'a\\b' })).toBe(
      "-- param: region = ALL\n-- param: limit int = 5\nSELECT E'a\\\\b', 10",
    )
  })

  it('keeps card values across a reload, but not tab filters', () => {
    setParamValue('a', 'region', 'US')
    setParamValues(tabParams('tab-1'), { region: 'EU' })
    loadParams('test')
    expect(paramValues('a')).toEqual({ region: 'US' })
    expect(paramValues(tabParams('tab-1'))).toEqual({})
  })

  it('stores and clears tab filter values under tab:<tabId>', () => {
    const id = tabParams('tab-1')
    expect(id).toBe('tab:tab-1')
    setParamValues(id, { region: 'EU', empty: '' })
    expect(paramValues(id)).toEqual({ region: 'EU' })
    clearParamValues(id)
    expect(paramValues(id)).toEqual({})
  })
})
