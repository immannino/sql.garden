// Tab-level dashboard filters for Explore: collect the union of named query
// variables across a tab's panes, validate values through bindParams, and find
// which panes are affected when filters change.
import { bindParams, listParams, type Param, type ParamType } from './params'

export interface FilterSource {
  paneId: string
  sql: string
}

export interface TabFilter {
  name: string
  type: ParamType
  /** Shared SQL default when every pane declaring this variable agrees. */
  default?: string
  /** True when every pane using this variable treats empty as NULL. */
  null?: boolean
  /** True when every use across panes is sqlc.narg(). */
  optional?: boolean
  /** True when panes declare different defaults (all have a fallback). */
  mixedDefaults?: boolean
  /** Declarations seen across panes (used to validate against every pane's type). */
  params: Param[]
  /** Pane IDs on the tab that reference this variable. */
  paneIds: string[]
}

/** Picks the stricter type when multiple panes share a variable name. */
function mergeType(a: ParamType, b: ParamType): ParamType {
  if (a === b) return a
  if (a === 'text') return b
  if (b === 'text') return a
  if (a === 'number' && b === 'int') return 'int'
  return a
}

/**
 * Collects the union of named query variables across a tab's panes, in order
 * of first appearance. Positional variables ($1, $2, …) are skipped.
 */
export function collectTabFilters(sources: readonly FilterSource[]): TabFilter[] {
  const byName = new Map<string, TabFilter>()
  for (const src of sources) {
    if (!src.sql.trim()) continue
    for (const p of listParams(src.sql)) {
      if (p.name.startsWith('$')) continue
      let entry = byName.get(p.name)
      if (!entry) {
        entry = {
          name: p.name,
          type: p.type,
          params: [p],
          paneIds: [src.paneId],
        }
        byName.set(p.name, entry)
      } else {
        entry.type = mergeType(entry.type, p.type)
        entry.params.push(p)
        if (!entry.paneIds.includes(src.paneId)) entry.paneIds.push(src.paneId)
      }
    }
  }

  for (const f of byName.values()) {
    const allHaveDefault = f.params.every((p) => p.default !== undefined)
    const allNullOrOpt = f.params.every((p) => p.default === undefined && (p.null || p.optional))
    const allFallback = f.params.every((p) => p.default !== undefined || p.null || p.optional)
    if (allHaveDefault) {
      const first = f.params[0].default
      if (f.params.every((p) => p.default === first)) f.default = first
      else f.mixedDefaults = true
    } else if (allNullOrOpt) {
      f.null = f.params.every((p) => p.null)
      f.optional = f.params.every((p) => p.optional)
      if (!f.null && !f.optional) f.null = true
    } else if (allFallback) {
      f.mixedDefaults = true
    }
  }

  return [...byName.values()]
}

/**
 * Validates non-empty draft values using bindParams so type rules and error
 * messages match SQL execution. Empty means "no tab override" and is valid.
 */
export function validateTabFilters(
  filters: readonly TabFilter[],
  draft: Readonly<Record<string, string>>,
): Record<string, string> {
  const errors: Record<string, string> = {}
  for (const f of filters) {
    const v = Object.hasOwn(draft, f.name) ? draft[f.name] : ''
    if (v === '') continue
    const checked = new Set<ParamType>()
    for (const p of f.params) {
      if (checked.has(p.type)) continue
      checked.add(p.type)
      try {
        bindParams(`-- param: ${f.name} ${p.type}\n@${f.name}`, { [f.name]: v })
      } catch (e) {
        errors[f.name] = e instanceof Error ? e.message : String(e)
        break
      }
    }
  }
  return errors
}

/**
 * Returns the pane IDs affected when Apply is pressed.
 * - If any filter values changed from `applied`, returns panes using a changed variable.
 * - If nothing changed, returns panes using any currently active (non-empty) variable
 *   (so clicking Apply after opening a tab with saved filters runs those panes).
 */
export function affectedPaneIds(
  filters: readonly TabFilter[],
  applied: Readonly<Record<string, string>>,
  draft: Readonly<Record<string, string>>,
): string[] {
  const changed = new Set<string>()
  const active = new Set<string>()
  for (const f of filters) {
    const prev = Object.hasOwn(applied, f.name) ? applied[f.name] : ''
    const next = Object.hasOwn(draft, f.name) ? draft[f.name] : ''
    if (prev !== next) changed.add(f.name)
    if (next !== '') active.add(f.name)
  }
  const names = changed.size > 0 ? changed : active
  if (!names.size) return []
  return panesUsingNames(filters, names)
}

/** Returns unique pane IDs that reference any variable in `names`. */
export function panesUsingNames(filters: readonly TabFilter[], names: ReadonlySet<string>): string[] {
  const panes = new Set<string>()
  for (const f of filters) {
    if (!names.has(f.name)) continue
    for (const id of f.paneIds) panes.add(id)
  }
  return [...panes]
}

/** True when any named variable in `sql` has a non-empty override. */
export function hasActiveOverride(sql: string, overrides: Readonly<Record<string, string>>): boolean {
  if (!sql.trim()) return false
  for (const p of listParams(sql)) {
    if (!p.name.startsWith('$') && Object.hasOwn(overrides, p.name) && overrides[p.name] !== '') return true
  }
  return false
}

/** True when `sql` can bind with `values` (no missing required params or type errors). */
export function canBind(sql: string, values: Readonly<Record<string, string>>): boolean {
  try {
    bindParams(sql, values)
    return true
  } catch {
    return false
  }
}

/**
 * Converts a raw value (e.g. from a clicked chart mark) into a string for
 * `filter` if the value is non-null, non-empty, and accepted by every pane's
 * declared type for that variable. Returns null otherwise.
 */
export function coerceTabFilterValue(filter: TabFilter, value: unknown): string | null {
  if (value === null || value === undefined) return null
  let text: string
  if (typeof value === 'string') {
    text = value
  } else if (typeof value === 'boolean') {
    text = value ? 'true' : 'false'
  } else if (typeof value === 'number') {
    if (!Number.isFinite(value)) return null
    text = String(value)
  } else if (typeof value === 'bigint') {
    text = value.toString()
  } else if (value instanceof Date) {
    if (Number.isNaN(value.getTime())) return null
    text = value.toISOString()
  } else if (typeof value === 'object') {
    try {
      const json = JSON.stringify(value)
      if (typeof json !== 'string') return null
      text = json
    } catch {
      return null
    }
  } else {
    return null
  }
  if (text === '') return null
  if (filter.type === 'bool') text = text.trim().toLowerCase()
  const errors = validateTabFilters([filter], { [filter.name]: text })
  if (Object.keys(errors).length) return null
  return text
}

/** Placeholder text for a tab filter input, matching ParamInputs conventions. */
export function filterPlaceholder(f: TabFilter): string {
  if (f.default !== undefined) return f.default === '' ? '(empty)' : f.default
  if (f.null || f.optional) return 'NULL'
  if (f.mixedDefaults) return 'default'
  return f.type === 'text' ? 'value' : f.type
}
