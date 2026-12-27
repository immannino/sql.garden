// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'

const renderMarkdown = vi.hoisted(() => vi.fn((s: string) => `<p>${s}</p>`))
vi.mock('../lib/markdown', () => ({ renderMarkdown }))

const { default: MarkdownCard } = await import('./MarkdownCard.vue')
const { useSchemaStore } = await import('../stores/schema')

describe('MarkdownCard', () => {
  it('skips markdown parsing while editing and flushes pending edits on unmount', async () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'md_1', name: 'Note', x: 0, y: 0, content: '' })
    const node = store.nodes[0] as any
    renderMarkdown.mockClear()

    const w = mount(MarkdownCard, { props: { node }, global: { stubs: { teleport: true } } })
    const callsBefore = renderMarkdown.mock.calls.length
    const ta = w.find('textarea')
    await ta.setValue('hello world')
    await ta.trigger('input')
    await nextTick()
    expect(renderMarkdown.mock.calls.length).toBe(callsBefore)

    // Unmount before 400ms debounce expires — edits should still be saved
    w.unmount()
    expect(node.content).toBe('hello world')
  })
})
