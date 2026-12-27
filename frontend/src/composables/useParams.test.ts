// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import { boundSql, copyParamValues, loadParams, paramValues, setParamValue, withHeaders } from './useParams'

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
})
