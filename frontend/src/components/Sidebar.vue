<script setup lang="ts">
import { useTables } from '../composables/useTables'
import AppSelect from './AppSelect.vue'
import { ref, computed, reactive, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { useSchemaStore } from '../stores/schema'
import { readingNodes, runAll } from '../composables/useRunAll'
import { useSelection } from '../composables/useSelection'
import type { CanvasNode } from '../stores/schema'
import { outlineTree, type OutlineItem } from '../lib/report'
import type { OutlineTarget } from '../lib/outline'
import ConfirmDialog from './ConfirmDialog.vue'
import ViewSwitcher from './ViewSwitcher.vue'
import { useRenameCard } from '../composables/useRenameCard'
import { useLayerRename } from '../composables/useLayerRename'
import { useActiveView } from '../composables/useActiveView'
import { moveInView, viewCards } from '../lib/views'
import { useContextMenu } from '../composables/useContextMenu'
import { useDocumentPosition } from '../composables/useDocumentPosition'
import { hiddenIds, hideKey, type ViewName } from '../lib/presentation'
import {
  ListConnections,
  SaveConnection,
  DeleteConnection,
  ConnectSaved,
  DisconnectSaved,
  DisconnectNamed,
  AutoConnectAll,
  ListEnvironments,
  SetActiveEnvironment,
  WorkspaceConnections,
  ConnectWorkspaceConnection,
  DisconnectWorkspaceConnection,
  OpenFileDialog,
  GetDatabaseSchemas,
  GetSchemaTables,
  GetTableColumns,
  ListS3Objects,
} from '../../bindings/sql.garden/app'
import type * as main from '../../bindings/sql.garden/models'
import { IS_DESKTOP } from '../lib/env'

const props = withDefaults(defineProps<{
  /** Whose show/hide the eye on each row changes. */
  view?: ViewName
  /** The view on screen: 'canvas', 'document' or a named view's id. */
  mode?: string
  viewShortcut?: string
}>(), { view: 'canvas', mode: 'canvas', viewShortcut: '' })

const emit = defineEmits<{
  focusNode: [id: string]
  createQuery: [{ name: string; sql: string }]
  selectView: [mode: string]
  createView: [kind: 'document' | 'dashboard']
  renameView: [id: string]
  duplicateView: [id: string]
}>()

const schemaStore = useSchemaStore()
const { selectedIds, selectNode } = useSelection()
const { openNodeMenu } = useContextMenu()

// ── Layers tab ────────────────────────────────────────────────────────────────

// The list is the document's outline: top is first, sections hold their cards.
const collapsed = ref(new Set<string>())

// In a named view the list is in the view's order, with the canvas's other
// cards after it.
const activeView = useActiveView()
const namedView = computed(() => (props.view === 'document' ? activeView.value : undefined))
function layerTree(): OutlineItem[] {
  const view = namedView.value
  if (!view) return outlineTree(schemaStore.nodes, schemaStore.manualOrder)
  const included = viewCards(schemaStore.nodes, view)
  const has = new Set(included.map((n) => n.id))
  return outlineTree([...included, ...schemaStore.nodes.filter((n) => !has.has(n.id))], true)
}

interface Row {
  node: CanvasNode
  /** How many folders it's in. */
  depth: number
  /** Rows before and after among its siblings, for the move buttons. */
  prev: string | null
  next: string | null
}

// The outline reads positions, so it recomputes while cards are dragged; keep
// the previous rows when nothing changed, so the list isn't rendered again.
const rows = computed<Row[]>((previous) => {
  const out: Row[] = []
  const walk = (items: OutlineItem[], depth: number) => items.forEach((item, i) => {
    out.push({ node: item.node, depth, prev: items[i - 1]?.node.id ?? null, next: items[i + 1]?.node.id ?? null })
    if (!collapsed.value.has(item.node.id)) walk(item.children, depth + 1)
  })
  walk(layerTree(), 0)
  const same = previous?.length === out.length && out.every((r, i) => {
    const p = previous[i]
    return r.node === p.node && r.depth === p.depth && r.prev === p.prev && r.next === p.next
  })
  return same ? previous! : out
})

const hidden = computed(() => {
  const view = namedView.value
  if (!view) return hiddenIds(schemaStore.nodes, props.view)
  return new Set(schemaStore.nodes.filter((n) => !view.cards.includes(n.id)).map((n) => n.id))
})
const eyeOff = (node: CanvasNode) => (namedView.value ? !namedView.value.cards.includes(node.id) : !!node[hideKey(props.view)])
const eyeTitle = (node: CanvasNode) =>
  namedView.value
    ? `${eyeOff(node) ? 'Add to' : 'Remove from'} ${namedView.value.name}`
    : `${node[hideKey(props.view)] ? 'Show' : 'Hide'} ${props.view === 'canvas' ? 'on the canvas' : 'in the document'}`

/** Reorders: within a named view only the view changes. */
function reorder(ids: string | string[], target: OutlineTarget) {
  const view = namedView.value
  if (!view) schemaStore.arrange(ids, target)
  else schemaStore.setViewCards(view.id, moveInView(schemaStore.nodes, view, [ids].flat(), target))
}

/** The eye acts on the whole selection when its row is part of it. */
function toggleHidden(node: CanvasNode) {
  const ids = selectedIds.value.has(node.id) ? [...selectedIds.value] : [node.id]
  const view = namedView.value
  if (!view) return schemaStore.setHidden(ids, props.view, !node[hideKey(props.view)])
  const off = eyeOff(node)
  const others = view.cards.filter((c) => !ids.includes(c))
  schemaStore.setViewCards(view.id, off ? [...others, ...ids] : others)
}

function toggleSection(id: string) {
  const next = new Set(collapsed.value)
  if (!next.delete(id)) next.add(id)
  collapsed.value = next
}

// The list keeps up: with what's selected anywhere, and with where the
// document has been scrolled to.
const { currentCardId } = useDocumentPosition()

function reveal(id: string | null | undefined) {
  if (!id) return
  nextTick(() => document.querySelector(`[data-layer-id="${CSS.escape(id)}"]`)?.scrollIntoView?.({ block: 'nearest' }))
}

/** Opens the folders around a card. */
function unfold(id: string) {
  const path = (items: OutlineItem[]): string[] | null => {
    for (const item of items) {
      if (item.node.id === id) return []
      const inside = path(item.children)
      if (inside) return [item.node.id, ...inside]
    }
    return null
  }
  const folders = path(layerTree()) ?? []
  if (folders.some((f) => collapsed.value.has(f))) {
    collapsed.value = new Set([...collapsed.value].filter((f) => !folders.includes(f)))
  }
}

watch(selectedIds, (ids) => {
  const [first] = ids
  if (!first || ids.size > 1) return
  unfold(first)
  reveal(first)
})
watch(currentCardId, reveal)

// Where a Shift+click range starts: the last row clicked without Shift.
let anchor: string | null = null

function onItemClick(e: MouseEvent, node: CanvasNode) {
  const from = rows.value.findIndex((r) => r.node.id === anchor)
  if (e.shiftKey && from >= 0) {
    const to = rows.value.findIndex((r) => r.node.id === node.id)
    selectedIds.value = new Set(rows.value.slice(Math.min(from, to), Math.max(from, to) + 1).map((r) => r.node.id))
    return
  }
  anchor = node.id
  const toggle = e.metaKey || e.ctrlKey || e.shiftKey
  selectNode(node.id, toggle)
  if (!toggle) emit('focusNode', node.id)
}

function onItemMenu(e: MouseEvent, node: CanvasNode) {
  // Right-clicking outside the selection acts on that row alone.
  if (!selectedIds.value.has(node.id)) selectNode(node.id, false)
  openNodeMenu(node.id, e.clientX, e.clientY)
}

// Drag-to-reorder state
const dragId = ref<string | null>(null)
const dragIds = ref<string[]>([])
const dropAt = ref<OutlineTarget | null>(null)

function onDragStart(e: DragEvent, id: string) {
  dragId.value = id
  // A selected row brings the rest of the selection.
  dragIds.value = selectedIds.value.has(id) ? [...selectedIds.value] : [id]
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}

function onDragOver(e: DragEvent, row: Row) {
  e.preventDefault()
  e.stopPropagation()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  const el = e.currentTarget as HTMLElement
  const top = e.clientY < el.getBoundingClientRect().top + el.offsetHeight / 2
  // The lower half of a section's row drops into it.
  const into = !top && row.node.kind === 'section'
  dropAt.value = { id: row.node.id, place: top ? 'before' : into ? 'into' : 'after' }
}

function onDragOverEnd(e: DragEvent) {
  e.preventDefault()
  e.stopPropagation()
  dropAt.value = { id: null, place: 'after' }
}

function onDrop(e: DragEvent) {
  e.preventDefault()
  if (dragId.value !== null && dropAt.value) {
    if (dropAt.value.place === 'into' && dropAt.value.id) collapsed.value.delete(dropAt.value.id)
    reorder(dragIds.value, dropAt.value)
  }
  onDragEnd()
}

function onDragEnd() {
  dragId.value = null
  dragIds.value = []
  dropAt.value = null
}

const dropClass = (id: string) =>
  dragId.value !== null && !dragIds.value.includes(id) && dropAt.value?.id === id ? `drop-${dropAt.value.place}` : ''

// ── Connections tab ───────────────────────────────────────────────────────────

type ConnType = 'postgres' | 'sqlite' | 'duckdb' | 'mysql' | 's3'

interface S3FormConfig {
  bucket: string; prefix: string; key: string; secret: string; region: string; endpoint: string
}

// ── Explorer types ────────────────────────────────────────────────────────────

interface ExplorerCol   { name: string; type: string; nullable: boolean }
interface ExplorerTable { name: string; kind: string; open: boolean; cols: ExplorerCol[] | null; loading: boolean }
interface ExplorerSchema { name: string; open: boolean; tables: ExplorerTable[] | null; loading: boolean }
interface ExplorerState { schemas: ExplorerSchema[] | null; loading: boolean; error: string }
interface S3ExplorerState { files: main.S3Object[] | null; loading: boolean; error: string; search: string; sortBy: 'name' | 'date' }

const sidebarWidth = ref(240)
const isResizing = ref(false)
let stopResize: (() => void) | null = null

function startResize(e: MouseEvent) {
  if (e.button !== 0) return
  e.preventDefault()
  stopResize?.()
  isResizing.value = true
  const startX = e.clientX
  const startW = sidebarWidth.value
  function onMove(ev: MouseEvent) {
    sidebarWidth.value = Math.max(160, Math.min(560, startW + ev.clientX - startX))
  }
  function onUp() {
    isResizing.value = false
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    stopResize = null
  }
  stopResize = onUp
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}

onUnmounted(() => stopResize?.())

const activeTab = ref<'layers' | 'connections'>('layers')
const connections = ref<main.ConnectionRecord[]>([])
const connectedIds = ref(new Set<string>())
const connectedAliases = reactive<Record<string, string>>({})
const explorer = reactive<Record<string, ExplorerState>>({})
const s3Explorer = reactive<Record<string, S3ExplorerState>>({})
const connecting = reactive(new Set<string>()) // several can be in flight
const connectErrors = reactive<Record<string, string>>({})
const showForm = ref(false)
const formError = ref('')

const emptyForm = (): { name: string; type: ConnType; dsn: string; readOnly: boolean; sshHost: string } => ({
  name: '', type: 'postgres', dsn: '', readOnly: true, sshHost: '',
})
const form = ref(emptyForm())
const emptyS3Config = (): S3FormConfig => ({
  bucket: '', prefix: '', key: '', secret: '', region: 'us-east-1', endpoint: '',
})
const s3Config = ref(emptyS3Config())

const TYPE_LABELS: Record<ConnType, string> = {
  postgres: 'PostgreSQL',
  sqlite: 'SQLite',
  duckdb: 'DuckDB File',
  mysql: 'MySQL',
  s3: 'Amazon S3 / R2',
}

const TYPE_BADGE: Record<ConnType, string> = {
  postgres: 'PG',
  sqlite: 'SL',
  duckdb: 'DK',
  mysql: 'MY',
  s3: 'S3',
}

const DSN_PLACEHOLDER: Record<ConnType, string> = {
  postgres: 'postgres://user:pass@host:5432/dbname',
  sqlite:   '/path/to/database.db',
  duckdb:   '/path/to/database.duckdb',
  mysql:    'mysql://user:pass@host:3306/dbname',
  s3:       '',
}

const URL_SCHEME_TO_TYPE: Partial<Record<string, ConnType>> = {
  'postgres:': 'postgres', 'postgresql:': 'postgres',
  'mysql:': 'mysql',
  'sqlite:': 'sqlite',
  'duckdb:': 'duckdb',
}

const isFileBased = computed(() => form.value.type === 'sqlite' || form.value.type === 'duckdb')
const isS3Form = computed(() => form.value.type === 's3')

function onDsnInput() {
  const val = form.value.dsn.trim()
  try {
    const url = new URL(val)
    const detected = URL_SCHEME_TO_TYPE[url.protocol]
    if (!detected) return
    form.value.type = detected
    // Auto-fill name from the database path if still empty
    if (!form.value.name) {
      const db = url.pathname.replace(/^\/+/, '')
      if (db) form.value.name = db
    }
  } catch { /* not a URL — leave type alone */ }
}

async function loadConnections() {
  try {
    connections.value = (await ListConnections()) ?? []
  } catch (e) {
    console.warn('Failed to load connections:', e)
  }
}

async function browseFile() {
  const path = await OpenFileDialog()
  if (path) form.value.dsn = path
}

function openForm() {
  form.value = emptyForm()
  s3Config.value = emptyS3Config()
  formError.value = ''
  showForm.value = true
}

function cancelForm() {
  showForm.value = false
  formError.value = ''
}

async function submitForm() {
  formError.value = ''
  const name = form.value.name.trim()
  if (!name) { formError.value = 'Name is required'; return }

  let dsn: string
  if (form.value.type === 's3') {
    if (!s3Config.value.bucket.trim()) { formError.value = 'Bucket name is required'; return }
    dsn = JSON.stringify({
      bucket:   s3Config.value.bucket.trim(),
      prefix:   s3Config.value.prefix.trim(),
      key:      s3Config.value.key.trim(),
      secret:   s3Config.value.secret.trim(),
      region:   s3Config.value.region.trim() || 'us-east-1',
      endpoint: s3Config.value.endpoint.trim(),
    })
  } else {
    dsn = form.value.dsn.trim()
    if (!dsn) { formError.value = 'DSN / path is required'; return }
  }

  try {
    const saved = await SaveConnection({
      id: '', name, type: form.value.type, dsn, readOnly: form.value.readOnly, createdAt: 0,
      sshHost: form.value.type === 'postgres' ? form.value.sshHost.trim() : '',
    } as main.ConnectionRecord)
    connections.value.push(saved)
    showForm.value = false
  } catch (e) {
    formError.value = e instanceof Error ? e.message : String(e)
  }
}

// ── Renaming in Layers ───────────────────────────────────────────────────────
const { renameCard } = useRenameCard()
const { renamingId } = useLayerRename()
const newName = ref('')
const renameFailed = ref('')

watch(renamingId, (id) => {
  const node = schemaStore.nodes.find((n) => n.id === id)
  if (!node) return
  newName.value = node.name
  renameFailed.value = ''
  activeTab.value = 'layers'
  unfold(node.id)
  nextTick(() => document.querySelector<HTMLInputElement>('.layer-rename')?.select())
})

async function commitLayerRename() {
  const node = schemaStore.nodes.find((n) => n.id === renamingId.value)
  if (!node) return
  const failed = await renameCard(node, newName.value)
  renameFailed.value = failed
  // A name that didn't take stays up to be fixed, or left with Escape.
  if (!failed) renamingId.value = null
}

// A saved connection can't be undone back, so its ✕ asks first.
const removing = ref<{ id: string; name: string } | null>(null)

async function removeConnection(id: string) {
  removing.value = null
  if (connectedIds.value.has(id)) {
    try { await DisconnectSaved(id) } catch { /* IF EXISTS — never throws */ }
    connectedIds.value.delete(id)
    delete connectedAliases[id]
    delete explorer[id]
    delete s3Explorer[id]
  }
  delete connectErrors[id]
  await DeleteConnection(id)
  connections.value = connections.value.filter((c) => c.id !== id)
}

// The card pickers list what's attached, so reread it when that changes.
watch(() => connectedIds.value.size, () => useTables().invalidate())

function forget(id: string) {
  connectedIds.value.delete(id)
  delete connectedAliases[id]
  delete explorer[id]
  delete s3Explorer[id]
}

async function connect(conn: main.ConnectionRecord) {
  delete connectErrors[conn.id]
  try {
    const alias = await ConnectSaved(conn.id)
    connectedIds.value.add(conn.id)
    connectedAliases[conn.id] = alias
    if (conn.type === 's3') {
      await loadS3Files(conn.id)
    } else {
      await loadSchemas(conn.id, alias)
    }
  } catch (e) {
    connectErrors[conn.id] = e instanceof Error ? e.message : String(e)
    forget(conn.id)
  }
}

// disconnect detaches a connection. Pass the record it was connected with
// when the saved one may already be removed or renamed.
async function disconnect(id: string, as?: main.ConnectionRecord) {
  try {
    if (as) await DisconnectNamed(as.name, as.type)
    else await DisconnectSaved(id)
  } catch { /* IF EXISTS — never throws */ }
  forget(id)
}

async function toggleConnect(conn: main.ConnectionRecord) {
  connecting.add(conn.id)
  try {
    if (connectedIds.value.has(conn.id)) {
      delete connectErrors[conn.id]
      await disconnect(conn.id)
    } else {
      await connect(conn)
    }
  } finally {
    connecting.delete(conn.id)
  }
}

// syncConnections reloads the list after connections changed outside the app
// (sqlgarden connection add/set/rm): new ones connect, as at startup; removed
// ones disconnect; connected ones whose settings changed reconnect.
async function syncConnections() {
  const before = new Map(connections.value.map((c) => [c.id, c]))
  await loadConnections()
  const now = new Map(connections.value.map((c) => [c.id, c]))
  for (const id of [...connectedIds.value]) {
    // 'ws:' entries are the folder's, not saved ones: they aren't gone.
    if (!id.startsWith('ws:') && !now.has(id)) await disconnect(id, before.get(id))
  }
  for (const id of Object.keys(connectErrors)) {
    if (!id.startsWith('ws:') && !now.has(id)) delete connectErrors[id]
  }
  for (const c of connections.value) {
    const old = before.get(c.id)
    if (!old) {
      await connect(c)
    } else if (old.name !== c.name || old.type !== c.type || old.dsn !== c.dsn || old.readOnly !== c.readOnly || old.sshHost !== c.sshHost) {
      // Reconnect only what was connected (or failing); leave a disconnected one alone.
      const wasOn = connectedIds.value.has(c.id) || c.id in connectErrors
      if (connectedIds.value.has(c.id)) await disconnect(c.id, old)
      if (wasOn) await connect(c)
    }
  }
}

// ── Workspace connections (the folder's connections.yml) ─────────────────────
//
// Listed under the saved ones, keyed 'ws:<alias>', and resolved against the
// active environment. They connect only when the user clicks Connect: a
// workspace can come from anyone.

type ListedConn = main.ConnectionRecord & { ws?: main.WorkspaceConnection }

const environments = ref<{ names: string[]; active: string }>({ names: [], active: '' })
const wsConns = ref<main.WorkspaceConnection[]>([])
const wsKey = (alias: string) => 'ws:' + alias
const wsVisible = computed(() => wsConns.value.filter((c) => !c.saved))
const listedConns = computed<ListedConn[]>(() => [
  ...connections.value,
  ...wsVisible.value.map((c) => ({ id: wsKey(c.alias), name: c.name, type: c.type, dsn: '', readOnly: c.readOnly, createdAt: 0, sshHost: '', ws: c })),
])
const firstWsId = computed(() => (wsVisible.value.length ? wsKey(wsVisible.value[0].alias) : ''))
const wsLive = new Map<string, string>() // key → fingerprint it was connected with

async function loadWorkspaceConnections() {
  if (!IS_DESKTOP) return
  try {
    const info = await ListEnvironments()
    environments.value = { names: info.names ?? [], active: info.active }
    wsConns.value = (await WorkspaceConnections()) ?? []
  } catch (e) {
    console.warn('Failed to load workspace connections:', e)
  }
}

async function connectWs(c: main.WorkspaceConnection) {
  const key = wsKey(c.alias)
  delete connectErrors[key]
  try {
    const alias = await ConnectWorkspaceConnection(c.alias)
    connectedIds.value.add(key)
    connectedAliases[key] = alias
    wsLive.set(key, c.fingerprint)
    if (c.type !== 's3') await loadSchemas(key, alias)
  } catch (e) {
    connectErrors[key] = e instanceof Error ? e.message : String(e)
    forget(key)
  }
}

async function disconnectWs(alias: string, type: string) {
  const key = wsKey(alias)
  try { await DisconnectWorkspaceConnection(alias, type) } catch { /* never attached */ }
  forget(key)
  wsLive.delete(key)
}

async function toggleWs(c: main.WorkspaceConnection) {
  const key = wsKey(c.alias)
  connecting.add(key)
  try {
    if (connectedIds.value.has(key)) {
      delete connectErrors[key]
      await disconnectWs(c.alias, c.type)
    } else {
      await connectWs(c)
    }
  } finally {
    connecting.delete(key)
  }
}

// refreshWorkspaceConnections reloads the list (after the active environment
// or its variables changed). A connected one reconnects only if what it
// resolves to changed, and disconnects if it's gone or can't resolve now.
async function refreshWorkspaceConnections() {
  const before = new Map(wsConns.value.map((c) => [c.alias, c]))
  await loadWorkspaceConnections()
  let changed = false
  for (const [key, fp] of [...wsLive]) {
    const alias = key.slice(3)
    const now = wsVisible.value.find((c) => c.alias === alias)
    if (now && now.fingerprint && now.fingerprint === fp) continue
    await disconnectWs(alias, before.get(alias)?.type ?? now?.type ?? '')
    if (now && now.fingerprint) await connectWs(now)
    changed = true
  }
  // The canvas showed the old environment's data: rerun it.
  if (changed) runAll(readingNodes(schemaStore.nodes))
}

async function switchEnvironment(name: string) {
  try {
    await SetActiveEnvironment(name)
  } catch (e) {
    window.alert(String(e))
  }
  await refreshWorkspaceConnections()
}

function toggleListed(conn: ListedConn) {
  if (conn.ws) toggleWs(conn.ws)
  else toggleConnect(conn)
}

watch(activeTab, (t) => { if (t === 'connections') loadWorkspaceConnections() })

defineExpose({ syncConnections, refreshWorkspaceConnections })

async function loadSchemas(connId: string, alias: string) {
  explorer[connId] = { schemas: null, loading: true, error: '' }
  try {
    const raw = await GetDatabaseSchemas(alias)
    explorer[connId].schemas = (raw ?? []).map((s) => ({
      name: s.name, open: false, tables: null, loading: false,
    }))
  } catch (e) {
    explorer[connId].error = e instanceof Error ? e.message : String(e)
  } finally {
    explorer[connId].loading = false
  }
}

async function loadS3Files(connId: string) {
  const prev = s3Explorer[connId]
  s3Explorer[connId] = { files: null, loading: true, error: '', search: prev?.search ?? '', sortBy: prev?.sortBy ?? 'name' }
  try {
    const raw = await ListS3Objects(connId)
    s3Explorer[connId].files = raw ?? []
  } catch (e) {
    s3Explorer[connId].error = e instanceof Error ? e.message : String(e)
  } finally {
    s3Explorer[connId].loading = false
  }
}

function filteredS3Files(connId: string): main.S3Object[] {
  const state = s3Explorer[connId]
  if (!state?.files) return []
  const q = state.search.trim().toLowerCase()
  let files = q ? state.files.filter((f) => f.name.toLowerCase().includes(q) || f.key.toLowerCase().includes(q)) : [...state.files]
  if (state.sortBy === 'date') {
    files.sort((a, b) => b.lastModified - a.lastModified)
  } else {
    files.sort((a, b) => a.name.localeCompare(b.name))
  }
  return files
}

function formatDate(unix: number): string {
  if (!unix) return ''
  const d = new Date(unix * 1000)
  return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
}

function openS3File(conn: main.ConnectionRecord, file: main.S3Object) {
  let cfg: { bucket: string } = { bucket: '' }
  try { cfg = JSON.parse(conn.dsn) } catch { /* use empty bucket */ }
  const url = `s3://${cfg.bucket}/${file.key}`.replace(/'/g, "''")
  const readFn = file.ext === '.parquet'
    ? `read_parquet('${url}')`
    : (file.ext === '.json' || file.ext === '.jsonl' || file.ext === '.ndjson')
      ? `read_json_auto('${url}')`
      : `read_csv_auto('${url}')`
  emit('createQuery', { name: file.name.replace(/\.[^.]+$/, ''), sql: `SELECT *\nFROM ${readFn}` })
}

async function toggleSchema(connId: string, schema: ExplorerSchema) {
  schema.open = !schema.open
  if (schema.open && schema.tables === null) {
    schema.loading = true
    try {
      const alias = connectedAliases[connId]
      const raw = await GetSchemaTables(alias, schema.name)
      schema.tables = (raw ?? []).map((t) => ({
        name: t.name, kind: t.kind, open: false, cols: null, loading: false,
      }))
    } catch { schema.tables = [] }
    finally { schema.loading = false }
  }
}

async function toggleTable(connId: string, schemaName: string, table: ExplorerTable) {
  table.open = !table.open
  if (table.open && table.cols === null) {
    table.loading = true
    try {
      const alias = connectedAliases[connId]
      table.cols = (await GetTableColumns(alias, schemaName, table.name)) ?? []
    } catch { table.cols = [] }
    finally { table.loading = false }
  }
}

function createQueryFromTable(connId: string, schemaName: string, tableName: string) {
  const alias = connectedAliases[connId]
  const q = (s: string) => `"${s.replace(/"/g, '""')}"`
  const sql = `SELECT * FROM ${q(alias)}.${q(schemaName)}.${q(tableName)} LIMIT 1000`
  const name = tableName
  emit('createQuery', { name, sql })
}

onMounted(async () => {
  if (!IS_DESKTOP) return
  await loadConnections()
  loadWorkspaceConnections() // background — no await
  try {
    const results = await AutoConnectAll()
    for (const r of results ?? []) {
      if (r.error) {
        connectErrors[r.id] = r.error
      } else {
        connectedIds.value.add(r.id)
        connectedAliases[r.id] = r.alias
        const conn = connections.value.find((c) => c.id === r.id)
        if (conn?.type === 's3') {
          loadS3Files(r.id) // background — no await
        } else {
          loadSchemas(r.id, r.alias) // background — no await
        }
      }
    }
  } catch (e) {
    console.warn('AutoConnectAll failed:', e)
  }
})
</script>

<template>
  <aside class="sidebar" :class="{ resizing: isResizing }" :style="{ width: sidebarWidth + 'px' }">
    <div class="sidebar-resize-handle" @mousedown="startResize" />
    <!-- Tab header -->
    <div class="sidebar-tabs">
      <button class="tab-btn" :class="{ active: activeTab === 'layers' }" @click="activeTab = 'layers'">Layers</button>
      <!-- Connections need the desktop app; the browser has only its own DuckDB. -->
      <button v-if="IS_DESKTOP" class="tab-btn" :class="{ active: activeTab === 'connections' }" @click="activeTab = 'connections'">Connections</button>
    </div>

    <!-- ── Layers tab ─────────────────────────────────────────────────────── -->
    <div v-if="activeTab === 'layers'" class="sidebar-body">
      <ViewSwitcher
        :views="schemaStore.views"
        :mode="mode"
        :shortcut="viewShortcut"
        @select="emit('selectView', $event)"
        @create="emit('createView', $event)"
        @rename="emit('renameView', $event)"
        @duplicate="emit('duplicateView', $event)"
      />
      <div class="layers-list" @dragover.prevent @drop="onDrop" @dragend="onDragEnd">
        <template v-for="row in rows" :key="row.node.id">
          <div
            class="layer-item"
            :class="[{ selected: selectedIds.has(row.node.id), dragging: dragId !== null && dragIds.includes(row.node.id), concealed: hidden.has(row.node.id), current: view === 'document' && currentCardId === row.node.id }, dropClass(row.node.id)]"
            :style="row.depth ? { paddingLeft: `${10 + row.depth * 18}px` } : undefined"
            :data-layer-id="row.node.id"
            :draggable="renamingId !== row.node.id"
            @dblclick="renamingId = row.node.id"
            @dragstart="onDragStart($event, row.node.id)"
            @dragover="onDragOver($event, row)"
            @click="onItemClick($event, row.node)"
            @contextmenu.prevent.stop="onItemMenu($event, row.node)"
          >
            <span class="drag-handle">⠿</span>
            <button
              v-if="row.node.kind === 'section'"
              class="layer-fold"
              :title="collapsed.has(row.node.id) ? 'Show cards' : 'Hide cards'"
              :aria-expanded="!collapsed.has(row.node.id)"
              @click.stop="toggleSection(row.node.id)"
            >
              <svg viewBox="0 0 10 10" width="10" height="10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
                <path :d="collapsed.has(row.node.id) ? 'M3.5 2l3 3-3 3' : 'M2 3.5l3 3 3-3'" />
              </svg>
            </button>
            <span class="layer-color-dot" :style="{ background: row.node.color }" />
            <svg v-if="row.node.kind === 'table'" class="node-icon" viewBox="0 0 14 14" fill="none">
              <rect x="1" y="1" width="12" height="12" rx="1.5" stroke="currentColor" stroke-width="1.2"/>
              <line x1="1" y1="4.5" x2="13" y2="4.5" stroke="currentColor" stroke-width="1.2"/>
              <line x1="4.5" y1="4.5" x2="4.5" y2="13" stroke="currentColor" stroke-width="1.2"/>
            </svg>
            <svg v-else-if="row.node.kind === 'query'" class="node-icon" viewBox="0 0 14 14" fill="none">
              <polyline points="2,4 5,7 2,10" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/>
              <line x1="7" y1="10" x2="12" y2="10" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"/>
            </svg>
            <svg v-else-if="row.node.kind === 'chart'" class="node-icon" viewBox="0 0 14 14" fill="none">
              <rect x="1" y="1" width="12" height="12" rx="1.5" stroke="currentColor" stroke-width="1.2"/>
              <polyline points="3,9 5,5 8,7 11,3" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/>
            </svg>
            <svg v-else-if="row.node.kind === 'section'" class="node-icon" viewBox="0 0 14 14" fill="none">
              <rect x="1" y="1" width="12" height="12" rx="1.5" stroke="currentColor" stroke-width="1.2" stroke-dasharray="2 1.5"/>
            </svg>
            <svg v-else class="node-icon" viewBox="0 0 14 14" fill="none">
              <rect x="1" y="2" width="12" height="10" rx="1.5" stroke="currentColor" stroke-width="1.2"/>
              <line x1="3.5" y1="5.5" x2="10.5" y2="5.5" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"/>
              <line x1="3.5" y1="8" x2="7.5" y2="8" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"/>
            </svg>
            <input
              v-if="renamingId === row.node.id"
              v-model="newName"
              class="layer-rename"
              :class="{ failed: renameFailed }"
              :title="renameFailed"
              aria-label="Card name"
              @click.stop
              @dblclick.stop
              @keydown.stop
              @keydown.enter.prevent="commitLayerRename"
              @keydown.escape.prevent="renamingId = null"
              @blur="commitLayerRename"
            />
            <span v-else class="node-name">{{ row.node.name }}</span>
            <div class="layer-actions">
              <button class="layer-act-btn" title="Move up" :disabled="!row.prev" @click.stop="reorder(row.node.id, { id: row.prev, place: 'before' })">↑</button>
              <button class="layer-act-btn" title="Move down" :disabled="!row.next" @click.stop="reorder(row.node.id, { id: row.next, place: 'after' })">↓</button>
            </div>
            <button
              class="layer-eye"
              :class="{ off: eyeOff(row.node) }"
              :title="eyeTitle(row.node)"
              :aria-label="eyeTitle(row.node)"
              :aria-pressed="eyeOff(row.node)"
              @click.stop="toggleHidden(row.node)"
            >
              <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round">
                <path d="M1.5 8s2.4-4.2 6.5-4.2S14.5 8 14.5 8s-2.4 4.2-6.5 4.2S1.5 8 1.5 8Z" />
                <circle cx="8" cy="8" r="1.8" />
                <line v-if="eyeOff(row.node)" x1="2.5" y1="13.5" x2="13.5" y2="2.5" />
              </svg>
            </button>
          </div>
        </template>
        <div v-if="dragId !== null" class="layer-end" :class="{ 'drop-before': dropAt?.id === null }" @dragover="onDragOverEnd" />
      </div>
      <div v-if="!schemaStore.nodes.length" class="empty-hint">No nodes on canvas</div>
    </div>

    <!-- ── Connections tab ────────────────────────────────────────────────── -->
    <div v-else class="sidebar-body">

      <!-- Active environment: resolves { env: NAME } in connections.yml -->
      <div v-if="IS_DESKTOP && (environments.names.length || wsVisible.length)" class="env-row">
        <label class="env-label" for="env-select">Environment</label>
        <AppSelect id="env-select" class="form-input form-select env-select" :value="environments.active" @change="switchEnvironment(($event.target as HTMLSelectElement).value)">
          <option value="">None</option>
          <option v-for="n in environments.names" :key="n" :value="n">{{ n }}</option>
        </AppSelect>
      </div>

      <!-- Add-connection form -->
      <div v-if="showForm" class="conn-form">
        <div class="form-row">
          <label class="form-label">Name</label>
          <input v-model="form.name" class="form-input" placeholder="my_bucket" @keydown.enter="submitForm" />
        </div>
        <div class="form-row">
          <label class="form-label">Type</label>
          <AppSelect v-model="form.type" class="form-input form-select">
            <option v-for="(label, key) in TYPE_LABELS" :key="key" :value="key">{{ label }}</option>
          </AppSelect>
        </div>
        <!-- S3-specific fields -->
        <template v-if="isS3Form">
          <div class="form-row">
            <label class="form-label">Bucket</label>
            <input v-model="s3Config.bucket" class="form-input" placeholder="my-bucket" />
          </div>
          <div class="form-row">
            <label class="form-label">Prefix (optional)</label>
            <input v-model="s3Config.prefix" class="form-input" placeholder="data/" />
          </div>
          <div class="form-row">
            <label class="form-label">Access Key ID <span class="form-optional">optional</span></label>
            <input v-model="s3Config.key" class="form-input" placeholder="AKIA… (blank = use ~/.aws/credentials)" autocomplete="off" />
          </div>
          <div class="form-row">
            <label class="form-label">Secret Access Key <span class="form-optional">optional</span></label>
            <input v-model="s3Config.secret" class="form-input" type="password" placeholder="blank = use local credentials" autocomplete="off" />
          </div>
          <div class="form-row">
            <label class="form-label">Region</label>
            <input v-model="s3Config.region" class="form-input" placeholder="us-east-1" />
          </div>
          <div class="form-row">
            <label class="form-label">Endpoint (optional, for R2/MinIO)</label>
            <input v-model="s3Config.endpoint" class="form-input" placeholder="https://…r2.cloudflarestorage.com" />
          </div>
        </template>
        <!-- DSN / file path for non-S3 -->
        <template v-else>
          <div class="form-row">
            <label class="form-label">{{ isFileBased ? 'File path' : 'Connection string' }}</label>
            <div v-if="isFileBased" class="dsn-row">
              <input v-model="form.dsn" class="form-input dsn-input" :placeholder="DSN_PLACEHOLDER[form.type]" @input="onDsnInput" />
              <button class="browse-btn" title="Browse…" @click="browseFile">…</button>
            </div>
            <textarea v-else v-model="form.dsn" class="form-input form-textarea" :placeholder="DSN_PLACEHOLDER[form.type]" rows="2" @input="onDsnInput" />
          </div>
          <div v-if="form.type === 'postgres'" class="form-row">
            <label class="form-label">SSH host</label>
            <input v-model="form.sshHost" class="form-input" placeholder="optional: bastion or user@host" spellcheck="false" autocapitalize="off" @keydown.enter="submitForm" />
          </div>
          <label class="form-checkbox">
            <input v-model="form.readOnly" type="checkbox" />
            <span>Read-only</span>
          </label>
        </template>
        <div v-if="formError" class="form-error">{{ formError }}</div>
        <div class="form-actions">
          <button class="form-cancel" @click="cancelForm">Cancel</button>
          <button class="form-save" @click="submitForm">Save</button>
        </div>
      </div>

      <!-- "Add" button (hidden while form is open) -->
      <button v-else class="add-conn-btn" @click="openForm">
        <span class="add-icon">+</span> Add connection
      </button>

      <!-- Connection list -->
      <template v-for="conn in listedConns" :key="conn.id">
      <div v-if="conn.id === firstWsId" class="ws-heading" title="Connections listed in this workspace's connections.yml">
        This workspace
        <button class="s3-refresh" title="Read connections.yml again" @click="refreshWorkspaceConnections">↻</button>
      </div>
      <div class="conn-item">
        <div class="conn-top">
          <span class="conn-badge" :class="`badge-${conn.type}`">{{ TYPE_BADGE[conn.type as ConnType] ?? '??' }}</span>
          <span class="conn-name" :title="conn.name">{{ conn.name }}</span>
          <span class="conn-dot" :class="{ connected: connectedIds.has(conn.id) }" :title="connectedIds.has(conn.id) ? 'Connected' : 'Not connected'" />
        </div>
        <template v-if="conn.ws">
          <div v-if="conn.ws.target" class="ws-target" :title="conn.ws.target">{{ conn.ws.target }}</div>
          <div v-if="conn.ws.error" class="conn-error">{{ conn.ws.error }}</div>
          <div v-else-if="conn.ws.missing?.length" class="ws-missing">
            Needs {{ conn.ws.missing.join(', ') }}<template v-if="environments.active"> in {{ environments.active }}</template>.
            Set it in Settings → Environments.
          </div>
        </template>
        <div class="conn-actions">
          <button
            class="conn-btn"
            :class="{ 'conn-btn-active': connectedIds.has(conn.id) }"
            :disabled="connecting.has(conn.id) || (!!conn.ws && !connectedIds.has(conn.id) && (!!conn.ws.error || (conn.ws.missing?.length ?? 0) > 0))"
            :title="conn.ws && !connectedIds.has(conn.id) && conn.ws.variables?.length ? `Uses ${conn.ws.variables.join(', ')}` : undefined"
            @click="toggleListed(conn)"
          >
            {{ connecting.has(conn.id) ? '…' : connectedIds.has(conn.id) ? 'Disconnect' : 'Connect' }}
          </button>
          <button v-if="!conn.ws" class="conn-delete" :disabled="connecting.has(conn.id)" title="Remove this connection" @click="removing = { id: conn.id, name: conn.name }">✕</button>
        </div>
        <div v-if="connectErrors[conn.id]" class="conn-error">{{ connectErrors[conn.id] }}</div>

        <!-- S3 file browser -->
        <div v-if="conn.type === 's3' && s3Explorer[conn.id]" class="explorer">
          <div class="s3-header">
            <span class="s3-count" v-if="s3Explorer[conn.id].files">
              {{ filteredS3Files(conn.id).length }}<template v-if="s3Explorer[conn.id].search"> / {{ s3Explorer[conn.id].files!.length }}</template> files
            </span>
            <div class="s3-header-right">
              <button class="s3-sort-btn" :class="{ active: s3Explorer[conn.id].sortBy === 'name' }" title="Sort by name" @click="s3Explorer[conn.id].sortBy = 'name'">Name</button>
              <button class="s3-sort-btn" :class="{ active: s3Explorer[conn.id].sortBy === 'date' }" title="Sort by modified date" @click="s3Explorer[conn.id].sortBy = 'date'">Date</button>
              <button class="s3-refresh" title="Refresh file list" @click="loadS3Files(conn.id)">↻</button>
            </div>
          </div>
          <div class="s3-search-row">
            <input v-model="s3Explorer[conn.id].search" class="s3-search" placeholder="Filter files…" />
          </div>
          <div v-if="s3Explorer[conn.id].loading" class="ex-loading">Loading…</div>
          <div v-else-if="s3Explorer[conn.id].error" class="ex-error">{{ s3Explorer[conn.id].error }}</div>
          <div v-else-if="!s3Explorer[conn.id].files?.length" class="ex-loading">No importable files found</div>
          <div v-else-if="!filteredS3Files(conn.id).length" class="ex-loading">No matches</div>
          <template v-else>
            <div
              v-for="file in filteredS3Files(conn.id)"
              :key="file.key"
              class="s3-file"
              :title="file.key"
              @click="openS3File(conn, file)"
            >
              <span class="s3-ext" :class="`s3-ext-${file.ext.slice(1)}`">{{ file.ext.slice(1).toUpperCase() }}</span>
              <div class="s3-file-meta">
                <span class="s3-name">{{ file.name }}</span>
                <span v-if="file.lastModified" class="s3-date">{{ formatDate(file.lastModified) }}</span>
              </div>
            </div>
          </template>
        </div>
        <!-- Schema explorer tree (non-S3) -->
        <div v-else-if="explorer[conn.id]" class="explorer">
          <div v-if="explorer[conn.id].loading" class="ex-loading">Loading…</div>
          <div v-else-if="explorer[conn.id].error" class="ex-error">{{ explorer[conn.id].error }}</div>
          <template v-else v-for="schema in explorer[conn.id].schemas" :key="schema.name">
            <!-- Schema row -->
            <button class="ex-schema" @click="toggleSchema(conn.id, schema)">
              <span class="ex-caret">{{ schema.open ? '▾' : '▸' }}</span>
              <span class="ex-schema-name">{{ schema.name }}</span>
              <span v-if="schema.loading" class="ex-spin">⋯</span>
            </button>
            <!-- Tables inside schema -->
            <template v-if="schema.open && schema.tables">
              <template v-for="table in schema.tables" :key="table.name">
                <!-- Table / view row -->
                <div class="ex-table-row">
                  <button class="ex-table" @click="toggleTable(conn.id, schema.name, table)">
                    <span class="ex-caret">{{ table.open ? '▾' : '▸' }}</span>
                    <span class="ex-kind" :class="table.kind === 'view' ? 'ex-kind-view' : 'ex-kind-table'">
                      {{ table.kind === 'view' ? 'V' : 'T' }}
                    </span>
                    <span class="ex-table-name">{{ table.name }}</span>
                    <span v-if="table.loading" class="ex-spin">⋯</span>
                  </button>
                  <button
                    class="ex-table-query-btn"
                    title="Create query node for this table"
                    @click.stop="createQueryFromTable(conn.id, schema.name, table.name)"
                  >+</button>
                </div>
                <!-- Columns inside table -->
                <template v-if="table.open && table.cols">
                  <div v-for="col in table.cols" :key="col.name" class="ex-col">
                    <span class="ex-col-name">{{ col.name }}</span>
                    <span class="ex-col-type">{{ col.type }}</span>
                    <span v-if="col.nullable" class="ex-nullable" title="nullable">?</span>
                  </div>
                </template>
              </template>
            </template>
          </template>
        </div>
      </div>

      </template>

      <div v-if="!listedConns.length && !showForm" class="empty-hint">No saved connections</div>
    </div>
  </aside>
  <Teleport to="body">
    <ConfirmDialog
      v-if="removing"
      :title="`Remove the connection ${removing.name}?`"
      detail="Its saved details are deleted. This can't be undone."
      confirm-label="Remove"
      @confirm="removeConnection(removing.id)"
      @cancel="removing = null"
    />
  </Teleport>
</template>

<style scoped>
.layer-item.current { box-shadow: inset 2px 0 0 var(--accent); }
.layer-item.concealed .node-name,
.layer-item.concealed .node-icon,
.layer-item.concealed .layer-color-dot { opacity: 0.45; }

.layer-eye {
  flex-shrink: 0;
  display: flex;
  padding: 2px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  opacity: 0;
}
.layer-item:hover .layer-eye,
.layer-eye.off,
.layer-eye:focus-visible { opacity: 1; }
.layer-eye:hover { color: var(--text-primary); }

.sidebar {
  position: relative;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border-right: 1px solid var(--border);
  overflow: hidden;
  min-width: 160px;
  max-width: 560px;
}

.sidebar-resize-handle {
  position: absolute;
  right: 0;
  top: 0;
  bottom: 0;
  width: 4px;
  cursor: col-resize;
  z-index: 10;
  transition: background 0.15s;
}
.sidebar-resize-handle:hover { background: rgba(88, 166, 255, 0.3); }
.sidebar.resizing .sidebar-resize-handle { background: rgba(88, 166, 255, 0.5); }
.sidebar.resizing { user-select: none; }

/* ── Tabs ── */
.sidebar-tabs {
  display: flex;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}
.tab-btn {
  flex: 1;
  padding: 7px 4px 6px;
  font-size: 10.5px;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-muted);
  background: transparent;
  border: none;
  cursor: pointer;
  transition: color 0.1s, background 0.1s;
}
.tab-btn:hover { color: var(--text-primary); background: var(--surface-2); }
.tab-btn.active { color: var(--accent); border-bottom: 2px solid var(--accent); }

/* ── Shared body ── */
.sidebar-body {
  flex: 1;
  overflow-y: auto;
  padding: 6px 0 12px;
}

/* ── Layers ── */
.layers-list { padding: 4px 0; }

.layer-item {
  display: flex; align-items: center; gap: 6px;
  width: 100%; padding: 4px 8px 4px 4px;
  font-size: 12px; color: var(--text-secondary);
  background: transparent; border: none; border-radius: 0;
  text-align: left; cursor: pointer;
  transition: color 0.1s, background 0.1s; user-select: none;
  position: relative;
}
.layer-item:hover { color: var(--text-primary); background: var(--surface-2); }
.layer-item.selected { color: var(--accent); background: rgba(88, 166, 255, 0.1); }
.layer-item.dragging { opacity: 0.4; }
.layer-item.drop-before, .layer-end.drop-before { box-shadow: inset 0 2px 0 var(--accent); }
.layer-item.drop-after { box-shadow: inset 0 -2px 0 var(--accent); }
.layer-item.drop-into { outline: 1px solid var(--accent); outline-offset: -1px; }
.layer-end { height: 24px; }
.layer-fold { display: flex; flex-shrink: 0; align-items: center; justify-content: center; border: none; background: none; padding: 0; width: 14px; height: 14px; border-radius: 3px; color: var(--text-muted); cursor: pointer; }
.layer-fold:hover { background: var(--surface-2); color: var(--text-primary); }
.layer-rename { flex: 1; min-width: 0; font: inherit; color: var(--text-primary); background: var(--surface-1); border: 1px solid var(--accent); border-radius: 3px; padding: 0 4px; outline: none; }
.layer-rename.failed { border-color: var(--error, #f85149); }

.drag-handle {
  font-size: 11px; color: var(--text-muted); opacity: 0;
  cursor: grab; flex-shrink: 0; padding: 0 2px; line-height: 1;
  transition: opacity 0.1s;
}
.layer-item:hover .drag-handle { opacity: 0.5; }
.layer-item:active .drag-handle { cursor: grabbing; }

.layer-color-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.node-icon { width: 13px; height: 13px; flex-shrink: 0; opacity: 0.7; }
.layer-item.selected .node-icon { opacity: 1; }
.node-name {
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: var(--font-mono); font-size: 11.5px; flex: 1; min-width: 0;
}

.layer-actions {
  display: none; gap: 2px; flex-shrink: 0;
}
.layer-item:hover .layer-actions { display: flex; }
.layer-act-btn {
  padding: 1px 4px; border-radius: 3px; font-size: 10px; line-height: 1.4;
  background: var(--surface-2); border: 1px solid var(--border);
  color: var(--text-muted); cursor: pointer;
  transition: color 0.1s, border-color 0.1s;
}
.layer-act-btn:hover { color: var(--accent); border-color: var(--accent); }

.layer-act-btn:disabled { opacity: 0.35; cursor: default; }

/* ── Connections: add button ── */
.add-conn-btn {
  display: flex; align-items: center; gap: 5px;
  width: calc(100% - 24px); margin: 6px 12px;
  padding: 5px 8px; border-radius: 5px;
  font-size: 11.5px; color: var(--text-muted);
  background: transparent; border: 1px dashed var(--border);
  cursor: pointer; transition: color 0.1s, border-color 0.1s;
}
.add-conn-btn:hover { color: var(--accent); border-color: var(--accent); }
.add-icon { font-size: 14px; line-height: 1; }

/* ── Connections: form ── */
.conn-form {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  display: flex; flex-direction: column; gap: 6px;
}
.form-row { display: flex; flex-direction: column; gap: 2px; }
.form-label { font-size: 10px; font-weight: 600; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.04em; display: flex; align-items: center; gap: 4px; }
.form-optional { font-weight: 400; font-size: 9px; text-transform: none; letter-spacing: 0; opacity: 0.6; }
.form-input {
  background: var(--surface-2); border: 1px solid var(--border);
  border-radius: 4px; color: var(--text-primary);
  font-size: 11.5px; padding: 4px 6px;
  font-family: var(--font-mono, monospace); outline: none;
}
.form-input:focus { border-color: var(--accent); }
.form-select { font-family: var(--font-sans, sans-serif); cursor: pointer; }
.form-textarea { resize: vertical; min-height: 40px; font-size: 11px; }
.dsn-row { display: flex; gap: 4px; }
.dsn-input { flex: 1; min-width: 0; }
.browse-btn {
  padding: 4px 7px; border-radius: 4px;
  background: var(--surface-3, var(--surface-2)); border: 1px solid var(--border);
  color: var(--text-muted); font-size: 12px; cursor: pointer; flex-shrink: 0;
}
.browse-btn:hover { color: var(--text-primary); }
.form-checkbox {
  display: flex; align-items: center; gap: 5px;
  font-size: 11.5px; color: var(--text-secondary); cursor: pointer;
}
.form-error { font-size: 11px; color: #f87171; }
.form-actions { display: flex; gap: 6px; justify-content: flex-end; }
.form-cancel {
  padding: 4px 10px; border-radius: 4px; font-size: 11.5px;
  background: transparent; border: 1px solid var(--border);
  color: var(--text-muted); cursor: pointer;
}
.form-cancel:hover { color: var(--text-primary); }
.form-save {
  padding: 4px 10px; border-radius: 4px; font-size: 11.5px;
  background: var(--accent); border: none; color: #fff; cursor: pointer;
}
.form-save:hover { opacity: 0.88; }

/* ── Connections: list items ── */
.conn-error {
  font-size: 10.5px; color: #f87171;
  padding: 3px 8px 4px; line-height: 1.3;
  word-break: break-word;
}
.env-row {
  display: flex; align-items: center; gap: 6px;
  padding: 6px 10px; border-bottom: 1px solid var(--border);
}
.env-label { font-size: 10.5px; color: var(--text-muted); flex-shrink: 0; }
.env-select { flex: 1; min-width: 0; padding: 2px 6px; font-size: 11px; }
.ws-heading {
  display: flex; align-items: center; justify-content: space-between;
  padding: 8px 10px 4px; font-size: 10px; font-weight: 600; letter-spacing: 0.05em;
  text-transform: uppercase; color: var(--text-muted); border-bottom: 1px solid var(--border);
}
.ws-target {
  font-family: var(--font-mono); font-size: 10.5px; color: var(--text-muted);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin: -2px 0 5px;
}
.ws-missing { font-size: 10.5px; color: #fbbf24; line-height: 1.35; margin: -2px 0 5px; }
.conn-item {
  padding: 7px 10px 6px;
  border-bottom: 1px solid var(--border);
}
.conn-top { display: flex; align-items: center; gap: 6px; margin-bottom: 5px; }
.conn-badge {
  font-size: 9px; font-weight: 700; letter-spacing: 0.04em;
  padding: 2px 4px; border-radius: 3px; flex-shrink: 0;
  background: var(--surface-2); color: var(--text-muted);
}
.badge-postgres { background: rgba(59,130,246,0.15); color: #60a5fa; }
.badge-sqlite   { background: rgba(16,185,129,0.15); color: #34d399; }
.badge-duckdb   { background: rgba(245,158,11,0.15); color: #fbbf24; }
.badge-mysql    { background: rgba(239,68,68,0.15);  color: #f87171; }
.badge-s3       { background: rgba(251,191,36,0.15); color: #fbbf24; }
.conn-name {
  flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: var(--font-mono); font-size: 11.5px; color: var(--text-primary);
}
.conn-dot {
  width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0;
  background: var(--border);
  transition: background 0.2s;
}
.conn-dot.connected { background: #34d399; }
.conn-actions { display: flex; gap: 5px; align-items: center; }
.conn-btn {
  flex: 1; padding: 3px 0; border-radius: 4px; font-size: 11px;
  background: var(--surface-2); border: 1px solid var(--border);
  color: var(--text-muted); cursor: pointer; transition: all 0.1s;
}
.conn-btn:hover:not(:disabled) { color: var(--accent); border-color: var(--accent); }
.conn-btn.conn-btn-active { color: #f87171; border-color: rgba(248,113,113,0.4); }
.conn-btn.conn-btn-active:hover:not(:disabled) { background: rgba(248,113,113,0.08); }
.conn-btn:disabled { opacity: 0.5; cursor: default; }
.conn-delete {
  padding: 3px 7px; border-radius: 4px; font-size: 11px;
  background: transparent; border: 1px solid transparent;
  color: var(--text-muted); cursor: pointer; transition: all 0.1s; flex-shrink: 0;
}
.conn-delete:hover:not(:disabled) { color: #f87171; border-color: rgba(248,113,113,0.4); }
.conn-delete:disabled { opacity: 0.5; cursor: default; }

/* ── Explorer tree ── */
.explorer { border-top: 1px solid var(--border); padding-bottom: 2px; }
.ex-loading, .ex-error {
  padding: 4px 10px; font-size: 10.5px; color: var(--text-muted); font-style: italic;
}
.ex-error { color: #f87171; font-style: normal; }

.ex-schema {
  display: flex; align-items: center; gap: 4px;
  width: 100%; padding: 3px 8px;
  font-size: 10.5px; font-weight: 600; color: var(--text-secondary);
  background: transparent; border: none; text-align: left; cursor: pointer;
  transition: color 0.1s, background 0.1s;
}
.ex-schema:hover { color: var(--text-primary); background: var(--surface-2); }
.ex-schema-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1; }

.ex-table-row {
  display: flex;
  align-items: center;
  position: relative;
}
.ex-table-row:hover .ex-table-query-btn { opacity: 1; }

.ex-table {
  display: flex; align-items: center; gap: 4px;
  flex: 1; padding: 2px 8px 2px 18px;
  font-size: 10.5px; color: var(--text-secondary);
  background: transparent; border: none; text-align: left; cursor: pointer;
  transition: color 0.1s, background 0.1s;
  min-width: 0;
}
.ex-table:hover { color: var(--text-primary); background: var(--surface-2); }

.ex-table-query-btn {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  margin-right: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 14px;
  font-weight: 400;
  line-height: 1;
  color: var(--text-muted);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 3px;
  opacity: 0;
  transition: opacity 0.1s, color 0.1s, background 0.1s, border-color 0.1s;
}
.ex-table-query-btn:hover {
  color: var(--accent);
  background: rgba(88, 166, 255, 0.1);
  border-color: rgba(88, 166, 255, 0.3);
}

.ex-table-name {
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1;
  font-family: var(--font-mono);
}

.ex-kind {
  font-size: 8px; font-weight: 700; padding: 1px 3px; border-radius: 2px; flex-shrink: 0;
  background: var(--surface-2); color: var(--text-muted);
}
.ex-kind-view { background: rgba(139,92,246,0.15); color: #a78bfa; }
.ex-kind-table { background: rgba(59,130,246,0.12); color: #60a5fa; }

.ex-col {
  display: flex; align-items: center; gap: 4px;
  padding: 1px 8px 1px 28px; font-size: 10px;
}
.ex-col-name {
  font-family: var(--font-mono); color: var(--text-secondary);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1; min-width: 0;
}
.ex-col-type {
  font-family: var(--font-mono); color: var(--text-muted); font-size: 9.5px;
  flex-shrink: 0; max-width: 70px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.ex-nullable { font-size: 9px; color: var(--text-muted); opacity: 0.6; flex-shrink: 0; }
.ex-caret { font-size: 8px; color: var(--text-muted); flex-shrink: 0; width: 8px; }
.ex-spin { font-size: 10px; color: var(--text-muted); flex-shrink: 0; }

/* ── S3 file browser ── */
.s3-header {
  display: flex; align-items: center; justify-content: space-between;
  padding: 3px 8px 3px 10px; border-bottom: 1px solid var(--border);
  gap: 4px;
}
.s3-count { font-size: 10px; color: var(--text-muted); flex-shrink: 0; }
.s3-header-right { display: flex; align-items: center; gap: 3px; flex-shrink: 0; }
.s3-sort-btn {
  padding: 1px 5px; border-radius: 3px; font-size: 9px; font-weight: 600;
  letter-spacing: 0.03em; text-transform: uppercase;
  background: transparent; border: 1px solid var(--border);
  color: var(--text-muted); cursor: pointer; transition: color 0.1s, border-color 0.1s;
}
.s3-sort-btn:hover { color: var(--text-primary); }
.s3-sort-btn.active { color: var(--accent); border-color: var(--accent); }
.s3-refresh {
  padding: 1px 4px; border-radius: 3px; font-size: 12px;
  background: transparent; border: none; color: var(--text-muted); cursor: pointer;
  transition: color 0.1s;
}
.s3-refresh:hover { color: var(--accent); }
.s3-search-row {
  padding: 4px 8px;
  border-bottom: 1px solid var(--border);
}
.s3-search {
  width: 100%; box-sizing: border-box;
  background: var(--surface-2); border: 1px solid var(--border);
  border-radius: 4px; color: var(--text-primary);
  font-size: 10.5px; padding: 3px 6px;
  font-family: var(--font-mono, monospace); outline: none;
}
.s3-search:focus { border-color: var(--accent); }
.s3-search::placeholder { color: var(--text-muted); opacity: 0.6; }
.s3-file {
  display: flex; align-items: flex-start; gap: 5px;
  padding: 3px 10px; font-size: 10.5px; cursor: pointer;
  transition: background 0.1s;
}
.s3-file:hover { background: var(--surface-2); }
.s3-ext {
  font-size: 8px; font-weight: 700; padding: 1px 3px; border-radius: 2px;
  flex-shrink: 0; background: var(--surface-2); color: var(--text-muted);
  margin-top: 1px;
}
.s3-ext-parquet { background: rgba(99,102,241,0.15); color: #818cf8; }
.s3-ext-csv     { background: rgba(16,185,129,0.15); color: #34d399; }
.s3-ext-json,
.s3-ext-jsonl,
.s3-ext-ndjson  { background: rgba(245,158,11,0.15); color: #fbbf24; }
.s3-file-meta {
  flex: 1; min-width: 0;
  display: flex; flex-direction: column; gap: 1px;
}
.s3-name {
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: var(--text-secondary); font-family: var(--font-mono);
}
.s3-file:hover .s3-name { color: var(--text-primary); }
.s3-date {
  font-size: 9px; color: var(--text-muted); opacity: 0.7;
}

/* ── Shared ── */
.empty-hint {
  padding: 16px 12px; font-size: 11.5px;
  color: var(--text-muted); opacity: 0.5; font-style: italic;
}
</style>
