// The SQL saved Explore tabs hold, shaped like cards so a review can show it.
// The same as State.ExploreCode in internal/workspace.

export function exploreCode(tabs: unknown): Record<string, unknown>[] {
  const out: Record<string, unknown>[] = []
  for (const tab of Array.isArray(tabs) ? tabs : []) {
    for (const [id, pane] of Object.entries((tab?.panes ?? {}) as Record<string, any>)) { // eslint-disable-line @typescript-eslint/no-explicit-any
      const name = `${String(tab.name)} (Explore)`
      if (pane?.sql) out.push({ kind: 'query', id, name, sql: pane.sql, file: 'explore', connection: pane.target })
      if (pane?.chart?.sql) out.push({ kind: 'chart', id, name, sql: pane.chart.sql, connection: pane.chart.connection })
    }
  }
  return out
}
