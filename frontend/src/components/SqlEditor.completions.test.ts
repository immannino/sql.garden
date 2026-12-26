// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { CompletionContext, type CompletionSource } from '@codemirror/autocomplete'
import { EditorView } from '@codemirror/view'
import { ensureSyntaxTree } from '@codemirror/language'
import SqlEditor from './SqlEditor.vue'
import { toSqlSchema } from '../composables/useServerSchema'

const schema = toSqlSchema([
  { schema_name: 'public', table_name: 'users', column_name: 'id', visible: true },
  { schema_name: 'public', table_name: 'users', column_name: 'email', visible: true },
  { schema_name: 'billing', table_name: 'invoices', column_name: 'amount', visible: false },
  { schema_name: 'public', table_name: 'OrderLines', column_name: 'createdAt', visible: true },
])

/** The labels and inserted text offered at the end of sql. */
async function complete(sql: string, postgres = true) {
  setActivePinia(createPinia())
  const w = mount(SqlEditor, { props: { modelValue: sql, schema, postgres }, attachTo: document.body })
  const state = EditorView.findFromDOM(w.element as HTMLElement)!.state
  ensureSyntaxTree(state, sql.length, 1000)
  const context = new CompletionContext(state, sql.length, true)
  const out: { label: string; apply: string; detail?: string }[] = []
  for (const source of state.languageDataAt<CompletionSource>('autocomplete', sql.length)) {
    const result = await source(context)
    for (const o of result?.options ?? []) out.push({ label: o.label, apply: String(o.apply ?? o.label), detail: o.detail })
  }
  w.unmount()
  return out
}
const labels = async (sql: string) => (await complete(sql)).map((o) => o.label)

describe('completions for a Postgres server', () => {
  it('offers tables, bare when search_path finds them', async () => {
    const got = await labels('select * from u')
    expect(got).toContain('users')
    expect(got).not.toContain('invoices')
    expect(got).toContain('billing')
    expect(await labels('select * from billing.')).toEqual(['invoices'])
  })

  it('offers columns after a table or its alias', async () => {
    expect(await labels('select * from users u where u.')).toEqual(['id', 'email'])
  })

  it('quotes names Postgres would fold to lower case', async () => {
    const t = (await complete('select * from O')).find((o) => o.label === 'OrderLines')!
    expect(t.apply).toBe('"OrderLines"')
  })

  it('suggests functions of where the SQL runs', async () => {
    const pg = await complete('select jsonb_a')
    expect(pg.find((o) => o.label === 'jsonb_agg')?.detail).toBe('Postgres')
    expect(pg.some((o) => o.detail === 'DuckDB')).toBe(false)
    expect((await complete('select jsonb_a', false)).some((o) => o.detail === 'Postgres')).toBe(false)
  })
})
