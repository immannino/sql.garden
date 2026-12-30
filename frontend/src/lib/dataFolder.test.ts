import { describe, it, expect } from 'vitest'
import { dataFormat, folderReadFn, pickedFolder, readDrop, virtualName } from './dataFolder'

const file = (name: string) => new File(['x'], name)

describe('data folders', () => {
  it('names a reader by extension', () => {
    expect(dataFormat('a.PARQUET')).toBe('parquet')
    expect(dataFormat('a.ndjson')).toBe('jsonl')
    expect(dataFormat('notes.md')).toBe('')
  })

  it('skips hidden files and Spark markers, and only combines one format', () => {
    const at = (path: string) => ({ path, file: file(path) })
    const folder = pickedFolder('d', ['year=2025/p.parquet', 'year=2024/p.parquet', '_SUCCESS', '.x.parquet', '_temporary/0/p.parquet', 'notes.md'].map(at))
    expect(folder.files.map((f) => f.path)).toEqual(['year=2024/p.parquet', 'year=2025/p.parquet'])
    expect(folder.format).toBe('parquet')
    expect(pickedFolder('d', ['a.csv', 'b.json'].map(at)).format).toBe('')
  })

  it('builds names and SQL DuckDB reads literally', () => {
    expect(virtualName('r', 'a [1]?.parquet')).toBe('r/a _1__.parquet')
    expect(folderReadFn(["r/it's.parquet", 'r/b.parquet'], 'parquet'))
      .toBe("read_parquet(['r/it''s.parquet', 'r/b.parquet'], union_by_name=true)")
  })

  it('walks a dropped folder, batch by batch', async () => {
    const leaf = (name: string) => ({ name, isFile: true, isDirectory: false, file: (ok: (f: File) => void) => ok(file(name)) })
    const dir = (name: string, ...batches: unknown[][]) => ({
      name, isFile: false, isDirectory: true,
      createReader: () => { let i = 0; return { readEntries: (ok: (e: unknown[]) => void) => ok(batches[i++] ?? []) } },
    })
    const root = dir('events', [leaf('a.parquet')], [dir('day=2', [leaf('b.parquet')])])
    const data = {
      items: [
        { kind: 'file', webkitGetAsEntry: () => root, getAsFile: () => null },
        { kind: 'file', webkitGetAsEntry: () => leaf('loose.csv'), getAsFile: () => file('loose.csv') },
      ],
    } as unknown as DataTransfer
    const { files, folders } = await readDrop(data)
    expect(files.map((f) => f.name)).toEqual(['loose.csv'])
    expect(folders[0].name).toBe('events')
    expect(folders[0].files.map((f) => f.path)).toEqual(['a.parquet', 'day=2/b.parquet'])
  })
})
