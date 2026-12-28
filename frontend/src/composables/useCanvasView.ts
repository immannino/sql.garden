// Per-canvas view mode (2D canvas vs vertical Document log), stored locally on
// this machine per workspace — never written to shared workspace files.
import { reactive } from 'vue'

export type CanvasViewMode = 'canvas' | 'document'

const modes = reactive<Record<string, CanvasViewMode>>({})
let storageKey = ''

function persist(): void {
  if (!storageKey) return
  try {
    const saved: Record<string, CanvasViewMode> = {}
    for (const [id, mode] of Object.entries(modes)) {
      if (mode === 'document') saved[id] = mode
    }
    if (Object.keys(saved).length) localStorage.setItem(storageKey, JSON.stringify(saved))
    else localStorage.removeItem(storageKey)
  } catch { /* storage full or denied */ }
}

/** Loads saved view modes for a workspace (or the app's own canvases). */
export function loadCanvasViews(workspaceKey: string): void {
  storageKey = `sqg:view:${workspaceKey}`
  for (const id of Object.keys(modes)) delete modes[id]
  try {
    const raw = JSON.parse(localStorage.getItem(storageKey) ?? '{}')
    if (raw && typeof raw === 'object') {
      for (const [id, v] of Object.entries(raw)) {
        if (v === 'document') modes[id] = 'document'
      }
    }
  } catch { /* start fresh */ }
}

export function canvasViewMode(canvasId: string): CanvasViewMode {
  return modes[canvasId] === 'document' ? 'document' : 'canvas'
}

export function isDocumentView(canvasId: string): boolean {
  return canvasViewMode(canvasId) === 'document'
}

export function setCanvasViewMode(canvasId: string, mode: CanvasViewMode): void {
  if (!canvasId) return
  if (mode === 'document') modes[canvasId] = 'document'
  else delete modes[canvasId]
  persist()
}

export function toggleCanvasViewMode(canvasId: string): CanvasViewMode {
  const next: CanvasViewMode = isDocumentView(canvasId) ? 'canvas' : 'document'
  setCanvasViewMode(canvasId, next)
  return next
}

export function removeCanvasView(canvasId: string): void {
  if (canvasId in modes) {
    delete modes[canvasId]
    persist()
  }
}
