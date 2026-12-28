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

  it('pivots loaded rows with configurable rows, column, value, aggregate, and totals', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['region', 'category', 'amount'],
        columnTypes: ['VARCHAR', 'VARCHAR', 'DOUBLE'],
        rows: [
          { region: 'East', category: 'Books', amount: 10 },
          { region: 'East', category: 'Books', amount: 20 },
          { region: 'East', category: 'Games', amount: 40 },
          { region: 'West', category: 'Books', amount: 30 },
        ],
        sql: 'SELECT region, category, amount FROM sales;',
      },
      attachTo: document.body,
    })

    // Toggle Pivot on
    const pivotBtn = w.find('button.rt-pivot-btn')
    await pivotBtn.trigger('click')
    await nextTick()

    expect(pivotBtn.attributes('aria-pressed')).toBe('true')
    expect(w.find('.rt-pivot-bar').exists()).toBe(true)
    // Default: rows=[region], column=category, value=amount, agg=sum
    expect(w.findAll('thead .col-name').map((c) => c.text())).toEqual(['region', 'Books', 'Games', 'Total'])

    const bodyRows = () => w.findAll('tbody tr').map((tr) => tr.findAll('td').map((td) => td.text()))
    expect(bodyRows()).toEqual([
      ['East', '30', '40', '70'],
      ['West', '30', '', '30'],
      ['Total', '60', '40', '100'],
    ])

    // Switch aggregate to count via AppSelect
    const aggTrigger = w.find('button[aria-label="Pivot aggregate"]')
    await aggTrigger.trigger('click')
    await nextTick()
    const countOpt = Array.from(document.body.querySelectorAll('.app-select-pop li')).find((li) => li.textContent?.trim() === 'count') as HTMLElement
    countOpt.click()
    await nextTick()
    expect(bodyRows()).toEqual([
      ['East', '2', '1', '3'],
      ['West', '1', '0', '1'],
      ['Total', '3', '1', '4'],
    ])

    // Toggle Totals off
    await w.find('.rt-pivot-totals-toggle input').setValue(false)
    expect(w.findAll('thead .col-name').map((c) => c.text())).toEqual(['region', 'Books', 'Games'])
    expect(bodyRows()).toEqual([
      ['East', '2', '1'],
      ['West', '1', '0'],
    ])

    // Click a pivot cell to copy its value
    await w.findAll('tbody td')[1].trigger('click')
    expect(writeText).toHaveBeenCalledWith('2')

    // Copy DuckDB PIVOT SQL
    await w.find('button.rt-pivot-sql-btn').trigger('click')
    expect(writeText).toHaveBeenLastCalledWith(
      expect.stringContaining('PIVOT _pivot_src\nON "category"\nUSING count("amount")\nGROUP BY "region"'),
    )

    // Toggle Pivot off returns to flat table
    await pivotBtn.trigger('click')
    expect(w.find('.rt-pivot-bar').exists()).toBe(false)
    expect(w.findAll('tbody tr')).toHaveLength(4)

    w.unmount()
  })

  it('supports adding/removing row fields, switching to * (rows), and sorting pivot rows while keeping Totals pinned', async () => {
    const w = mount(ResultsTable, {
      props: {
        columns: ['region', 'city', 'category', 'amount'],
        columnTypes: ['VARCHAR', 'VARCHAR', 'VARCHAR', 'DOUBLE'],
        rows: [
          { region: 'East', city: 'NYC', category: 'Books', amount: 10 },
          { region: 'East', city: 'BOS', category: 'Games', amount: 50 },
          { region: 'West', city: 'LA', category: 'Books', amount: 5 },
        ],
      },
      attachTo: document.body,
    })

    await w.find('button.rt-pivot-btn').trigger('click')
    await nextTick()

    // Default rows=['region'], column='city' (2nd non-numeric), value='amount', agg='sum'.
    // Switch column to None so we can test adding a second row field cleanly.
    const pickOption = async (ariaLabel: string, optionText: string) => {
      await w.find(`button[aria-label="${ariaLabel}"]`).trigger('click')
      await nextTick()
      const opt = Array.from(document.body.querySelectorAll('.app-select-pop li'))
        .find((li) => li.textContent?.trim() === optionText) as HTMLElement
      opt.click()
      await nextTick()
    }

    await pickOption('Pivot column field', 'None')
    await pickOption('Add pivot row field', 'city')
    expect(w.findAll('.rt-pivot-chip-text').map((c) => c.text())).toEqual(['region', 'city'])

    // Sort by value column ascending: LA (5), NYC (10), BOS (50), with Total (65) pinned last
    await w.findAll('thead button.rt-sort-btn')[2].trigger('click')
    const rowsAfterSort = w.findAll('tbody tr').map((tr) => tr.findAll('td').map((td) => td.text()))
    expect(rowsAfterSort).toEqual([
      ['West', 'LA', '5'],
      ['East', 'NYC', '10'],
      ['East', 'BOS', '50'],
      ['Total', '', '65'],
    ])

    // Remove row field 'city'
    await w.find('button[aria-label="Remove row field city"]').trigger('click')
    expect(w.findAll('.rt-pivot-chip-text').map((c) => c.text())).toEqual(['region'])

    // Pick '* (rows)' as value -> switches aggregate to count automatically
    await pickOption('Pivot value field', '* (rows)')
    expect(w.find('button[aria-label="Pivot aggregate"]').text()).toContain('count')
    expect(w.findAll('tbody tr').map((tr) => tr.findAll('td').map((td) => td.text()))).toEqual([
      ['East', '2'],
      ['West', '1'],
      ['Total', '3'],
    ])

    // Switch aggregate from count(*) to max -> auto-picks numeric column 'amount'
    await pickOption('Pivot aggregate', 'max')
    expect(w.find('button[aria-label="Pivot value field"]').text()).toContain('amount')
    expect(w.findAll('tbody tr').map((tr) => tr.findAll('td').map((td) => td.text()))).toEqual([
      ['East', '50'],
      ['West', '5'],
      ['Total', '50'],
    ])

    w.unmount()
  })

  it('shows truncation notice, caps output columns with a notice, and renders pivot text safely', async () => {
    const rows = Array.from({ length: 55 }, (_, i) => ({
      grp: '<img src=x onerror=alert(1)>',
      col: i === 0 ? '<b>first</b>' : `c${String(i).padStart(2, '0')}`,
      val: 1,
    }))
    const w = mount(ResultsTable, {
      props: {
        columns: ['grp', 'col', 'val'],
        columnTypes: ['VARCHAR', 'VARCHAR', 'INTEGER'],
        rows,
        totalRows: 5000,
        truncated: true,
        sql: 'SELECT grp, col, val FROM big_table',
      },
    })

    await w.find('button.rt-pivot-btn').trigger('click')
    await nextTick()

    // Truncation warning mentions pivoting first N rows & DuckDB PIVOT SQL
    expect(w.find('.rt-trunc-notice').text()).toContain('Pivoting the first 55 rows of 5,000')
    expect(w.find('.rt-trunc-notice').text()).toContain('DuckDB PIVOT SQL')

    // Column cap notice + capped headers (1 row field + 50 values + Other + Total = 53 headers)
    expect(w.find('.rt-pivot-notice').text()).toContain('Column limit (50): showing 50 of 55')
    expect(w.find('.rt-pivot-notice').text()).toContain('5 grouped in Other')
    expect(w.findAll('thead th')).toHaveLength(53)

    // HTML in row and column values rendered strictly as text
    const rowCell = w.find('tbody tr td')
    expect(rowCell.text()).toBe('<img src=x onerror=alert(1)>')
    expect(rowCell.element.children.length).toBe(0)
    const firstValHead = w.findAll('thead th .col-name')[1]
    expect(firstValHead.text()).toBe('<b>first</b>')
    expect(firstValHead.element.children.length).toBe(0)

    w.unmount()
  })

  it('shares pivot view state across instances with the same stateKey', async () => {
    const props = {
      stateKey: 'card:pivot-shared',
      columns: ['region', 'amount'],
      columnTypes: ['VARCHAR', 'INTEGER'],
      rows: [
        { region: 'East', amount: 5 },
        { region: 'East', amount: 7 },
      ],
    }
    const inline = mount(ResultsTable, { props })
    const fullscreen = mount(ResultsTable, { props })

    await inline.find('button.rt-pivot-btn').trigger('click')
    await nextTick()

    expect(fullscreen.find('.rt-pivot-bar').exists()).toBe(true)
    expect(fullscreen.findAll('tbody tr')[0].findAll('td').map((td) => td.text())).toEqual(['East', '12'])

    inline.unmount()
    fullscreen.unmount()
  })
})
