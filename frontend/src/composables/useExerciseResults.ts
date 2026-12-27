import { reactive, ref } from 'vue'

export interface ExerciseResult {
  attempts:  number
  passed:    boolean | null  // null = never run
  passCount: number
  failCount: number
}

// Module-level singleton — shared across all component instances
const results = reactive<Record<string, ExerciseResult>>({})
// Progress is the student's own, so it's kept on this machine, per workspace,
// and never in the workspace's files.
let storageKey = ''

function save() {
  if (!storageKey) return
  try {
    localStorage.setItem(storageKey, JSON.stringify(results))
  } catch { /* storage full or denied: progress lasts the session */ }
}
let _seq = 0
const navigateRequest = ref<{ id: string; seq: number } | null>(null)

export function useExerciseResults() {
  /** Shows the progress saved for a workspace. */
  function loadProgress(workspaceKey: string) {
    const key = `exercises:v1:${workspaceKey}`
    if (key === storageKey) return
    storageKey = key
    for (const id of Object.keys(results)) delete results[id]
    try {
      Object.assign(results, JSON.parse(localStorage.getItem(key) ?? '{}'))
    } catch { /* start fresh */ }
  }

  function recordAttempt(id: string, passed: boolean) {
    const prev = results[id]
    results[id] = {
      attempts:  (prev?.attempts  ?? 0) + 1,
      passed,
      passCount: (prev?.passCount ?? 0) + (passed ? 1 : 0),
      failCount: (prev?.failCount ?? 0) + (passed ? 0 : 1),
    }
    save()
  }

  function getResult(id: string): ExerciseResult {
    return results[id] ?? { attempts: 0, passed: null, passCount: 0, failCount: 0 }
  }

  function resetResult(id: string) {
    delete results[id]
    save()
  }

  function navigateToNode(id: string) {
    navigateRequest.value = { id, seq: ++_seq }
  }

  return { results, navigateRequest, loadProgress, recordAttempt, getResult, resetResult, navigateToNode }
}
