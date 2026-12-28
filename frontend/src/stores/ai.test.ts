import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const SendAIMessage = vi.fn()
vi.mock('../../bindings/sql.garden/app', () => ({
  GetAISettings: vi.fn(),
  SaveAISettings: vi.fn(),
  SendAIMessage,
}))

const { useAiStore } = await import('./ai')

describe('useAiStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    SendAIMessage.mockReset()
  })

  it('excludes failed empty assistant messages from subsequent request history', async () => {
    const store = useAiStore()
    SendAIMessage.mockRejectedValueOnce(new Error('rate limited'))
    await store.send('first')
    expect(store.messages).toHaveLength(2)
    expect(store.messages[1].error).toBe('rate limited')

    SendAIMessage.mockResolvedValueOnce({ content: 'ok', canvasActions: [] })
    await store.send('second')
    expect(SendAIMessage).toHaveBeenLastCalledWith([
      { role: 'user', content: 'first' },
      { role: 'user', content: 'second' },
    ], false)
  })

  it('sends Allow changes only when it is on', async () => {
    const store = useAiStore()
    expect(store.allowChanges).toBe(false)
    store.allowChanges = true
    SendAIMessage.mockResolvedValueOnce({ content: 'ok', canvasActions: [] })
    await store.send('import it')
    expect(SendAIMessage.mock.lastCall![1]).toBe(true)
  })
})
