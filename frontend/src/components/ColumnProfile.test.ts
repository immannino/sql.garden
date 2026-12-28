// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const query = vi.hoisted(() => vi.fn())
const getTableInfo = vi.hoisted(() => vi.fn())
vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ query, getTableInfo }) }))

const { default: ColumnProfile } = await import('./ColumnProfile.vue')

function deferred<T>() {
  let resolve!: (v: T) => void
  let reject!: (e: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe('ColumnProfile', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = ''
  })

  it('shows a loading state then renders numeric stats, mean, histogram, and top values', async () => {
    const sumDef = deferred<{ rows: Record<string, unknown>[] }>()
    const topDef = deferred<{ rows: Record<string, unknown>[] }>()
    const histDef = deferred<{ rows: Record<string, unknown>[] }>()
    query
      .mockReturnValueOnce(sumDef.promise)
      .mockReturnValueOnce(topDef.promise)
      .mockReturnValueOnce(histDef.promise)

    const w = mount(ColumnProfile, {
      props: { table: 'orders', column: 'amount', type: 'DOUBLE', x: 40, y: 40 },
      attachTo: document.body,
    })

    const dialog = document.querySelector('[role=dialog]')!
    expect(dialog.textContent).toContain('Profiling column')

    sumDef.resolve({
      rows: [{ total_rows: 10, null_count: 2, distinct_count: 4, min_val: '5', max_val: '50', mean_val: 22.5 }],
    })
    topDef.resolve({
      rows: [
        { value: '10', count: 4 },
        { value: '20', count: 2 },
      ],
    })
    histDef.resolve({
      rows: [
        { bucket: 0, count: 5, range_min: 5, range_max: 50 },
        { bucket: 11, count: 3, range_min: 5, range_max: 50 },
      ],
    })
    await flushPromises()

    expect(query).toHaveBeenCalledTimes(3)
    expect(dialog.textContent).toContain('10')
    expect(dialog.textContent).toContain('20.0%')
    expect(dialog.textContent).toContain('Mean')
    expect(dialog.textContent).toContain('22.5')
    expect(dialog.querySelectorAll('.cp-bar-slot')).toHaveLength(12)
    expect(dialog.querySelectorAll('.cp-top-row')).toHaveLength(2)
    w.unmount()
  })

  it('renders a histogram without mean for date columns', async () => {
    const t0 = Date.UTC(2024, 0, 1) / 1000
    const t1 = Date.UTC(2024, 0, 10) / 1000
    query
      .mockResolvedValueOnce({
        rows: [{ total_rows: 3, null_count: 0, distinct_count: 3, min_val: '2024-01-01', max_val: '2024-01-10' }],
      })
      .mockResolvedValueOnce({ rows: [{ value: '2024-01-01', count: 1 }] })
      .mockResolvedValueOnce({ rows: [{ bucket: 0, count: 2, range_min: t0, range_max: t1 }] })

    const w = mount(ColumnProfile, {
      props: { table: 'events', column: 'day', type: 'DATE', x: 20, y: 20 },
      attachTo: document.body,
    })
    await flushPromises()

    const dialog = document.querySelector('[role=dialog]')!
    expect(dialog.textContent).not.toContain('Mean')
    expect(dialog.querySelectorAll('.cp-bar-slot')).toHaveLength(12)
    expect(dialog.querySelector('.cp-hist-axis')?.textContent).toContain('2024-01-01')
    expect(dialog.querySelector('.cp-hist-axis')?.textContent).toContain('2024-01-10')
    w.unmount()
  })

  it('omits mean and histogram for text columns and escapes HTML-like data as text only', async () => {
    const payload = '<img src=x onerror="alert(1)">'
    query
      .mockResolvedValueOnce({
        rows: [{ total_rows: 2, null_count: 0, distinct_count: 1, min_val: payload, max_val: payload }],
      })
      .mockResolvedValueOnce({ rows: [{ value: payload, count: 2 }] })

    const w = mount(ColumnProfile, {
      props: { table: 'notes', column: 'body', type: 'VARCHAR', x: 20, y: 20 },
      attachTo: document.body,
    })
    await flushPromises()

    const dialog = document.querySelector('[role=dialog]')!
    expect(query).toHaveBeenCalledTimes(2)
    expect(dialog.querySelector('img')).toBeNull()
    expect(dialog.textContent).toContain(payload)
    expect(dialog.querySelector('.cp-hist')).toBeNull()
    w.unmount()
  })

  it('resolves column type via getTableInfo when type prop is omitted', async () => {
    getTableInfo.mockResolvedValueOnce([{ name: 'score', type: 'INTEGER' }])
    query
      .mockResolvedValueOnce({ rows: [{ total_rows: 1, null_count: 0, distinct_count: 1, min_val: '7', max_val: '7', mean_val: 7 }] })
      .mockResolvedValueOnce({ rows: [{ value: '7', count: 1 }] })
      .mockResolvedValueOnce({ rows: [{ bucket: 0, count: 1, range_min: 7, range_max: 7 }] })

    const w = mount(ColumnProfile, {
      props: { table: 'scores', column: 'score', x: 20, y: 20 },
      attachTo: document.body,
    })
    await flushPromises()

    expect(getTableInfo).toHaveBeenCalledWith('scores')
    const dialog = document.querySelector('[role=dialog]')!
    expect(dialog.textContent).toContain('INTEGER')
    expect(dialog.textContent).toContain('Mean')
    w.unmount()
  })

  it('shows errors when profiling fails', async () => {
    query.mockRejectedValueOnce(new Error('table not found'))

    const w = mount(ColumnProfile, {
      props: { table: 'missing', column: 'id', type: 'INTEGER', x: 20, y: 20 },
      attachTo: document.body,
    })
    await flushPromises()

    const alert = document.querySelector('[role=alert]')!
    expect(alert.textContent).toContain('table not found')
    w.unmount()
  })

  it('closes on Escape and outside click, but stays open on inside click', async () => {
    query
      .mockResolvedValueOnce({ rows: [{ total_rows: 0, null_count: 0, distinct_count: 0, min_val: null, max_val: null }] })
      .mockResolvedValueOnce({ rows: [] })

    const w = mount(ColumnProfile, {
      props: { table: 't', column: 'c', type: 'VARCHAR', x: 20, y: 20 },
      attachTo: document.body,
    })
    await flushPromises()

    const dialog = document.querySelector<HTMLElement>('[role=dialog]')!
    dialog.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    expect(w.emitted('close')).toBeUndefined()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(w.emitted('close')).toHaveLength(1)

    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    expect(w.emitted('close')).toHaveLength(2)
    w.unmount()
  })
})
