// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { EditorState } from '@codemirror/state'
import { CompletionContext, type CompletionSource } from '@codemirror/autocomplete'
import { PostgreSQL } from '@codemirror/lang-sql'
import { columnSource } from './sqlCompletions'

const users = ['id', 'email']
const orders = ['user_id', 'total_cents', 'createdAt']
const schema = { users, 'public.users': users, orders, 'public.orders': orders, 'billing.invoices': ['amount'] }

/** What's suggested at |, as the text that would be written. */
async function at(q: string, explicit = false): Promise<string[]> {
  const pos = q.indexOf('|')
  const state = EditorState.create({ doc: q.replace('|', ''), extensions: [PostgreSQL] })
  const source: CompletionSource = columnSource(schema)
  const r = await source(new CompletionContext(state, pos, explicit))
  if (!r) return []
  const typed = state.sliceDoc(r.from, pos).toLowerCase()
  return r.options.filter((o) => o.label.toLowerCase().split('.').pop()!.startsWith(typed)).map((o) => (o.apply as string) ?? o.label)
}

describe('columnSource', () => {
  it('suggests columns of the tables in the statement', async () => {
    expect(await at('SELECT em| FROM users')).toEqual(['email'])
    expect(await at('SELECT * FROM users u, orders o WHERE t|')).toEqual(['total_cents'])
    expect(await at('UPDATE users SET em|')).toEqual(['email'])
    expect(await at('INSERT INTO orders (us|')).toEqual(['user_id'])
    expect(await at('SELECT * FROM billing.invoices WHERE am|')).toEqual(['amount'])
    expect(await at('SELECT created| FROM orders')).toEqual(['"createdAt"'])
    expect(await at('SELECT "cre| FROM orders')).toEqual(['"createdAt"'])
  })

  it('knows an alias inside a subquery', async () => {
    expect(await at('SELECT * FROM users u WHERE EXISTS (SELECT 1 FROM orders o WHERE o.|)')).toEqual(['user_id', 'total_cents', '"createdAt"'])
  })

  it("knows a CTE's columns", async () => {
    expect(await at('WITH big AS (SELECT * FROM orders) SELECT b.| FROM big b')).toEqual(['user_id', 'total_cents', '"createdAt"'])
    expect(await at('WITH t AS (SELECT u.id AS uid, count(*) n, lower(email) FROM users u GROUP BY 1) SELECT | FROM t', true)).toEqual(['uid', 'n'])
    expect(await at('WITH a(x, y) AS (SELECT 1, 2), b AS (SELECT * FROM a) SELECT b.| FROM b')).toEqual(['x', 'y'])
    expect(await at('WITH recent AS (SELECT id FROM users) SELECT * FROM rec|')).toContain('recent')
  })

  it('offers tables outside the search path where a table goes', async () => {
    expect(await at('SELECT * FROM inv|')).toEqual(['billing.invoices'])
  })

  it('keeps to its own statement, and out of strings and comments', async () => {
    expect(await at('SELECT * FROM users; SELECT em|')).toEqual([])
    expect(await at("SELECT 'em|' FROM users")).toEqual([])
    expect(await at('SELECT 1 FROM users -- em|')).toEqual([])
    expect(await at('SELECT | FROM users')).toEqual([])
    expect(await at('SELECT | FROM users', true)).toEqual(['id', 'email'])
  })
})
