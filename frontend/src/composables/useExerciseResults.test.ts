// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'

describe('exercise progress', () => {
  it('survives a restart, separately for each workspace', async () => {
    localStorage.clear()
    const first = (await import('./useExerciseResults')).useExerciseResults()
    first.loadProgress('/a')
    first.recordAttempt('e1', false)
    first.recordAttempt('e1', true)

    vi.resetModules() // the app starting again
    const again = (await import('./useExerciseResults')).useExerciseResults()
    again.loadProgress('/a')
    expect(again.getResult('e1')).toMatchObject({ attempts: 2, passed: true })
    again.loadProgress('/b')
    expect(again.getResult('e1').attempts).toBe(0)
    again.loadProgress('/a')
    again.resetResult('e1')
    again.loadProgress('/b')
    again.loadProgress('/a')
    expect(again.getResult('e1').passed).toBeNull()
  })
})
