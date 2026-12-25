// A query file (queries/*.sql) opened in an Explore pane.
import type { PaneState } from '../composables/useExplore'
import type { QueryFileEntry } from '../../bindings/sql.garden/models'

/** The pane has edits its file doesn't. */
export const unsaved = (s: PaneState) => !!s.file && (s.sql ?? '').trim() !== (s.base ?? '').trim()

/** Nothing typed here would be lost by showing something else. */
export const canReplace = (s: PaneState) => (s.file ? !unsaved(s) : !s.sql?.trim())

export function showFile(s: PaneState, f: QueryFileEntry) {
  s.file = f.path
  s.sql = s.base = f.sql
  s.target = f.catalog ? { catalog: f.catalog, schema: f.schema } : undefined
}

/** The file says something this pane has neither loaded nor typed. */
export function changedOnDisk(s: PaneState, f: QueryFileEntry): boolean {
  const disk = f.sql.trim()
  return disk !== (s.base ?? '').trim() && disk !== (s.sql ?? '').trim()
}
