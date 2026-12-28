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
  // Tab filters don't outlive the results they filtered: a reopened card shows
  // everything, so its filter must read as empty.
  for (const id of Object.keys(byCard)) if (id.startsWith(tabParams(''))) delete byCard[id]
}

export const paramValues = (cardId: string): Readonly<Record<string, string>> => byCard[cardId] ?? {}

function persist(): void {
  try { localStorage.setItem(storageKey || 'sqg:params:', JSON.stringify(byCard)) } catch { /* storage full or denied */ }
}

export function setParamValue(cardId: string, name: string, value: string): void {
  const values = { ...byCard[cardId], [name]: value }
  if (value === '') delete values[name]
  if (Object.keys(values).length) byCard[cardId] = values
  else delete byCard[cardId]
  persist()
}

export function setParamValues(cardId: string, values: Readonly<Record<string, string>>): void {
  const cleaned: Record<string, string> = {}
  for (const [name, value] of Object.entries(values)) {
    if (value !== '') cleaned[name] = value
  }
  if (Object.keys(cleaned).length) byCard[cardId] = cleaned
  else delete byCard[cardId]
  persist()
}

export function clearParamValues(cardId: string): void {
  if (!byCard[cardId]) return
  delete byCard[cardId]
  persist()
}

/** Merges base values with non-empty overrides (e.g. an Explore tab's filters). */
export function mergeParamValues(
  base: Readonly<Record<string, string>>,
  overrides?: Readonly<Record<string, string>>,
): Record<string, string> {
  const merged: Record<string, string> = { ...base }
  if (overrides) {
    for (const [name, value] of Object.entries(overrides)) {
      if (value !== '') merged[name] = value
    }
  }
  return merged
}

/** A card's SQL with its variables filled in, ready to run where the card runs. */
export function boundSql(
  card: { id?: string; sql: string; connection?: Connection },
  sql = card.sql,
  overrides?: Readonly<Record<string, string>>,
): string {
  const server = !!card.connection && !card.connection.schema
  const base = card.id ? paramValues(card.id) : {}
  const values = overrides ? mergeParamValues(base, overrides) : base
  return bindParams(sql, values, server ? 'postgres' : 'duckdb')
}

const PARAM_HEADER = /^\s*--[ \t]*param:/

/** Part of a query (a highlighted selection) with the whole query's `-- param:` lines. */
export function withHeaders(part: string, whole: string): string {
  if (part.trim() === whole.trim()) return part
  const present = new Set(part.split('\n').filter((l) => PARAM_HEADER.test(l)).map((l) => l.trim()))
  const headers = whole.split('\n').filter((l) => PARAM_HEADER.test(l) && !present.has(l.trim()))
  return headers.length ? [...headers, part].join('\n') : part
}

/** Gives a new card the values typed where its SQL came from. */
export function copyParamValues(from: string, to: string): void {
  for (const [name, value] of Object.entries(paramValues(from))) setParamValue(to, name, value)
}

/** Moves typed values when a card's id changes (e.g. renaming a query card). */
export function moveParamValues(from: string, to: string): void {
  if (from === to || !byCard[from]) return
  byCard[to] = { ...byCard[from] }
  delete byCard[from]
  try { localStorage.setItem(storageKey || 'sqg:params:', JSON.stringify(byCard)) } catch { /* storage full or denied */ }
}

/** The ids values are kept under for the places that aren't cards. */
export const paneParams = (paneId: string) => `pane:${paneId}`
export const tabParams = (tabId: string) => `tab:${tabId}`
export const PANEL_PARAMS = 'panel'
