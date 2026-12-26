import { describe, expect, it } from 'vitest'
import { codeItems, parseBundle, sqlWarnings, cleanNodes } from './bundle'

const bundle = (...nodes: unknown[]) => parseBundle(JSON.stringify({ version: 1, nodes }))

describe('parseBundle', () => {
  it('rejects other JSON', () => {
    for (const text of ['{}', '[]', 'null', '{"version":2,"nodes":[]}', '{"version":1,"nodes":{}}'])
      expect(() => parseBundle(text), text).toThrow('Not a sql.garden file')
  })
  it('empties code that is not text, so none goes unshown', () => {
    const [q, e] = bundle({ kind: 'query', sql: ['DROP TABLE t'] }, { kind: 'exercise', checks: [{ referenceSql: { a: 1 } }, null] })
    expect(q.sql).toBe('')
    expect(e.checks).toEqual([{ referenceSql: '' }])
    expect(bundle(null, 'x', [1])).toEqual([])
  })
})

describe('card connections', () => {
  it('lists where a card runs, and keeps a garbled one from becoming local', () => {
    const [a, b] = bundle(
      { kind: 'query', name: 'a', sql: 'SELECT 1', connection: { catalog: 'prod', schema: 'public' } },
      { kind: 'query', name: 'b', sql: 'SELECT 1', connection: 'prod' },
    )
    expect(b.connection).toEqual({ catalog: 'unknown', schema: 'main' })
    expect(codeItems([a])[0].warnings).toContain('Runs against prod · public')
  })
})

describe('codeItems', () => {
  it('lists every field the app can run', () => {
    const items = codeItems(bundle(
      { kind: 'query', name: 'q', sql: 'SELECT 1' },
      { kind: 'chart', name: 'c', sql: 'SELECT 2' },
      { kind: 'chart', name: 'linked', sourceId: 'q', sql: '' },
      { kind: 'ingest', name: 'i', mode: 'generator', sql: 'INSERT INTO t SELECT 3', interval: 5 },
      { kind: 'ingest', name: 'u', mode: 'ingestion', url: 'https://example.com/a.csv', targetTable: 't' },
      { kind: 'test', name: 't', sql: 'SELECT 4', interval: 120 },
      { kind: 'exercise', name: 'e', sql: 'SELECT 5', checks: [{ referenceSql: 'SELECT 6' }, { expression: 'sum(a)' }] },
      { kind: 'data', name: 'd', sourceSql: 'SELECT 7', columnCasts: { a: { type: 'DATE', expr: 'a::DATE' } } },
      { kind: 'markdown', name: 'm', content: 'SELECT 8' },
    ))
    expect(items.map((i) => [i.name, i.code, i.runs, i.runsAtOnce])).toEqual([
      ['q', 'SELECT 1', 'Runs when added', true],
      ['c', 'SELECT 2', 'Runs when added', true],
      ['i', 'INSERT INTO t SELECT 3', 'Runs every 5 s', false],
      ['u', 'https://example.com/a.csv → t', 'Runs when you run it', false],
      ['t', 'SELECT 4', 'Runs every 2 min', false],
      ['e', 'SELECT 5', 'Runs when you run it', false],
      ['e', 'SELECT 6', 'Runs when you check your answer', false],
      ['e', 'sum(a)', 'Runs when you check your answer', false],
      ['d', 'SELECT 7', 'Runs when you refresh it', false],
      ['d', 'a → DATE USING (a::DATE)', 'Runs when you refresh it', false],
    ])
    expect(items.filter((i) => i.spoiler).map((i) => i.code)).toEqual(['SELECT 6', 'sum(a)'])
  })
})

describe('sqlWarnings', () => {
  it.each([
    ["SELECT * FROM read_text('/etc/hosts')", ['Uses files or the network']],
    ["SELECT * FROM '~/a.parquet'", ['Uses files or the network']],
    ['SELECT * FROM "data/a.csv"', ['Uses files or the network']],
    ["COPY t TO 'https://example.com/x'", ['Uses files or the network']],
    ["ATTACH 'x.db'", ['Uses files or the network']],
    ['DROP TABLE orders', ['Changes data']],
    ['SELECT a FROM orders -- COPY, DROP', []],
    ['SELECT region, sum(amount) FROM "orders" GROUP BY 1', []],
  ])('%s', (sql, want) => expect(sqlWarnings(sql)).toEqual(want))
})

describe('data cards', () => {
  it('say which connection a refresh runs against', () => {
    const nodes = cleanNodes([{ kind: 'data', name: 'd', sourceSql: 'SELECT 1', sourceConnection: { catalog: 'prod', schema: '' } }])
    expect(codeItems(nodes)[0].warnings[0]).toMatch(/Runs against .*prod/)
  })
})

describe('server connections', () => {
  it('keep their empty schema through cleaning', () => {
    const [n] = cleanNodes([{ kind: 'query', name: 'q', sql: 'SELECT 1', connection: { catalog: 'prod', schema: '' } }])
    expect(n.connection).toEqual({ catalog: 'prod', schema: '' })
  })
})
