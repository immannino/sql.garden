// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const renameColumn = vi.hoisted(() => vi.fn())
const cardsUsing = vi.hoisted(() => vi.fn(() => [] as string[]))
const query = vi.hoisted(() => vi.fn())
const getTableInfo = vi.hoisted(() => vi.fn(async () => []))
vi.mock('../composables/useColumnOps', () => ({ useColumnOps: () => ({ renameColumn, cardsUsing }) }))
vi.mock('../composables/useDuckDB', () => ({ useDuckDB: () => ({ query, getTableInfo }) }))
const { default: ColumnName } = await import('./ColumnName.vue')

async function typeName(name: string) {
  const w = mount(ColumnName, { props: { table: 't', column: 'a' } })
  await w.find('.column-name').trigger('dblclick')
  await w.find('input').setValue(name)
  await w.find('input').trigger('keydown.enter')
  await flushPromises()
  return w
}

describe('ColumnName', () => {
  it('renames on Enter', async () => {
    await typeName('amount')
    expect(renameColumn).toHaveBeenLastCalledWith('t', 'a', 'amount')
  })

  it('lists the cards using the column before renaming', async () => {
    renameColumn.mockClear()
    cardsUsing.mockReturnValueOnce(['Revenue'])
    const w = await typeName('amount')
    expect(w.text()).toContain('Used by Revenue')
    expect(renameColumn).not.toHaveBeenCalled()
    await w.find('input').trigger('keydown.enter')
    await flushPromises()
    expect(renameColumn).toHaveBeenCalledOnce()
  })

  it('shows why a rename failed', async () => {
    renameColumn.mockRejectedValueOnce(new Error('already exists'))
    const w = await typeName('b')
    expect(w.text()).toContain('already exists')
    expect(w.find('input').exists()).toBe(true)
  })

  it('opens and closes the column profile from the menu', async () => {
    query
      .mockResolvedValueOnce({ rows: [{ total_rows: 4, null_count: 1, distinct_count: 3, min_val: 'a', max_val: 'c' }] })
      .mockResolvedValueOnce({ rows: [{ value: 'a', count: 2 }] })

    const w = mount(ColumnName, { props: { table: 't', column: 'a', type: 'VARCHAR' }, attachTo: document.body })
    await w.find('.column-more').trigger('click')
    const profileBtn = [...document.querySelectorAll<HTMLButtonElement>('[role=menuitem]')].find((b) => b.textContent === 'Profile')!
    expect(profileBtn).toBeDefined()
    profileBtn.click()
    await flushPromises()

    expect(document.querySelector('[role=menu]')).toBeNull()
    const dialog = document.querySelector('[role=dialog]')!
    expect(dialog).not.toBeNull()
    expect(dialog.textContent).toContain('25.0%')

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(document.querySelector('[role=dialog]')).toBeNull()
    w.unmount()
  })
})
