// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import SyncModal from './SyncModal.vue'

const app = vi.hoisted(() => ({ CheckSharedWorkspace: vi.fn(), SyncSharedWorkspace: vi.fn() }))
vi.mock('../../bindings/sql.garden/app', () => app)

const settle = async () => { for (let i = 0; i < 5; i++) { await new Promise(r => setTimeout(r)); await nextTick() } }

async function open(changes: object) {
  app.CheckSharedWorkspace.mockResolvedValue(changes)
  const events: string[] = []
  const el = document.body.appendChild(document.createElement('div'))
  createApp(SyncModal, { onClose: () => events.push('close'), onSynced: () => events.push('synced') }).mount(el)
  await settle()
  const button = (label: string) => [...el.querySelectorAll('button')].find(b => b.textContent?.trim() === label)!
  return { el, events, button }
}

const changes = { commit: 'abc', incoming: ['new.sql'], conflicts: ['a.sql', 'b.sql'] }

describe('SyncModal', () => {
  beforeEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
    app.SyncSharedWorkspace.mockResolvedValue(undefined)
  })

  it('keeps your files unless you choose theirs', async () => {
    const { el, events, button } = await open(changes)
    el.querySelectorAll<HTMLInputElement>('input[name="b.sql"]')[1].click()
    button('Sync').click()
    await settle()
    expect(app.SyncSharedWorkspace).toHaveBeenCalledWith(changes, ['a.sql'])
    expect(events).toEqual(['synced'])
  })

  it('changes nothing when cancelled', async () => {
    const { events, button } = await open(changes)
    button('Cancel').click()
    expect(app.SyncSharedWorkspace).not.toHaveBeenCalled()
    expect(events).toEqual(['close'])
  })

  it('reloads after a sync that failed part way', async () => {
    app.SyncSharedWorkspace.mockRejectedValue(new Error('disk full'))
    const { el, events, button } = await open(changes)
    button('Sync').click()
    await settle()
    expect(el.textContent).toContain('disk full')
    button('Cancel').click()
    expect(events).toEqual(['synced'])
  })
})
