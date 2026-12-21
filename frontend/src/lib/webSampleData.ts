import { useDuckDB } from '../composables/useDuckDB'
import type * as main from '../../bindings/sql.garden/models'

export interface WebDataset {
  id: string
  name: string
  description: string
  icon: string
  tables: string[]
  rowCount: number
}

export const WEB_DATASETS: WebDataset[] = [
  {
    id: 'f1',
    name: 'F1 2023 Season',
    description: 'Driver standings, race results, and team performance across all 22 rounds of the 2023 Formula 1 World Championship.',
    icon: '🏎️',
    tables: ['f1_drivers', 'f1_teams', 'f1_races', 'f1_results'],
    rowCount: 492,
  },
  {
    id: 'markets',
    name: 'Stock Markets',
    description: 'Daily OHLCV price data for 10 tickers — AAPL, MSFT, GOOGL, AMZN, TSLA, NVDA and more — from January 2020 through December 2024.',
    icon: '📈',
    tables: ['mkt_companies', 'mkt_prices'],
    rowCount: 13050,
  },
  {
    id: 'economy',
    name: 'Macroeconomics',
    description: 'Monthly US economic indicators from 2014–2024: GDP growth, unemployment, CPI inflation, Fed funds rate, and S&P 500.',
    icon: '🏛️',
    tables: ['eco_indicators'],
    rowCount: 132,
  },
  {
    id: 'ecommerce',
    name: 'E-commerce',
    description: 'A small online store: 10 users, 10 products, 66 orders, and 175 line items across 12 months. Great for exploring JOIN patterns.',
    icon: '🛒',
    tables: ['ec_users', 'ec_products', 'ec_orders', 'ec_items'],
    rowCount: 261,
  },
  {
    id: 'weather',
    name: 'Global Weather',
    description: 'Daily high/low temperature, precipitation, and conditions for New York, London, Tokyo, Sydney, and Cairo from 2021–2023.',
    icon: '🌤️',
    tables: ['wx_daily'],
    rowCount: 5475,
  },
  {
    id: 'finance',
    name: 'Personal Finance',
    description: 'A year of bank and credit card transactions with rules that sort them into categories: income vs spending, where the money goes, and a test that catches anything no rule matches.',
    icon: '💳',
    tables: ['fin_transactions', 'fin_rules'],
    rowCount: 628,
  },
]

// ── Helpers ───────────────────────────────────────────────────────────────────

async function fetchAndLoad(csvPath: string, tableName: string): Promise<void> {
  const { exec, registerFile, dropFile } = useDuckDB()
  const resp = await fetch(csvPath)
  if (!resp.ok) throw new Error(`Failed to fetch ${csvPath}: HTTP ${resp.status}`)
  const buffer = new Uint8Array(await resp.arrayBuffer())
  const fname = `__sd_${tableName}.csv`
  await registerFile(fname, buffer)
  try {
    await exec(`DROP TABLE IF EXISTS "${tableName}"`)
    await exec(`CREATE TABLE "${tableName}" AS SELECT * FROM read_csv_auto('${fname}', header=true)`)
  } finally {
    await dropFile(fname)
  }
}

async function tableAction(nodeId: string, tableName: string, x: number, y: number): Promise<main.CanvasAction> {
  const { query, getTableInfo } = useDuckDB()
  const [cols, countResult] = await Promise.all([
    getTableInfo(tableName),
    query(`SELECT COUNT(*) AS n FROM "${tableName}"`),
  ])
  const rowCount = Number(countResult.rows[0]?.n ?? 0)
  return {
    type: 'table',
    nodeId,
    name: tableName,
    columns: cols.map((c) => ({ name: c.name, type: c.type })),
    rowCount,
    hasPosition: true,
    x,
    y,
  } as main.CanvasAction
}

function at(action: Partial<main.CanvasAction>, x: number, y: number): main.CanvasAction {
  return { ...action, hasPosition: true, x, y } as main.CanvasAction
}

// ── Canvas-file samples ───────────────────────────────────────────────────────
// Every sample is a folder with a canvas.json: the same file the desktop app
// embeds (sampledata.go's loadSampleCanvas), so both show the same canvas.

interface SampleCanvasFile {
  tables: { file: string; name: string; nodeId: string; x: number; y: number }[]
  nodes: Partial<main.CanvasAction>[]
}

async function loadSampleCanvas(folder: string): Promise<main.CanvasAction[]> {
  const base = import.meta.env.BASE_URL + `sampledata/${folder}/`
  const resp = await fetch(base + 'canvas.json')
  if (!resp.ok) throw new Error(`Failed to fetch ${folder}/canvas.json: HTTP ${resp.status}`)
  const sc = (await resp.json()) as SampleCanvasFile
  await Promise.all(sc.tables.map((t) => fetchAndLoad(base + t.file, t.name)))
  const tables = await Promise.all(sc.tables.map((t) => tableAction(t.nodeId, t.name, t.x, t.y)))
  return [...tables, ...sc.nodes.map((n) => at(n, n.x ?? 0, n.y ?? 0))]
}

export async function loadWebDataset(id: string): Promise<main.CanvasAction[]> {
  if (!WEB_DATASETS.some((d) => d.id === id)) throw new Error(`Unknown dataset: ${id}`)
  return loadSampleCanvas(id)
}
