<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { DATA_SOURCES, MAX_BYTES, facts, formatBytes, matchCount, sorted } from '../lib/datasets'
import type { DataFile, Dataset, Sort } from '../lib/datasets'
import { openExternal } from '../lib/external'

defineProps<{ busy?: boolean }>()
const emit = defineEmits<{ pick: [{ url: string; name: string }] }>()

const query = ref('')
const off = reactive(new Set<string>())
interface Group { source: string; loading: boolean; error: string; results: Dataset[]; total?: number; more: boolean; page: number }
const groups = ref<Group[]>([])
const sort = ref<Sort>('match')
const open = reactive<Record<string, { files?: DataFile[]; error?: string }>>({})
let abort: AbortController | null = null
let asked = ''

function load(g: Group, signal: AbortSignal) {
  g.loading = true
  g.error = ''
  const page = g.page + 1
  DATA_SOURCES.find((s) => s.name === g.source)!.search(asked, signal, page)
    .then((r) => {
      // A source can repeat a result across pages.
      const have = new Set(g.results.map((d) => d.id))
      g.results = [...g.results, ...r.results.filter((d) => !have.has(d.id))]
      g.total = r.total
      g.more = r.more
      g.page = page
    })
    .catch(() => { g.error = 'Could not be reached' })
    .finally(() => { g.loading = false })
}

function search() {
  const q = query.value.trim()
  if (!q) return
  asked = q
  abort?.abort()
  const mine = (abort = new AbortController())
  for (const key of Object.keys(open)) delete open[key]
  groups.value = DATA_SOURCES.filter((s) => !off.has(s.name)).map((s) => ({ source: s.name, loading: true, error: '', results: [], more: false, page: 0 }))
  for (const g of groups.value) load(g, mine.signal)
}

/** The badge on a source once it has answered. */
function badge(name: string): string {
  const g = groups.value.find((x) => x.source === name)
  return g?.page ? matchCount(g.results.length, g.total, g.more) : ''
}
onBeforeUnmount(() => abort?.abort())

async function showFiles(d: Dataset) {
  const key = `${d.source}/${d.id}`
  if (open[key]) { delete open[key]; return }
  open[key] = {}
  try {
    open[key] = { files: await d.files() }
  } catch {
    open[key] = { error: 'No files could be listed' }
  }
}

const toggle = (name: string) => { if (!off.delete(name)) off.add(name) }
const tableName = (d: Dataset) => d.title.split('/').pop()!
</script>

<template>
  <div class="data-search">
    <form class="bar" @submit.prevent="search">
      <input v-model="query" type="search" placeholder="Search public datasets…" />
      <button type="submit" :disabled="!query.trim()">Search</button>
    </form>
    <div class="sources">
      <button v-for="s in DATA_SOURCES" :key="s.name" :class="{ on: !off.has(s.name) }" :aria-pressed="!off.has(s.name)" @click="toggle(s.name)">{{ s.name }}<span v-if="badge(s.name)" class="badge">{{ badge(s.name) }}</span></button>
    </div>
    <label v-if="groups.length" class="sort">
      Sort
      <select v-model="sort">
        <option value="match">Best match</option>
        <option value="downloads">Most downloaded</option>
        <option value="updated">Recently updated</option>
      </select>
    </label>
    <p v-if="!groups.length" class="note">Your search is sent to the sources you leave on. Check a dataset's license before you share what you make with it.</p>

    <section v-for="g in groups" :key="g.source">
      <h3>{{ g.source }}<span v-if="badge(g.source)" class="badge">{{ badge(g.source) }}</span></h3>
      <p v-if="!g.results.length && !g.loading && !g.error" class="note">Nothing found</p>
      <article v-for="d in sorted(g.results, sort)" :key="d.id">
        <div class="head">
          <strong>{{ d.title }}</strong>
          <button v-if="d.page" class="link" @click="openExternal(d.page)">Page ↗</button>
          <button v-if="d.source !== 'Kaggle'" class="files-toggle" :aria-expanded="!!open[`${d.source}/${d.id}`]" @click="showFiles(d)">Files<span v-if="open[`${d.source}/${d.id}`]?.files || d.fileCount !== undefined" class="badge">{{ open[`${d.source}/${d.id}`]?.files?.length ?? d.fileCount }}</span> <span aria-hidden="true">{{ open[`${d.source}/${d.id}`] ? '▴' : '▾' }}</span></button>
        </div>
        <p v-if="d.description">{{ d.description }}</p>
        <p class="note">{{ [...facts(d), `License: ${d.license || 'not stated'}`].join(' · ') }}</p>
        <template v-if="open[`${d.source}/${d.id}`]">
          <p v-if="open[`${d.source}/${d.id}`].error" class="note">{{ open[`${d.source}/${d.id}`].error }}</p>
          <p v-else-if="!open[`${d.source}/${d.id}`].files" class="note">Loading…</p>
          <p v-else-if="!open[`${d.source}/${d.id}`].files!.length" class="note">No file here can be imported directly. Download it from the page.</p>
          <ul v-else>
            <li v-for="f in open[`${d.source}/${d.id}`].files" :key="f.url">
              <span class="file">{{ f.label }}</span>
              <span class="note">{{ formatBytes(f.bytes) }}</span>
              <button :disabled="busy || (f.bytes ?? 0) > MAX_BYTES" :title="(f.bytes ?? 0) > MAX_BYTES ? 'Too large to import from here' : ''" @click="emit('pick', { url: f.url, name: tableName(d) })">Import</button>
            </li>
          </ul>
        </template>
      </article>
      <p v-if="g.loading" class="note">Searching…</p>
      <p v-else-if="g.error" class="note">{{ g.error }} <button v-if="g.results.length" @click="load(g, abort!.signal)">Try again</button></p>
      <button v-else-if="g.more" class="more" @click="load(g, abort!.signal)">More from {{ g.source }}</button>
    </section>
  </div>
</template>

<style scoped>
.data-search { display: flex; flex-direction: column; gap: 10px; padding: 12px 16px; overflow-y: auto; min-height: 0; max-height: 55vh; font-size: 12px; }
.data-search > * { flex-shrink: 0; }
.bar { display: flex; gap: 6px; }
.bar input { flex: 1; padding: 6px 10px; border: 1px solid var(--border); border-radius: 6px; background: var(--surface-2); color: var(--text-primary); font-size: 12px; }
button { padding: 4px 10px; font-size: 11.5px; border: 1px solid var(--border); border-radius: 5px; background: var(--surface-2); color: var(--text-primary); cursor: pointer; }
button:disabled { opacity: 0.4; cursor: default; }
.sources { display: flex; flex-wrap: wrap; gap: 6px; }
.sources button { color: var(--text-muted); border-radius: 999px; }
.sources button.on { color: var(--accent); border-color: var(--accent); }
h3 { margin: 6px 0; font-size: 11px; text-transform: uppercase; color: var(--text-muted); }
article { border-top: 1px solid var(--border); padding: 8px 0; }
p { margin: 3px 0; }
.note { color: var(--text-muted); font-size: 11px; }
.head { display: flex; gap: 8px; align-items: baseline; }
.head strong { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.badge { margin-left: 5px; padding: 0 5px; border-radius: 999px; background: var(--surface-1); border: 1px solid var(--border); color: var(--text-muted); font-size: 10px; font-weight: 600; text-transform: none; }
.sort { align-self: flex-end; display: flex; align-items: center; gap: 6px; color: var(--text-muted); font-size: 11px; }
.sort select { padding: 2px 6px; border: 1px solid var(--border); border-radius: 5px; background: var(--surface-2); color: var(--text-primary); font-size: 11.5px; }
.more { margin-top: 4px; }
.files-toggle { padding: 2px 8px; white-space: nowrap; }
.link { border: none; background: none; color: var(--accent); padding: 0; }
ul { list-style: none; margin: 6px 0 0; padding: 0; max-height: 160px; overflow-y: auto; }
li { display: flex; gap: 8px; align-items: center; padding: 2px 0; }
.file { flex: 1; min-width: 0; overflow-wrap: anywhere; }
</style>
