// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SearchPalette from './SearchPalette.vue'
import { useSchemaStore } from '../stores/schema'

describe('SearchPalette', () => {
  it('renders formatted kind labels for all node kinds', () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.addDataNode({ id: 'd1', name: 'snap', x: 0, y: 0, columns: [] })
    store.addIngestNode({ id: 'i1', name: 'ing', x: 0, y: 0, mode: 'generator', sql: '', url: '', targetTable: '', conflictMode: 'append', interval: 0 })
    store.addExerciseNode({ id: 'e1', name: 'ex', x: 0, y: 0, sql: '', prompt: '', checks: [], revealHintsAfter: 0 })
    store.addTestNode({ id: 't1', name: 'tst', x: 0, y: 0, sql: '', assertionMode: 'no_rows', interval: 0, history: [] })

    const w = mount(SearchPalette)
    const chips = w.findAll('.kind-chip').map((c) => c.text())
    expect(chips).toEqual(['Test', 'Exercise', 'Ingest', 'Data'])
    w.unmount()
  })
})
