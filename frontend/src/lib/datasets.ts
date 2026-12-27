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
  /** Files that can be imported; none when the source needs its own site for that. */
  files: () => Promise<DataFile[]>
}

export interface DataSource {
  name: string
  search: (q: string, signal?: AbortSignal) => Promise<Dataset[]>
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

/** A source's description as one short line of plain text. */
export function plain(text: unknown): string {
  const t = String(text ?? '').replace(/<[^>]*>/g, ' ').replace(/&nbsp;/g, ' ').replace(/\s+/g, ' ').trim()
  return t.length > 220 ? `${t.slice(0, 217)}…` : t
}

const huggingFace: DataSource = {
  name: 'Hugging Face',
  async search(q, signal) {
    const list = await getJson(`https://huggingface.co/api/datasets?search=${encodeURIComponent(q)}&limit=${LIMIT}&sort=downloads&full=true`, signal)
    return (list as any[]).filter((d) => !d.gated && !d.private).map((d) => ({
      source: this.name, id: d.id, title: d.id, description: plain(d.description),
      license: d.cardData?.license ? String(d.cardData.license) : undefined,
      page: `https://huggingface.co/datasets/${d.id}`,
      // The site keeps a Parquet copy of most datasets.
      files: async () => {
        const r = await getJson(`https://datasets-server.huggingface.co/parquet?dataset=${encodeURIComponent(d.id)}`)
        return (r.parquet_files as any[]).map((f) => ({ label: `${f.config} / ${f.split} / ${f.filename}`, url: https(f.url), bytes: f.size })).filter((f) => f.url)
      },
    }))
  },
}

const ourWorldInData: DataSource = {
  name: 'Our World in Data',
  async search(q, signal) {
    const r = await getJson(`https://ourworldindata.org/api/search?q=${encodeURIComponent(q)}&type=charts&hitsPerPage=${LIMIT}`, signal)
    return (r.results as any[]).filter((d) => /^[a-z0-9-]+$/i.test(d.slug ?? '')).map((d) => {
      const page = `https://ourworldindata.org/grapher/${d.slug}`
      return {
        source: this.name, id: d.slug, title: d.variantName ? `${d.title} (${d.variantName})` : d.title,
        description: plain(d.subtitle), license: 'CC BY 4.0, check the chart\'s sources', page,
        files: async () => [{ label: `${d.slug}.csv`, url: `${page}.csv` }],
      }
    })
  },
}

const socrata: DataSource = {
  name: 'Socrata portals',
  async search(q, signal) {
    const r = await getJson(`https://api.us.socrata.com/api/catalog/v1?q=${encodeURIComponent(q)}&only=datasets&limit=${LIMIT}`, signal)
    return (r.results as any[])
      .filter((d) => /^[a-z0-9.-]+$/i.test(d.metadata?.domain ?? '') && /^[a-z0-9]{4}-[a-z0-9]{4}$/.test(d.resource?.id ?? ''))
      .map((d) => ({
        source: this.name, id: d.resource.id, title: d.resource.name,
        description: plain(`${d.metadata.domain} · ${d.resource.description ?? ''}`),
        license: d.metadata.license,
        page: https(d.permalink) || https(d.link),
        files: async () => [{
          label: `CSV, up to ${SOCRATA_ROWS.toLocaleString('en-US')} rows`,
          url: `https://${d.metadata.domain}/resource/${d.resource.id}.csv?$limit=${SOCRATA_ROWS}`,
        }],
      }))
  },
}

const zenodo: DataSource = {
  name: 'Zenodo',
  async search(q, signal) {
    const r = await getJson(`https://zenodo.org/api/records?q=${encodeURIComponent(q)}&type=dataset&size=${LIMIT}`, signal)
    return (r.hits.hits as any[]).map((d) => ({
      source: this.name, id: String(d.id), title: d.metadata.title, description: plain(d.metadata.description),
      license: d.metadata.license?.id,
      page: https(d.links?.self_html),
      // Their links end in /content, so only CSV is read right from one.
      files: async () => ((d.files ?? []) as any[])
        .filter((f) => /\.(csv|tsv)$/i.test(f.key))
        .map((f) => ({ label: f.key, url: https(f.links?.self), bytes: f.size }))
        .filter((f) => f.url),
    }))
  },
}

const kaggle: DataSource = {
  name: 'Kaggle',
  async search(q, signal) {
    const list = await getJson(`https://www.kaggle.com/api/v1/datasets/list?search=${encodeURIComponent(q)}`, signal)
    return (list as any[]).slice(0, LIMIT).map((d) => ({
      source: this.name, id: String(d.urlNullable), title: d.titleNullable ?? '', description: plain(d.subtitleNullable),
      license: d.licenseNameNullable ?? undefined, page: https(d.urlNullable),
      files: async () => [], // downloads are zip files from the site
    }))
  },
}

export const DATA_SOURCES: DataSource[] = [huggingFace, ourWorldInData, socrata, zenodo, kaggle]

export function formatBytes(n?: number): string {
  if (!n) return 'size unknown'
  if (n < 1024 * 1024) return `${Math.max(1, Math.round(n / 1024))} KB`
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MB`
  return `${(n / 1024 ** 3).toFixed(1)} GB`
}

/** Larger than this and the file is left to the user to fetch themselves. */
export const MAX_BYTES = 500 * 1024 * 1024
