// The values typed for query variables, per card. They're kept on this computer
// for each workspace, not in its files: what a team shares is the `-- param:`
// defaults written in the SQL.
import { reactive } from 'vue'
import type { Connection } from '../lib/connection'
import { bindParams } from '../lib/params'

const byCard = reactive<Record<string, Record<string, string>>>({})
let storageKey = ''

/** Loads the values saved for a workspace. */
export function loadParams(key: string): void {
  storageKey = `sqg:params:${key}`
  for (const id of Object.keys(byCard)) delete byCard[id]
  try { Object.assign(byCard, JSON.parse(localStorage.getItem(storageKey) ?? '{}')) } catch { /* start fresh */ }
}

export const paramValues = (cardId: string): Readonly<Record<string, string>> => byCard[cardId] ?? {}

export function setParamValue(cardId: string, name: string, value: string): void {
  const values = { ...byCard[cardId], [name]: value }
  if (value === '') delete values[name]
  if (Object.keys(values).length) byCard[cardId] = values
  else delete byCard[cardId]
  try { localStorage.setItem(storageKey || 'sqg:params:', JSON.stringify(byCard)) } catch { /* storage full or denied */ }
}

/** A card's SQL with its variables filled in, ready to run where the card runs. */
export function boundSql(card: { id?: string; sql: string; connection?: Connection }, sql = card.sql): string {
  const server = !!card.connection && !card.connection.schema
  return bindParams(sql, card.id ? paramValues(card.id) : {}, server ? 'postgres' : 'duckdb')
}
