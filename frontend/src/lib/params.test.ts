import { describe, expect, it } from 'vitest'
// The CLI runs the same cases (internal/params).
import cases from '../../../internal/params/testdata/cases.json'
import { bindParams, listParams, type Dialect } from './params'

interface Case { name: string; sql: string; values: Record<string, string>; dialect: Dialect; out?: string; error?: string; params?: string[] }

describe('query variables', () => {
  it.each(cases as unknown as Case[])('$name', (c) => {
    if (c.params) expect(listParams(c.sql).map((p) => p.name)).toEqual(c.params)
    if (c.error) expect(() => bindParams(c.sql, c.values, c.dialect)).toThrow(c.error)
    else expect(bindParams(c.sql, c.values, c.dialect)).toBe(c.out)
  })
})
