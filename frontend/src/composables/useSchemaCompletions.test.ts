// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'

const queryPreview = vi.hoisted(() => vi.fn(async () => ({ rows: [{ schema_name: 'public', table_name: 'users', column_name: 'id', visible: true }] })))
vi.mock('./useDuckDB', () => ({ useDuckDB: () => ({ queryPreview }) }))
vi.mock('../lib/env', async (orig) => ({ ...(await orig<object>()), IS_DESKTOP: true }))

const { useSchemaCompletions } = await import('./useSchemaCompletions')
const { useSchemaStore } = await import('../stores/schema')

describe('useSchemaCompletions', () => {
  it('follows where the SQL runs', async () => {
    setActivePinia(createPinia())
    useSchemaStore().nodes = [{ kind: 'table', id: 't', name: 'local_t', x: 0, y: 0, columns: [{ name: 'a' }], color: '#000' }] as any
    const at = ref<{ catalog: string; schema: string }>()
    const { sqlSchema, onServer } = effectScope().run(() => useSchemaCompletions(() => at.value))!
    expect(Object.keys(sqlSchema.value)).toEqual(['local_t'])

    at.value = { catalog: 'prod', schema: '' }
    await flushPromises()
    expect(onServer.value).toBe(true)
    // The server can't see the canvas's tables.
    expect(Object.keys(sqlSchema.value).sort()).toEqual(['public.users', 'users'])
    expect(queryPreview).toHaveBeenCalledWith(expect.stringContaining('pg_catalog'), 50_000, at.value)
  })
})
