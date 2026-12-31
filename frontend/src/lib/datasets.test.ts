import { afterEach, describe, expect, it, vi } from 'vitest'
import { DATA_SOURCES, facts, formatBytes, matchCount, plain, sorted, type Dataset } from './datasets'

const source = (name: string) => DATA_SOURCES.find((s) => s.name === name)!
const answer = (body: unknown) => vi.stubGlobal('fetch', vi.fn(async () => ({ ok: true, json: async () => body })))
afterEach(() => vi.unstubAllGlobals())

describe('dataset sources', () => {
  it('shows descriptions as short plain text', () => {
    expect(plain('<p>Air <img src=x onerror=alert(1)> quality</p>')).toBe('Air quality')
    expect(plain('a'.repeat(500))).toHaveLength(218)
  })

  it('builds a Socrata CSV link only from a well-formed domain and id', async () => {
    const hit = (domain: string, id: string) => ({ metadata: { domain }, resource: { id, name: 'x' }, permalink: 'javascript:alert(1)' })
    answer({ results: [hit('data.example.gov', 'ab12-cd34'), hit('evil.com/x?', 'ab12-cd34'), hit('data.example.gov', '../etc')] })
    const { results: found } = await source('Socrata portals').search('x')
    expect(found).toHaveLength(1)
    expect(found[0].page).toBe('')
    expect((await found[0].files())[0].url).toBe('https://data.example.gov/resource/ab12-cd34.csv?$limit=500000')
  })

  it('offers only the CSV files of a Zenodo record, over https', async () => {
    const file = (key: string, self: string) => ({ key, size: 10, links: { self } })
    answer({ hits: { hits: [{ id: 1, metadata: { title: 't' }, files: [
      file('a.csv', 'https://zenodo.org/a/content'), file('b.xlsx', 'https://zenodo.org/b/content'), file('c.csv', 'http://zenodo.org/c/content'),
    ] }] } })
    const { results: [d] } = await source('Zenodo').search('x')
    expect((await d.files()).map((f) => f.label)).toEqual(['a.csv'])
  })

  it('leaves gated Hugging Face datasets out', async () => {
    answer([{ id: 'a/open' }, { id: 'a/gated', gated: 'auto' }])
    expect((await source('Hugging Face').search('x')).results.map((d) => d.id)).toEqual(['a/open'])
  })

  it('reports totals and pages where the source does', async () => {
    answer({ results: [], resultSetSize: 3655 })
    expect(await source('Socrata portals').search('x', undefined, 2)).toMatchObject({ total: 3655, more: true })
    expect(vi.mocked(fetch).mock.calls[0][0]).toContain('&offset=10')
    answer(Array.from({ length: 20 }, (_, i) => ({ id: `a/${i}` })))
    const second = await source('Hugging Face').search('x', undefined, 2)
    expect(second.results.map((d) => d.id)[0]).toBe('a/10')
    expect([second.more, second.total]).toEqual([true, undefined])
  })

  it('words counts and facts', () => {
    expect([matchCount(10, 3655, true), matchCount(10, undefined, true), matchCount(3, undefined, false)]).toEqual(['3.7K', '10+', '3'])
    const d = { downloads: 808791, updated: '2026-12-16T19:35:34.000Z', columns: 19 } as Dataset
    expect(facts(d)).toEqual(['19 columns', '808.8K downloads', 'updated 2026-12-16'])
  })

  it('sorts what is loaded, leaving unknowns last', () => {
    const r = [{ id: 'none' }, { id: 'few', downloads: 1 }, { id: 'many', downloads: 9 }] as Dataset[]
    expect(sorted(r, 'downloads').map((d) => d.id)).toEqual(['many', 'few', 'none'])
    expect(sorted(r, 'match')).toBe(r)
  })

  it('names sizes', () => {
    expect([formatBytes(), formatBytes(10), formatBytes(5 * 1024 ** 2)]).toEqual(['size unknown', '1 KB', '5.0 MB'])
  })
})
