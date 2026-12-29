// Whether each view is being edited or just read, kept on this machine.

import { computed, reactive } from 'vue'

const STORAGE = 'sqg:editing'
let saved: Record<string, boolean> = {}
try { saved = JSON.parse(localStorage.getItem(STORAGE) ?? '{}') } catch { /* start fresh */ }
const editing = reactive<Record<string, boolean>>(saved)

export function setViewEditing(key: string, on: boolean): void {
  editing[key] = on
  try { localStorage.setItem(STORAGE, JSON.stringify(editing)) } catch { /* storage full or denied */ }
}

export function useViewEditing(key: () => string, byDefault: boolean) {
  return computed({
    get: () => editing[key()] ?? byDefault,
    set: (on: boolean) => setViewEditing(key(), on),
  })
}
