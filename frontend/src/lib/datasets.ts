// Searching public data catalogs. Each source is asked straight from the
// window (they all allow that), and only when the user searches. Everything
// that comes back was written by strangers: show it as text, fetch only https.

export interface DataFile {
  label: string
  url: string
  bytes?: number
}

export interface Dataset {
  source: string
  id: string
  title: string
  description: string
  license?: string
  /** Its page on the source's site. */
  page: string
  // What the source says about it, for comparing results. Any may be missing.
  updated?: string
  downloads?: number
  bytes?: number
  columns?: number
  /** A range of rows, as the source words it. */
  rows?: string
  fileCount?: number
  /** Files that can be imported; none when the source needs its own site for that. */
  files: () => Promise<DataFile[]>
}

export interface SearchPage {
  results: Dataset[]
  /** Matches across all pages, when the source says. */
  total?: number
  more: boolean
}

export interface DataSource {
  name: string
  /** Pages count from 1. */
  search: (q: string, signal?: AbortSignal, page?: number) => Promise<SearchPage>
}

const LIMIT = 10
/** Rows asked of a Socrata portal, which would otherwise send 1,000. */
export const SOCRATA_ROWS = 500_000

/* eslint-disable @typescript-eslint/no-explicit-any */
async function getJson(url: string, signal?: AbortSignal): Promise<any> {
  const res = await fetch(url, { signal })
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res.json()
}

const https = (url: unknown) => (typeof url === 'string' && url.startsWith('https://') ? url : '')

const count = (n: unknown) => {
  const v = Number(n)
  return n !== null && n !== '' && Number.isFinite(v) && v >= 0 ? v : undefined
}
const date = (d: unknown) => (typeof d === 'string' && !Number.isNaN(Date.parse(d)) ? d : undefined)

/** A source's description as one short line of plain text. */
export function plain(text: unknown): string {
  const t = String(text ?? '').replace(/<[^>]*>/g, ' ').replace(/&nbsp;/g, ' ').replace(/\s+/g, ' ').trim()
  return t.length > 220 ? `${t.slice(0, 217)}…` : t
}

const huggingFace: DataSource = {
  name: 'Hugging Face',
  async search(q, signal, page = 1) {
    const list = await getJson(`https://huggingface.co/api/datasets?search=${encodeURIComponent(q)}&limit=${LIMIT * page}&sort=downloads&full=true`, signal) as any[]
    const results = list.slice(LIMIT * (page - 1)).filter((d) => !d.gated && !d.private).map((d) => ({
      source: this.name, id: d.id, title: d.id, description: plain(d.description),
      updated: date(d.lastModified), downloads: count(d.downloads),
      rows: (d.tags as unknown[] | undefined)?.map(String).find((t) => t.startsWith('size_categories:'))?.slice('size_categories:'.length),
      license: d.cardData?.license ? String(d.cardData.license) : undefined,
      page: `https://huggingface.co/datasets/${d.id}`,
      // The site keeps a Parquet copy of most datasets.
      files: async () => {
        const r = await getJson(`https://datasets-server.huggingface.co/parquet?dataset=${encodeURIComponent(d.id)}`)
        return (r.parquet_files as any[]).map((f) => ({ label: `${f.config} / ${f.split} / ${f.filename}`, url: https(f.url), bytes: f.size })).filter((f) => f.url)
      },
    }))
    return { results, more: list.length === LIMIT * page }
  },
}

const ourWorldInData: DataSource = {
  name: 'Our World in Data',
  async search(q, signal, page = 1) {
    const r = await getJson(`https://ourworldindata.org/api/search?q=${encodeURIComponent(q)}&type=charts&hitsPerPage=${LIMIT}&page=${page - 1}`, signal)
    const results = (r.results as any[]).filter((d) => /^[a-z0-9-]+$/i.test(d.slug ?? '')).map((d) => {
      const page = `https://ourworldindata.org/grapher/${d.slug}`
      return {
        source: this.name, id: d.slug, title: d.variantName ? `${d.title} (${d.variantName})` : d.title,
        description: plain(d.subtitle), license: 'CC BY 4.0, check the chart\'s sources', page,
        updated: date(d.updatedAt), fileCount: 1,
        files: async () => [{ label: `${d.slug}.csv`, url: `${page}.csv` }],
      }
    })
    return { results, total: count(r.nbHits), more: page < Number(r.nbPages) }
  },
}

const socrata: DataSource = {
  name: 'Socrata portals',
  async search(q, signal, page = 1) {
    const r = await getJson(`https://api.us.socrata.com/api/catalog/v1?q=${encodeURIComponent(q)}&only=datasets&limit=${LIMIT}&offset=${LIMIT * (page - 1)}`, signal)
    const results = (r.results as any[])
      .filter((d) => /^[a-z0-9.-]+$/i.test(d.metadata?.domain ?? '') && /^[a-z0-9]{4}-[a-z0-9]{4}$/.test(d.resource?.id ?? ''))
      .map((d) => ({
        source: this.name, id: d.resource.id, title: d.resource.name,
        description: plain(`${d.metadata.domain} · ${d.resource.description ?? ''}`),
        license: d.metadata.license,
        page: https(d.permalink) || https(d.link),
        updated: date(d.resource.data_updated_at), downloads: count(d.resource.download_count),
        columns: d.resource.columns_field_name?.length || undefined, fileCount: 1,
        files: async () => [{
          label: `CSV, up to ${SOCRATA_ROWS.toLocaleString('en-US')} rows`,
          url: `https://${d.metadata.domain}/resource/${d.resource.id}.csv?$limit=${SOCRATA_ROWS}`,
        }],
      }))
    return { results, total: count(r.resultSetSize), more: LIMIT * page < Number(r.resultSetSize) }
  },
}

const zenodo: DataSource = {
  name: 'Zenodo',
  async search(q, signal, page = 1) {
    const r = await getJson(`https://zenodo.org/api/records?q=${encodeURIComponent(q)}&type=dataset&size=${LIMIT}&page=${page}`, signal)
    const results = (r.hits.hits as any[]).map((d) => {
      // Their links end in /content, so only CSV is read right from one.
      const files: DataFile[] = ((d.files ?? []) as any[])
        .filter((f) => /\.(csv|tsv)$/i.test(f.key))
        .map((f) => ({ label: f.key, url: https(f.links?.self), bytes: f.size }))
        .filter((f) => f.url)
      return {
        source: this.name, id: String(d.id), title: d.metadata.title, description: plain(d.metadata.description),
        license: d.metadata.license?.id,
        page: https(d.links?.self_html),
        updated: date(d.updated ?? d.modified), downloads: count(d.stats?.downloads),
        bytes: files.reduce((n, f) => n + (f.bytes ?? 0), 0) || undefined, fileCount: files.length,
        files: async () => files,
      }
    })
    return { results, total: count(r.hits.total), more: LIMIT * page < Number(r.hits.total) }
  },
}

const kaggle: DataSource = {
  name: 'Kaggle',
  async search(q, signal, page = 1) {
    // Their pages hold 20.
    const list = await getJson(`https://www.kaggle.com/api/v1/datasets/list?search=${encodeURIComponent(q)}&page=${page}`, signal) as any[]
    const results = list.map((d) => ({
      source: this.name, id: String(d.urlNullable), title: d.titleNullable ?? '', description: plain(d.subtitleNullable),
      license: d.licenseNameNullable ?? undefined, page: https(d.urlNullable),
      updated: date(d.lastUpdated), downloads: count(d.downloadCount), bytes: count(d.totalBytesNullable),
      files: async () => [], // downloads are zip files from the site
    }))
    return { results, more: list.length === 20 }
  },
}

export const DATA_SOURCES: DataSource[] = [huggingFace, ourWorldInData, socrata, zenodo, kaggle]

export function formatBytes(n?: number): string {
  if (!n) return 'size unknown'
  if (n < 1024 * 1024) return `${Math.max(1, Math.round(n / 1024))} KB`
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MB`
  return `${(n / 1024 ** 3).toFixed(1)} GB`
}

const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

/** A source's badge: its total, or what has been loaded, with + when there's more. */
export function matchCount(shown: number, total: number | undefined, more: boolean): string {
  return total !== undefined ? compact.format(total) : `${compact.format(shown)}${more ? '+' : ''}`
}

/** The line of facts under a result. */
export function facts(d: Dataset): string[] {
  return [
    d.bytes ? formatBytes(d.bytes) : '',
    d.rows ? `${d.rows} rows` : '',
    d.columns ? `${d.columns} columns` : '',
    d.downloads !== undefined ? `${compact.format(d.downloads)} downloads` : '',
    d.updated ? `updated ${d.updated.slice(0, 10)}` : '',
  ].filter(Boolean)
}

export type Sort = 'match' | 'downloads' | 'updated'

/** Reorders what has been loaded. Results without the fact keep their order, last. */
export function sorted(results: Dataset[], by: Sort): Dataset[] {
  if (by === 'match') return results
  const key = (d: Dataset) => (by === 'downloads' ? d.downloads ?? -1 : d.updated ? Date.parse(d.updated) : -1)
  return [...results].sort((a, b) => key(b) - key(a))
}

/** Larger than this and the file is left to the user to fetch themselves. */
export const MAX_BYTES = 500 * 1024 * 1024
