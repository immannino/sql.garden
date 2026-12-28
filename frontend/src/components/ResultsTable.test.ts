// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ResultsTable from './ResultsTable.vue'
import { clearResultsTableState } from '../lib/resultsTable'

describe('ResultsTable', () => {
  const writeText = vi.fn(async (_text: string) => {})

  beforeEach(() => {
    clearResultsTableState()
    writeText.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('renders type badges and renders cells strictly as text (no HTML injection)', () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['id', 'html'],
        columnTypes: ['INTEGER', 'VARCHAR'],
        rows: [{ id: 1, html: '<img src=x onerror=alert(1)>' }],
      },
    })
    const badges = w.findAll('thead .col-type-badge').map((b) => b.text())
    expect(badges).toEqual(['INT', 'TEXT'])

    const cells = w.findAll('tbody td')
    expect(cells[1].text()).toBe('<img src=x onerror=alert(1)>')
    expect(cells[1].element.children.length).toBe(0)
    w.unmount()
  })

  it('cycles sort asc -> desc -> off on header click with typed sorting and nulls last', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['name', 'amount', 'created'],
        columnTypes: ['VARCHAR', 'DOUBLE', 'DATE'],
        rows: [
          { name: 'b', amount: 10, created: '2024-01-10' },
          { name: 'a', amount: null, created: '2024-01-02' },
          { name: 'c', amount: 2, created: null },
        ],
      },
    })

    const amountTh = () => w.findAll('thead th')[1]
    const amountBtn = () => amountTh().find('button.rt-sort-btn')
    const colValues = (colIdx: number) => w.findAll('tbody tr').map((tr) => tr.findAll('td')[colIdx].text())

    expect(amountTh().attributes('aria-sort')).toBe('none')

    // Asc: 2, 10, NULL
    await amountBtn().trigger('click')
    expect(amountTh().attributes('aria-sort')).toBe('ascending')
    expect(colValues(1)).toEqual(['2', '10', 'NULL'])

    // Desc: 10, 2, NULL (null still last)
    await amountBtn().trigger('click')
    expect(amountTh().attributes('aria-sort')).toBe('descending')
    expect(colValues(1)).toEqual(['10', '2', 'NULL'])

    // Off: back to original order
    await amountBtn().trigger('click')
    expect(amountTh().attributes('aria-sort')).toBe('none')
    expect(colValues(1)).toEqual(['10', 'NULL', '2'])

    // Date column sorts by value, nulls last
    const dateBtn = w.findAll('thead th')[2].find('button.rt-sort-btn')
    await dateBtn.trigger('click')
    expect(colValues(2)).toEqual(['2024-01-02', '2024-01-10', 'NULL'])

    w.unmount()
  })

  it('filters rows by text per column across all loaded rows and supports Clear filters', async () => {
    const rows = Array.from({ length: 12 }, (_, i) => ({
      id: i + 1,
      group: i % 2 === 0 ? 'alpha' : 'beta',
      label: i === 11 ? 'special-tail' : `item-${i + 1}`,
    }))
    const w = mount(ResultsTable, {
      props: {
        columns: ['id', 'group', 'label'],
        columnTypes: ['INTEGER', 'VARCHAR', 'VARCHAR'],
        rows,
        maxDisplayRows: 5,
      },
    })

    // Initially capped to 5 displayed rows
    expect(w.findAll('tbody tr')).toHaveLength(5)
    expect(w.find('.results-cap-notice').text()).toContain('Showing 5 of 12 rows')

    // Open filter row
    await w.find('button[aria-label="Filter columns"]').trigger('click')
    const inputs = w.findAll('input.rt-filter-input')
    expect(inputs).toHaveLength(3)

    // Filter finds row #12 even though it was past maxDisplayRows
    await inputs[2].setValue('TAIL')
    expect(w.findAll('tbody tr')).toHaveLength(1)
    expect(w.find('tbody tr td').text()).toBe('12')
    expect(w.find('.rt-match-count').text()).toContain('1 / 12')

    // Clear filters restores rows
    await w.find('.rt-clear-btn').trigger('click')
    expect(w.findAll('tbody tr')).toHaveLength(5)
    w.unmount()
  })

  it('shows truncated scope notice when sorting or filtering truncated results', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['id'],
        columnTypes: ['INTEGER'],
        rows: [{ id: 2 }, { id: 1 }],
        totalRows: 1000,
        truncated: true,
      },
    })

    expect(w.find('.rt-trunc-notice').exists()).toBe(false)

    await w.find('button.rt-sort-btn').trigger('click')
    expect(w.find('.rt-trunc-notice').text()).toContain('Sorting the first 2 rows')

    await w.find('button[aria-label="Filter columns"]').trigger('click')
    await w.find('input.rt-filter-input').setValue('1')
    expect(w.find('.rt-trunc-notice').text()).toContain('Filtering & sorting the first 2 rows')

    w.unmount()
  })

  it('hides and shows columns via the eye menu and notes that exports include all columns', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['id', 'name', 'secret'],
        columnTypes: ['INTEGER', 'VARCHAR', 'VARCHAR'],
        rows: [{ id: 1, name: 'Alice', secret: 'xyz' }],
      },
      attachTo: document.body,
    })

    const eyeBtn = w.find('button.rt-eye-btn')
    await eyeBtn.trigger('click')
    await nextTick()

    const menu = document.body.querySelector('.rt-columns-menu') as HTMLElement
    expect(menu).not.toBeNull()
    expect(menu.textContent).toContain('Exports include all columns.')

    const checkboxes = Array.from(menu.querySelectorAll<HTMLInputElement>('input[type="checkbox"]'))
    expect(checkboxes).toHaveLength(3)
    expect(checkboxes.every((cb) => cb.checked)).toBe(true)

    // Uncheck "secret"
    checkboxes[2].checked = false
    checkboxes[2].dispatchEvent(new Event('change'))
    await nextTick()

    expect(w.findAll('thead .col-name').map((n) => n.text())).toEqual(['id', 'name'])
    expect(w.findAll('tbody td').map((td) => td.text())).toEqual(['1', 'Alice'])
    expect(eyeBtn.text()).toContain('2/3')

    // Hide remaining columns -> fallback with Show all columns
    checkboxes[0].checked = false
    checkboxes[0].dispatchEvent(new Event('change'))
    checkboxes[1].checked = false
    checkboxes[1].dispatchEvent(new Event('change'))
    await nextTick()
    expect(w.find('.rt-empty-state').text()).toContain('All columns are hidden')

    await w.find('.rt-empty-state .rt-reset-link').trigger('click')
    expect(w.findAll('thead .col-name').map((n) => n.text())).toEqual(['id', 'name', 'secret'])

    // Escape closes the menu
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await nextTick()
    expect(document.body.querySelector('.rt-columns-menu')).toBeNull()

    w.unmount()
  })

  it('copies cell text on click and via keyboard Enter/Space with arrow navigation', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['a', 'b'],
        columnTypes: ['VARCHAR', 'INTEGER'],
        rows: [
          { a: 'hello', b: 42 },
          { a: null, b: 99 },
        ],
      },
      attachTo: document.body,
    })

    const cells = w.findAll('tbody td')
    await cells[0].trigger('click')
    expect(writeText).toHaveBeenCalledWith('hello')

    // Keyboard arrow right then Enter copies adjacent cell
    await cells[0].trigger('keydown', { key: 'ArrowRight' })
    await nextTick()
    await cells[1].trigger('keydown', { key: 'Enter' })
    expect(writeText).toHaveBeenLastCalledWith('42')

    // Null cell copies NULL via Space
    await cells[2].trigger('keydown', { key: ' ' })
    expect(writeText).toHaveBeenLastCalledWith('NULL')

    w.unmount()
  })

  it('shares ephemeral view state across instances with the same stateKey', async () => {
    const props = {
      stateKey: 'card:shared-1',
      columns: ['id', 'name'],
      columnTypes: ['INTEGER', 'VARCHAR'],
      rows: [{ id: 2, name: 'Bob' }, { id: 1, name: 'Alice' }],
    }
    const inline = mount(ResultsTable, { props })
    const fullscreen = mount(ResultsTable, { props })

    await inline.find('button.rt-sort-btn').trigger('click')
    await nextTick()

    expect(inline.findAll('tbody tr').map((tr) => tr.find('td').text())).toEqual(['1', '2'])
    expect(fullscreen.findAll('tbody tr').map((tr) => tr.find('td').text())).toEqual(['1', '2'])

    inline.unmount()
    fullscreen.unmount()
  })
})
