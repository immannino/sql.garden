// Which view of each canvas is on screen (the canvas, its document, or a named view), stored locally on
// this machine per workspace — never written to shared workspace files.
import { reactive } from 'vue'

/** 'canvas', 'document', or the id of one of the canvas's named views. */
export type CanvasViewMode = string

const modes = reactive<Record<string, CanvasViewMode>>({})
let storageKey = ''

function persist(): void {
  if (!storageKey) return
  try {
    const saved: Record<string, CanvasViewMode> = {}
    for (const [id, mode] of Object.entries(modes)) {
      if (mode !== 'canvas') saved[id] = mode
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
        if (typeof v === 'string' && v !== 'canvas') modes[id] = v
      }
    }
  } catch { /* start fresh */ }
}

export function canvasViewMode(canvasId: string): CanvasViewMode {
  return modes[canvasId] ?? 'canvas'
}

export function isDocumentView(canvasId: string): boolean {
  return canvasViewMode(canvasId) !== 'canvas'
}

// The document or named view each canvas was last in, for going back to it.
const lastDocument: Record<string, string> = {}

export function documentViewFor(canvasId: string): CanvasViewMode {
  return lastDocument[canvasId] ?? 'document'
}

export function setCanvasViewMode(canvasId: string, mode: CanvasViewMode): void {
  if (!canvasId) return
  const before = mode === 'canvas' ? modes[canvasId] : mode
  if (before) lastDocument[canvasId] = before
  if (mode !== 'canvas') modes[canvasId] = mode
  else delete modes[canvasId]
  persist()
}

export function toggleCanvasViewMode(canvasId: string): CanvasViewMode {
  const next: CanvasViewMode = isDocumentView(canvasId) ? 'canvas' : documentViewFor(canvasId)
  setCanvasViewMode(canvasId, next)
  return next
}

export function removeCanvasView(canvasId: string): void {
  if (canvasId in modes) {
    delete modes[canvasId]
    persist()
  }
}
