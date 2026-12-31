import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import { useSchemaStore } from './schema'

const note = (id: string, x: number, y: number) => ({ id, name: id, x, y, w: 200, h: 80, content: '' })

describe('a view that follows a section', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('takes cards that arrive in the section, and stops when cards are picked by hand', async () => {
    const s = useSchemaStore()
    s.addSection({ id: 's', name: 'Triage', x: 0, y: 0, w: 600, h: 500 })
    s.addMarkdownNode(note('a', 20, 60))
    s.addMarkdownNode(note('out', 900, 60))
    const id = s.createView('On call', ['out'])
    s.setViewFollows(id, 's')
    const cards = () => s.views.find((v) => v.id === id)!.cards
    expect(cards()).toEqual(['s', 'a'])

    s.addMarkdownNode(note('b', 20, 220))
    await nextTick()
    expect(cards()).toEqual(['s', 'a', 'b'])

    s.setViewCards(id, ['s', 'b', 'a']) // rearranged: still following
    expect(s.views[0].follows).toBe('s')
    s.setViewCards(id, ['s', 'b'])
    await nextTick()
    expect(s.views[0].follows).toBeUndefined()
    expect(cards()).toEqual(['s', 'b'])
  })
})
