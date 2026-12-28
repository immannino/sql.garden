// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ExportTemplateModal from './ExportTemplateModal.vue'

const app = vi.hoisted(() => ({ ExportAsTemplate: vi.fn() }))
vi.mock('../../bindings/sql.garden/app', () => app)

const settle = async () => { for (let i = 0; i < 5; i++) { await new Promise((r) => setTimeout(r)); await nextTick() } }

function mountModal(props: Record<string, unknown> = {}) {
  const events: string[] = []
  const el = document.body.appendChild(document.createElement('div'))
  createApp(ExportTemplateModal, {
    canvasName: 'Main',
    explore: [{ name: 'Dashboard', dashboard: true, rows: [['q1', 'c1']] }],
    paramCards: ['Revenue'],
    onClose: () => events.push('close'),
    ...props,
  }).mount(el)
  return { el, events }
}

function setField(el: HTMLElement, selector: string, value: string) {
  const input = el.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!
  input.value = value
  input.dispatchEvent(new Event('input'))
}

describe('ExportTemplateModal', () => {
  beforeEach(() => { document.body.innerHTML = ''; vi.clearAllMocks() })

  it('mentions active canvas only, submits metadata, and shows omitted items and check problems', async () => {
    const prepare = vi.fn().mockResolvedValue(undefined)
    app.ExportAsTemplate.mockResolvedValue({
      path: '/tmp/my-template',
      tables: 2,
      nodes: 4,
      explore: 1,
      omitted: ['Ingest card "Feed"', 'Query-variable values on "Revenue" (defaults in SQL are kept)'],
      problems: ['canvas.json: query "Broken": table missing'],
    })

    const { el, events } = mountModal({ multiCanvas: true, prepare })
    expect(el.textContent).toContain('active canvas (Main) only')

    setField(el, 'input[placeholder="Personal Finance"]', 'Sales Template')
    setField(el, 'textarea', 'Monthly sales dashboard.')
    setField(el, 'input[placeholder="Your Name"]', 'Ada')
    await nextTick()

    el.querySelector('form')!.dispatchEvent(new Event('submit'))
    await settle()

    expect(prepare).toHaveBeenCalledOnce()
    expect(app.ExportAsTemplate).toHaveBeenCalledWith({
      title: 'Sales Template',
      description: 'Monthly sales dashboard.',
      author: 'Ada',
      license: 'CC-BY-4.0',
      explore: [{ name: 'Dashboard', dashboard: true, rows: [['q1', 'c1']] }],
      paramCards: ['Revenue'],
    })
    expect(el.textContent).toContain('/tmp/my-template')
    expect(el.textContent).toContain('Ingest card "Feed"')
    expect(el.textContent).toContain('table missing')

    const done = [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Done')!
    done.click()
    expect(events).toEqual(['close'])
  })

  it('stays open when the folder dialog is cancelled, and shows errors', async () => {
    app.ExportAsTemplate.mockResolvedValue({ path: '', tables: 0, nodes: 0, explore: 0, omitted: [], problems: [] })
    const { el } = mountModal({ defaultTitle: 'Demo' })
    setField(el, 'textarea', 'Desc')
    setField(el, 'input[placeholder="Your Name"]', 'Ada')
    await nextTick()
    el.querySelector('form')!.dispatchEvent(new Event('submit'))
    await settle()
    expect(el.querySelector('form')).not.toBeNull()

    app.ExportAsTemplate.mockRejectedValue(new Error('table "big" is 6.00 MB, which exceeds the 5 MB template limit'))
    el.querySelector('form')!.dispatchEvent(new Event('submit'))
    await settle()
    expect(el.textContent).toContain('table "big" is 6.00 MB')
  })

  it('blocks exporting when the session is a locked template', () => {
    const { el } = mountModal({ locked: true, defaultTitle: 'Locked' })
    const submitBtn = el.querySelector<HTMLButtonElement>('button[type="submit"]')!
    expect(submitBtn.disabled).toBe(true)
    expect(el.textContent).toContain('file access is off')
  })
})
