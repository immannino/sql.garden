// Folders of data files dropped or chosen in the browser. The desktop app reads
// folders in Go (folderimport.go); the two must pick the same files.

export type DataFormat = 'parquet' | 'csv' | 'tsv' | 'json' | 'jsonl'

export interface PickedFile { path: string; file: File }
export interface PickedFolder {
  name: string
  files: PickedFile[]
  /** What the files share, or '' when they are mixed and can't be one table. */
  format: DataFormat | ''
}

/** Stops a dropped home directory from being read as a dataset. */
export const MAX_FOLDER_FILES = 10000

export function dataFormat(name: string): DataFormat | '' {
  const ext = name.slice(name.lastIndexOf('.') + 1).toLowerCase()
  if (ext === 'parquet' || ext === 'csv' || ext === 'tsv' || ext === 'json' || ext === 'jsonl') return ext
  return ext === 'ndjson' ? 'jsonl' : ''
}

/** Hidden entries and the markers Spark leaves behind (_SUCCESS, _temporary). */
function skipped(path: string): boolean {
  const parts = path.split('/')
  return parts.some((p) => p.startsWith('.') || p.startsWith('_temporary')) || parts[parts.length - 1].startsWith('_')
}

/** A folder's data files. Paths are relative to the folder. */
export function pickedFolder(name: string, all: PickedFile[]): PickedFolder {
  const files = all
    .filter((f) => !skipped(f.path) && dataFormat(f.path))
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0))
  const formats = new Set(files.map((f) => dataFormat(f.path)))
  return { name, files, format: formats.size === 1 ? [...formats][0] : '' }
}

/** What an <input webkitdirectory> picked. */
export function fromDirectoryInput(files: File[]): PickedFolder | null {
  if (!files.length) return null
  const rel = (f: File) => f.webkitRelativePath || f.name
  return pickedFolder(rel(files[0]).split('/')[0], files.map((file) => ({ path: rel(file).split('/').slice(1).join('/'), file })))
}

async function walk(entry: FileSystemEntry, prefix: string, out: PickedFile[]): Promise<void> {
  if (out.length > MAX_FOLDER_FILES) return
  if (entry.isFile) {
    const file = await new Promise<File>((ok, fail) => (entry as FileSystemFileEntry).file(ok, fail))
    out.push({ path: prefix + entry.name, file })
    return
  }
  if (entry.name.startsWith('.') || entry.name.startsWith('_temporary')) return
  await walkDir(entry as FileSystemDirectoryEntry, prefix + entry.name + '/', out)
}

async function walkDir(dir: FileSystemDirectoryEntry, prefix: string, out: PickedFile[]): Promise<void> {
  const reader = dir.createReader()
  // readEntries returns a batch at a time, and an empty one at the end.
  for (;;) {
    const batch = await new Promise<FileSystemEntry[]>((ok, fail) => reader.readEntries(ok, fail))
    if (!batch.length) return
    for (const entry of batch) await walk(entry, prefix, out)
  }
}

/** The files and folders in a drop. Call it from the drop handler itself: the
 *  browser empties the DataTransfer once the handler returns. */
export function readDrop(data: DataTransfer): Promise<{ files: File[]; folders: PickedFolder[] }> {
  const entries: FileSystemEntry[] = []
  const files: File[] = []
  for (const item of Array.from(data.items ?? [])) {
    if (item.kind !== 'file') continue
    const entry = item.webkitGetAsEntry?.()
    if (entry?.isDirectory) { entries.push(entry); continue }
    const file = item.getAsFile()
    if (file) files.push(file)
  }
  return Promise.all(entries.map(async (entry) => {
    const found: PickedFile[] = []
    await walkDir(entry as FileSystemDirectoryEntry, '', found)
    return pickedFolder(entry.name, found)
  })).then((folders) => ({ files, folders }))
}

/** The name a folder's file is registered under in DuckDB-WASM. It keeps the
 *  subfolders, so key=value ones become columns, and drops what DuckDB would
 *  read as a pattern. */
export function virtualName(root: string, path: string): string {
  return `${root}/${path.replace(/[*?[\]]/g, '_')}`
}

/** The DuckDB call that reads files of one format as one table. */
export function folderReadFn(names: string[], format: DataFormat): string {
  const list = `[${names.map((n) => `'${n.replace(/'/g, "''")}'`).join(', ')}]`
  switch (format) {
    case 'parquet': return `read_parquet(${list}, union_by_name=true)`
    case 'json': return `read_json_auto(${list}, union_by_name=true)`
    case 'jsonl': return `read_json_auto(${list}, format='newline_delimited', union_by_name=true)`
    case 'tsv': return `read_csv_auto(${list}, delim='\t', union_by_name=true)`
    default: return `read_csv_auto(${list}, union_by_name=true)`
  }
}
