// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAutoSize } from './useAutoSize'
import { useSchemaStore } from '../stores/schema'

describe('useAutoSize.fitToContent', () => {
  it('finds markdown cards by data-node-id', () => {
    setActivePinia(createPinia())
    const store = useSchemaStore()
    store.addMarkdownNode({ id: 'md_1', name: 'Note', x: 0, y: 0, content: 'hi', w: 300, h: 200 })

    const card = document.createElement('div')
    card.setAttribute('data-node-id', 'md_1')
    const rendered = document.createElement('div')
    rendered.className = 'md-rendered'
    Object.defineProperty(rendered, 'scrollHeight', { value: 120, configurable: true })
    card.appendChild(rendered)
    document.body.appendChild(card)
    try {
      expect(useAutoSize().fitToContent('md_1')).toBe(true)
    } finally {
      card.remove()
    }
  })
})
