import { describe, expect, it } from 'vitest'
import { orderedExercises } from './exerciseOrder'
import type { CanvasNode } from '../stores/schema'

const ex = (id: string, y: number, nextId?: string) => ({ kind: 'exercise', id, x: 0, y, nextId }) as CanvasNode
const ids = (nodes: CanvasNode[]) => orderedExercises(nodes).map((n) => n.id)

describe('orderedExercises', () => {
  it('follows nextId, then goes top to bottom', () => {
    expect(ids([ex('c', 0), ex('a', 10, 'b'), ex('b', 5)])).toEqual(['c', 'a', 'b'])
  })
  it('keeps every exercise of a loop, once', () => {
    expect(ids([ex('a', 0, 'b'), ex('b', 1, 'a')])).toEqual(['a', 'b'])
  })
})
