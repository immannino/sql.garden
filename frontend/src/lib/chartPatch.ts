// What an update_chart action changes: the fields it carries, nothing else.
import type { ChartNode } from '../stores/schema'
import { DISPLAY_KEYS } from './chartConfig'

export function chartPatch(action: object): Partial<ChartNode> {
  const given = action as Record<string, unknown>
  const out: Record<string, unknown> = {}
  for (const key of [...DISPLAY_KEYS, 'sql', 'sourceId', 'connection']) {
    const value = given[key]
    if (value === undefined || value === null || value === '') continue
    if (Array.isArray(value) && !value.length) continue
    out[key] = value
  }
  // A chart reads from its own SQL or from a card, not both.
  if (out.sql) out.sourceId = null
  return out as Partial<ChartNode>
}
