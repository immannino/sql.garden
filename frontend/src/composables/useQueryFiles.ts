// The open folder's query files. Desktop only: the web sandbox has no folders.
import { ref } from 'vue'
import type { QueryFileEntry } from '../../bindings/sql.garden/models'
import { IS_DESKTOP } from '../lib/env'
import { useSchemaStore } from '../stores/schema'

const files = ref<QueryFileEntry[]>([])
const loaded = ref(false)
/** A workspace folder is open, so files can be saved in it. */
const folder = ref(false)

async function refresh() {
  if (!IS_DESKTOP) return
  const { ListQueryFiles, GetWorkspaceInfo } = await import('../../bindings/sql.garden/app')
  folder.value = (await GetWorkspaceInfo()).kind === 'folder'
  files.value = (await ListQueryFiles()) ?? []
  loaded.value = true
}

/** Writes a pane's SQL to its file, and to the file's cards. */
async function save(path: string, base: string, sql: string) {
  const { SaveQueryFile } = await import('../../bindings/sql.garden/app')
  // The cards first: an autosave carrying their old SQL would undo the write.
  const cards = useSchemaStore().canvases.flatMap((c) => c.nodes)
    .flatMap((n) => (n.kind === 'query' && n.file === path ? [{ node: n, was: n.sql }] : []))
  for (const c of cards) c.node.sql = sql.trim()
  try {
    await SaveQueryFile(path, base, sql)
  } catch (e) {
    for (const c of cards) c.node.sql = c.was
    throw e
  } finally {
    await refresh()
  }
}

/** Saves SQL as a new query file, never over an existing one. */
async function create(name: string, sql: string, target?: { catalog: string; schema: string }) {
  const { CreateQueryFile } = await import('../../bindings/sql.garden/app')
  const file = await CreateQueryFile(name, sql, target?.catalog ?? '', target?.schema ?? '')
  await refresh()
  return file
}

export const useQueryFiles = () => ({ files, loaded, folder, refresh, save, create })
