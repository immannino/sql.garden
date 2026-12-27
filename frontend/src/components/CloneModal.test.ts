// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import CloneModal from './CloneModal.vue'

const app = vi.hoisted(() => ({ CloneWorkspace: vi.fn() }))
vi.mock('../../bindings/sql.garden/app', () => app)

const settle = async () => { for (let i = 0; i < 5; i++) { await new Promise(r => setTimeout(r)); await nextTick() } }

async function submit() {
  const events: unknown[] = []
  const el = document.body.appendChild(document.createElement('div'))
  createApp(CloneModal, { onClose: () => events.push('close'), onCloned: (p: string) => events.push(p) }).mount(el)
  const input = el.querySelector('input')!
  input.value = 'https://example.com/repo'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  el.querySelector('form')!.dispatchEvent(new Event('submit'))
  await settle()
  return { el, events }
}

describe('CloneModal', () => {
  beforeEach(() => { document.body.innerHTML = ''; vi.clearAllMocks() })

  it('hands a cloned workspace to the window', async () => {
    app.CloneWorkspace.mockResolvedValue({ path: '/w/repo', template: false })
    expect((await submit()).events).toEqual(['/w/repo'])
  })

  it('closes when a template opened in its own window', async () => {
    app.CloneWorkspace.mockResolvedValue({ path: '', template: true })
    expect((await submit()).events).toEqual(['close'])
  })

  it('stays up when cancelled, and shows errors', async () => {
    app.CloneWorkspace.mockResolvedValue({ path: '', template: false })
    expect((await submit()).events).toEqual([])
    document.body.innerHTML = ''
    app.CloneWorkspace.mockRejectedValue(new Error('no such repository'))
    const { el, events } = await submit()
    expect(events).toEqual([])
    expect(el.textContent).toContain('no such repository')
  })
})
