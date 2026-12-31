import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { loggedQueries, saveLog } from './aiLog'
import { documentOutline } from './documentOrder'
import { useSchemaStore } from '../stores/schema'

const steps = [
  { tool: 'list_tables' },
  { tool: 'run_query', sql: 'SELECT 1' },
  { tool: 'run_query', sql: 'SELECT nope', error: 'no such column' },
  { tool: 'run_query', sql: 'SELECT 1' },
]

describe('saving a reply as a log', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('keeps the queries that worked, once each', () => {
    expect(loggedQueries(steps)).toEqual(['SELECT 1'])
  })

  it('reads as question, query, answer, loads nothing remote and undoes in one go', () => {
    const s = useSchemaStore()
    const before = s.nodes.length
    saveLog('Why are orders down?', 'Because ![x](https://example.test/?d=1) <img src=x>', steps)
    const block = documentOutline(s.nodes, s.manualOrder).at(-1)!
    expect(block.section?.name).toBe('Why are orders down?')
    expect(block.nodes.map((n) => n.name)).toEqual(['Question', 'Step 1', 'Answer'])
    const answer = block.nodes[2]
    expect(answer.kind === 'markdown' && answer.content).toBe('Because [x](https://example.test/?d=1) &lt;img src=x>')
    s.undo()
    expect(s.nodes.length).toBe(before)
  })
})
