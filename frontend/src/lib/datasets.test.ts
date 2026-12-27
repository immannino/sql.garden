import { afterEach, describe, expect, it, vi } from 'vitest'
import { DATA_SOURCES, formatBytes, plain } from './datasets'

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
    const found = await source('Socrata portals').search('x')
    expect(found).toHaveLength(1)
    expect(found[0].page).toBe('')
    expect((await found[0].files())[0].url).toBe('https://data.example.gov/resource/ab12-cd34.csv?$limit=500000')
  })

  it('offers only the CSV files of a Zenodo record, over https', async () => {
    const file = (key: string, self: string) => ({ key, size: 10, links: { self } })
    answer({ hits: { hits: [{ id: 1, metadata: { title: 't' }, files: [
      file('a.csv', 'https://zenodo.org/a/content'), file('b.xlsx', 'https://zenodo.org/b/content'), file('c.csv', 'http://zenodo.org/c/content'),
    ] }] } })
    const [d] = await source('Zenodo').search('x')
    expect((await d.files()).map((f) => f.label)).toEqual(['a.csv'])
  })

  it('leaves gated Hugging Face datasets out', async () => {
    answer([{ id: 'a/open' }, { id: 'a/gated', gated: 'auto' }])
    expect((await source('Hugging Face').search('x')).map((d) => d.id)).toEqual(['a/open'])
  })

  it('names sizes', () => {
    expect([formatBytes(), formatBytes(10), formatBytes(5 * 1024 ** 2)]).toEqual(['size unknown', '1 KB', '5.0 MB'])
  })
})
