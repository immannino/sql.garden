// @vitest-environment happy-dom
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { CommunityTemplate } from '../lib/community'

const mockState = vi.hoisted(() => ({
  isDesktop: true,
  listCommunityTemplates: vi.fn<() => Promise<CommunityTemplate[]>>(),
  openCommunityTemplate: vi.fn<(id: string) => Promise<void>>(),
}))

vi.mock('../lib/env', () => ({
  get IS_DESKTOP() {
    return mockState.isDesktop
  },
}))

vi.mock('../lib/community', async (importOriginal) => {
  const orig = await importOriginal<typeof import('../lib/community')>()
  return {
    ...orig,
    listCommunityTemplates: () => mockState.listCommunityTemplates(),
    openCommunityTemplate: (id: string) => mockState.openCommunityTemplate(id),
  }
})

vi.mock('../../bindings/sql.garden/app', () => ({
  ListSampleDatasets: vi.fn().mockResolvedValue([]),
  ListLearnTracks: vi.fn().mockResolvedValue([]),
}))

import DatasetPickerModal from './DatasetPickerModal.vue'

const SAMPLE_TEMPLATES: CommunityTemplate[] = [
  {
    id: 'running-log',
    title: 'Running Log',
    description: 'Track weekly mileage and pace',
    author: 'Ada',
    license: 'CC0-1.0',
    tags: ['fitness', 'personal'],
    webDataHosts: [],
    size: 2804,
  },
  {
    id: 'weather-live',
    title: 'Weather Dashboard',
    description: 'Live weather observations',
    author: 'Grace',
    license: 'MIT',
    tags: ['weather'],
    webDataHosts: ['api.weather.example'],
    size: 4096,
  },
]

function clickCommunityTab(wrapper: ReturnType<typeof mount>) {
  const tabs = wrapper.findAll('.section-tab')
  const communityTab = tabs.find((t) => t.text().includes('Community'))!
  return communityTab.trigger('click')
}

beforeEach(() => {
  mockState.isDesktop = true
  mockState.listCommunityTemplates.mockReset()
  mockState.openCommunityTemplate.mockReset()
})

describe('DatasetPickerModal — Community tab', () => {
  it('fetches only when the Community tab is opened', async () => {
    mockState.listCommunityTemplates.mockResolvedValue(SAMPLE_TEMPLATES)
    const wrapper = mount(DatasetPickerModal)
    await flushPromises()

    expect(mockState.listCommunityTemplates).not.toHaveBeenCalled()

    await clickCommunityTab(wrapper)
    await flushPromises()

    expect(mockState.listCommunityTemplates).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Running Log')
    expect(wrapper.text()).toContain('by Ada')
    expect(wrapper.text()).toContain('CC0-1.0')
  })

  it('shows loading state while fetching, error with Retry, and empty state', async () => {
    let rejectFetch!: (e: Error) => void
    mockState.listCommunityTemplates.mockImplementationOnce(
      () => new Promise((_, rej) => { rejectFetch = rej }),
    )
    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)

    expect(wrapper.text()).toContain('Loading community templates')

    rejectFetch(new Error('offline'))
    await flushPromises()

    expect(wrapper.text()).toContain('offline')
    const retryBtn = wrapper.find('.retry-btn')
    expect(retryBtn.exists()).toBe(true)

    mockState.listCommunityTemplates.mockResolvedValueOnce([])
    await retryBtn.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('No community templates yet')
  })

  it('filters by text search and clickable tags', async () => {
    mockState.listCommunityTemplates.mockResolvedValue(SAMPLE_TEMPLATES)
    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)
    await flushPromises()

    expect(wrapper.findAll('.community-card')).toHaveLength(2)

    // Filter by clicking a tag in the tag bar
    const fitnessBtn = wrapper.findAll('.tag-filter-btn').find((b) => b.text() === 'fitness')!
    await fitnessBtn.trigger('click')
    expect(wrapper.findAll('.community-card')).toHaveLength(1)
    expect(wrapper.text()).toContain('Running Log')
    expect(wrapper.text()).not.toContain('Weather Dashboard')

    // Toggle tag off
    await fitnessBtn.trigger('click')
    expect(wrapper.findAll('.community-card')).toHaveLength(2)

    // Text search
    await wrapper.find('.community-search').setValue('grace')
    expect(wrapper.findAll('.community-card')).toHaveLength(1)
    expect(wrapper.text()).toContain('Weather Dashboard')

    // No match state + Clear filters
    await wrapper.find('.community-search').setValue('nonexistent')
    expect(wrapper.findAll('.community-card')).toHaveLength(0)
    expect(wrapper.text()).toContain('No templates match your filter')
    await wrapper.find('.empty-section .retry-btn').trigger('click')
    expect(wrapper.findAll('.community-card')).toHaveLength(2)
  })

  it('disables Open and shows hosts for templates with webDataHosts', async () => {
    mockState.listCommunityTemplates.mockResolvedValue(SAMPLE_TEMPLATES)
    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)
    await flushPromises()

    const cards = wrapper.findAll('.community-card')
    const localBtn = cards[0].find('.load-btn')
    const webBtn = cards[1].find('.load-btn')

    expect((localBtn.element as HTMLButtonElement).disabled).toBe(false)
    expect((webBtn.element as HTMLButtonElement).disabled).toBe(true)
    expect(cards[1].text()).toContain('api.weather.example')
  })

  it('disables Open while opening, closes on success, and shows errors in the dialog', async () => {
    mockState.listCommunityTemplates.mockResolvedValue([SAMPLE_TEMPLATES[0]])
    let resolveOpen!: () => void
    mockState.openCommunityTemplate.mockImplementationOnce(
      () => new Promise<void>((res) => { resolveOpen = res }),
    )

    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)
    await flushPromises()

    const openBtn = wrapper.find('.community-card .load-btn')
    await openBtn.trigger('click')
    expect((openBtn.element as HTMLButtonElement).disabled).toBe(true)
    expect(mockState.openCommunityTemplate).toHaveBeenCalledWith('running-log')

    resolveOpen()
    await flushPromises()
    expect(wrapper.emitted('close')).toHaveLength(1)

    // Failure shows error inline and does not emit close
    mockState.openCommunityTemplate.mockRejectedValueOnce(new Error('checksum mismatch'))
    await openBtn.trigger('click')
    await flushPromises()
    expect(wrapper.find('.community-open-error').text()).toContain('checksum mismatch')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('renders untrusted catalog text as plain text, never HTML', async () => {
    const xssPayload = '<img src=x onerror="window.__xss=1"><b>evil</b>'
    mockState.listCommunityTemplates.mockResolvedValue([
      {
        id: 'xss-test',
        title: xssPayload,
        description: xssPayload,
        author: xssPayload,
        license: xssPayload,
        tags: [xssPayload],
        webDataHosts: [],
        size: 100,
      },
    ])
    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)
    await flushPromises()

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('b').exists()).toBe(false)
    expect(wrapper.find('.card-name').text()).toBe(xssPayload)
  })

  it('in web sandbox, shows desktop-only notice and never fetches', async () => {
    mockState.isDesktop = false
    const wrapper = mount(DatasetPickerModal)
    await clickCommunityTab(wrapper)
    await flushPromises()

    expect(mockState.listCommunityTemplates).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('desktop app')
  })
})
