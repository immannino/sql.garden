import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it } from 'vitest'
import { useSchemaStore } from './schema'

describe("a view's rows", () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('lets the next card start a row when the ones before it leave', () => {
    const store = useSchemaStore()
    const id = store.createView('V', ['a', 'b', 'c', 'd'], undefined, { beside: ['b', 'c', 'd'] })
    store.setViewCards(id, ['c', 'd'])
    expect(store.views[0].beside).toEqual(['d'])
  })
})
