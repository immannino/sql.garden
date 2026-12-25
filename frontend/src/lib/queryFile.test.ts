import { describe, expect, it } from 'vitest'
import { canReplace, changedOnDisk, showFile, unsaved } from './queryFile'
import type { PaneState } from '../composables/useExplore'

const file = { path: 'queries/a.sql', name: 'a', description: '', dialect: 'postgres', tags: [], sql: 'SELECT 1', catalog: 'prod', schema: '' }

describe('query files in panes', () => {
  it('replaces only what would not be lost', () => {
    const s: PaneState = {}
    expect(canReplace(s)).toBe(true)
    expect(canReplace({ sql: 'SELECT mine' })).toBe(false)
    showFile(s, file)
    expect(s.target).toEqual({ catalog: 'prod', schema: '' })
    expect(canReplace(s)).toBe(true)
    s.sql = 'SELECT 2'
    expect(unsaved(s)).toBe(true)
    expect(canReplace(s)).toBe(false)
  })

  it('notices edits made elsewhere', () => {
    const s: PaneState = {}
    showFile(s, file)
    expect(changedOnDisk(s, file)).toBe(false)
    expect(changedOnDisk(s, { ...file, sql: 'SELECT 3' })).toBe(true)
    s.sql = 'SELECT 3' // the same edit, made here
    expect(changedOnDisk(s, { ...file, sql: 'SELECT 3' })).toBe(false)
  })
})
