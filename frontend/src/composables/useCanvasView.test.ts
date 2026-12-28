// @vitest-environment happy-dom
import { beforeEach, describe, expect, it } from 'vitest'
import {
  canvasViewMode,
  isDocumentView,
  loadCanvasViews,
  removeCanvasView,
  setCanvasViewMode,
  toggleCanvasViewMode,
} from './useCanvasView'

describe('useCanvasView', () => {
  beforeEach(() => {
    localStorage.clear()
    loadCanvasViews('ws-a')
  })

  it('defaults to canvas mode and toggles cleanly', () => {
    expect(canvasViewMode('tab_1')).toBe('canvas')
    expect(isDocumentView('tab_1')).toBe(false)

    expect(toggleCanvasViewMode('tab_1')).toBe('document')
    expect(isDocumentView('tab_1')).toBe(true)

    expect(toggleCanvasViewMode('tab_1')).toBe('canvas')
    expect(isDocumentView('tab_1')).toBe(false)
  })

  it('persists per workspace in localStorage without leaking across workspaces', () => {
    setCanvasViewMode('tab_1', 'document')
    setCanvasViewMode('tab_2', 'canvas')

    loadCanvasViews('ws-b')
    expect(isDocumentView('tab_1')).toBe(false)

    loadCanvasViews('ws-a')
    expect(isDocumentView('tab_1')).toBe(true)
    expect(isDocumentView('tab_2')).toBe(false)
  })

  it('cleans up removed canvases', () => {
    setCanvasViewMode('tab_1', 'document')
    removeCanvasView('tab_1')
    expect(isDocumentView('tab_1')).toBe(false)
    loadCanvasViews('ws-a')
    expect(isDocumentView('tab_1')).toBe(false)
  })
})
