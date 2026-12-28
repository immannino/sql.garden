// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const renameColumn = vi.hoisted(() => vi.fn())
const cardsUsing = vi.hoisted(() => vi.fn(() => [] as string[]))
vi.mock('../composables/useColumnOps', () => ({ useColumnOps: () => ({ renameColumn, cardsUsing }) }))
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
})
