// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

const LoadCanvasState = vi.fn()
const UnapprovedSQL = vi.fn(async () => '')
const RestoreSavedTables = vi.fn(async () => [])
const GetTableDataPath = vi.fn(async () => '')
const CreateView = vi.fn()

vi.mock('../lib/env', () => ({ IS_DESKTOP: true }))
vi.mock('../../bindings/sql.garden/app', () => ({
  SaveCanvasState: vi.fn(async () => {}),
  LoadCanvasState,
  SaveTableData: vi.fn(async () => {}),
  DeleteTableData: vi.fn(async () => {}),
  GetTableDataPath,
  ImportFromPath: vi.fn(async () => {}),
  RestoreSavedTables,
  KeepUnsavedCanvas: vi.fn(async () => {}),
  UnapprovedSQL,
  ImportFileFromBase64: vi.fn(async () => {}),
  CreateView,
}))
vi.mock('./useDuckDB', () => ({
  useDuckDB: () => ({ query: vi.fn(), exec: vi.fn(), getTableInfo: vi.fn() }),
  toBase64: vi.fn(() => ''),
}))

const { usePersistence } = await import('./usePersistence')

describe('usePersistence desktop restore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('awaits CreateView before loadAll resolves', async () => {
    let finished = false
    CreateView.mockImplementationOnce(async () => {
      await new Promise((r) => setTimeout(r, 10))
      finished = true
    })
    LoadCanvasState.mockResolvedValueOnce(JSON.stringify({
      version: 2,
      activeCanvasId: 'c1',
      canvases: [{ id: 'c1', name: 'Main', nodes: [{ kind: 'query', id: 'q1', name: 'v', x: 0, y: 0, sql: 'SELECT 1', isView: true }] }],
    }))
    expect(await usePersistence().loadAll()).toBe(true)
    expect(finished).toBe(true)
  })
})
