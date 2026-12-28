// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../lib/env', () => ({ IS_DESKTOP: false }))
vi.mock('../../bindings/sql.garden/app', async (orig) => ({
  ...(await orig<object>()),
  GetAppSettings: vi.fn(async () => ({ theme: 'system' })),
  SaveAppSettings: vi.fn(async () => {}),
}))

const { default: SettingsModal } = await import('./SettingsModal.vue')

describe('SettingsModal', () => {
  it('does not show the desktop-only S3 pane on web', () => {
    setActivePinia(createPinia())
    const w = mount(SettingsModal, { props: { initialTab: 's3' } })
    expect(w.text()).not.toContain('S3 / Object Storage')
    w.unmount()
  })

  it('falls back to raw date string when changelog release date is invalid', async () => {
    const origFetch = globalThis.fetch
    globalThis.fetch = vi.fn(async () => ({
      ok: true,
      json: async () => [{
        tag_name: 'v1.0.0',
        name: 'v1.0.0',
        body: 'Notes',
        published_at: 'not-a-date',
        html_url: 'https://example.test/v1.0.0',
      }],
    })) as unknown as typeof fetch
    try {
      setActivePinia(createPinia())
      const w = mount(SettingsModal, { props: { initialTab: 'changelog' } })
      await flushPromises()
      expect(w.text()).toContain('not-a-date')
      expect(w.text()).not.toContain('Invalid Date')
      w.unmount()
    } finally {
      globalThis.fetch = origFetch
    }
  })

  it('includes the claude command prefix in the Claude Code MCP snippet', async () => {
    vi.resetModules()
    vi.doMock('../lib/env', () => ({ IS_DESKTOP: true }))
    vi.doMock('../../bindings/sql.garden/app', async (orig) => ({
      ...(await orig<object>()),
      GetAppSettings: vi.fn(async () => ({ theme: 'system' })),
      SaveAppSettings: vi.fn(async () => {}),
      GetMCPConfigStatus: vi.fn(async () => ({ configured: false })),
    }))
    const { default: DesktopSettingsModal } = await import('./SettingsModal.vue')
    setActivePinia(createPinia())
    const w = mount(DesktopSettingsModal, { props: { initialTab: 'mcp' } })
    expect(w.text()).toContain('claude mcp add --transport http sql-garden')
    w.unmount()
  })
})
