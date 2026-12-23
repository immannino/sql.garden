// State shared by the Explore tab's panes: what each pane holds (saved) and the
// latest query results (not saved, and nothing runs until the user asks).
import { reactive, ref, watch } from 'vue'
import { isTree, pane, split, type Tree } from '../lib/paneTree'
import type { QueryResult } from './useDuckDB'

export interface PaneState { sql?: string; target?: { catalog: string; schema: string }; source?: string; chartType?: string; x?: string; y?: string }

const tree = ref<Tree>(starter())
const states = reactive<Record<string, PaneState>>({})
const results = reactive<Record<string, QueryResult | undefined>>({})
const focused = ref('query-1')
let storageKey = ''

function starter(): Tree {
  const query = split(pane('query-1', 'query'), 'query-1', 'column', pane('chart-1', 'chart'), 'split-2')
  return { kind: 'split', id: 'split-1', dir: 'row', ratio: 0.22, a: pane('schema-1', 'schema'), b: query }
}

export function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`
}

/** Loads the layout saved for a workspace (the app's own canvases, or a folder). */
function load(workspaceKey: string) {
  const key = `explore:v1:${workspaceKey}`
  if (key === storageKey) return
  storageKey = key
  for (const id of Object.keys(states)) delete states[id]
  for (const id of Object.keys(results)) delete results[id]
  let saved: { tree?: unknown; states?: Record<string, PaneState> } = {}
  try { saved = JSON.parse(localStorage.getItem(key) ?? '{}') } catch { /* start fresh */ }
  tree.value = isTree(saved.tree) ? saved.tree : starter()
  Object.assign(states, saved.states ?? {})
}

watch([tree, states], () => {
  if (!storageKey) return
  try {
    localStorage.setItem(storageKey, JSON.stringify({ tree: tree.value, states }))
  } catch { /* storage full or denied */ }
}, { deep: true })

export function paneState(id: string): PaneState {
  return (states[id] ??= {})
}

export function useExplore() {
  return { tree, results, focused, load }
}
