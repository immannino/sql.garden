<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type * as main from '../../bindings/sql.garden/models'
import { IS_DESKTOP } from '../lib/env'
import {
  listCommunityTemplates,
  openCommunityTemplate,
  collectTags,
  filterCommunityTemplates,
  hasWebDataHosts,
  type CommunityTemplate,
} from '../lib/community'

const emit = defineEmits<{
  close: []
  load: [id: string]
  loadLearn: [id: string]
  openLink: []
}>()

type Section = 'builtin' | 'learn' | 'community'
const activeSection = ref<Section>('builtin')

const datasets = ref<main.SampleDataset[]>([])
const learnTracks = ref<main.LearnTrack[]>([])
const loading = ref<string | null>(null)

// ── Community templates (desktop only, fetched lazily on tab open) ───────────
const communityTemplates = ref<CommunityTemplate[]>([])
const communityStatus = ref<'idle' | 'loading' | 'loaded' | 'error'>('idle')
const communityError = ref<string | null>(null)
const communityOpenError = ref<string | null>(null)
const openingTemplateId = ref<string | null>(null)
const searchQuery = ref('')
const selectedTag = ref<string | null>(null)

const availableTags = computed(() => collectTags(communityTemplates.value))
const filteredTemplates = computed(() =>
  filterCommunityTemplates(communityTemplates.value, searchQuery.value, selectedTag.value),
)

async function loadCommunityTemplates() {
  if (!IS_DESKTOP) return
  communityStatus.value = 'loading'
  communityError.value = null
  communityOpenError.value = null
  try {
    communityTemplates.value = await listCommunityTemplates()
    communityStatus.value = 'loaded'
  } catch (e) {
    communityError.value = e instanceof Error ? e.message : String(e)
    communityStatus.value = 'error'
  }
}

watch(activeSection, (section) => {
  if (section === 'community' && IS_DESKTOP && communityStatus.value === 'idle') {
    loadCommunityTemplates()
  }
})

function toggleTag(tag: string) {
  selectedTag.value = selectedTag.value === tag ? null : tag
}

function clearFilters() {
  searchQuery.value = ''
  selectedTag.value = null
}

async function openTemplate(tpl: CommunityTemplate) {
  if (openingTemplateId.value !== null || hasWebDataHosts(tpl)) return
  openingTemplateId.value = tpl.id
  communityOpenError.value = null
  try {
    await openCommunityTemplate(tpl.id)
    emit('close')
  } catch (e) {
    communityOpenError.value = e instanceof Error ? e.message : String(e)
  } finally {
    openingTemplateId.value = null
  }
}

onMounted(async () => {
  // First: closing while the lists load must still remove it.
  window.addEventListener('keydown', onKey)
  try {
    const { ListSampleDatasets, ListLearnTracks } = await import('../../bindings/sql.garden/app')
    datasets.value = (await ListSampleDatasets()) ?? []
    learnTracks.value = (await ListLearnTracks()) ?? []
  } catch {
    // Not running in Wails — fall back to web (WASM) data
    try {
      const [{ WEB_DATASETS }, { WEB_LEARN_TRACKS }] = await Promise.all([
        import('../lib/webSampleData'),
        import('../lib/learnTracksWeb'),
      ])
      datasets.value = WEB_DATASETS as unknown as main.SampleDataset[]
      learnTracks.value = WEB_LEARN_TRACKS as unknown as main.LearnTrack[]
    } catch { /* ignore */ }
  }
})
onUnmounted(() => window.removeEventListener('keydown', onKey))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
function onBackdrop(e: MouseEvent) {
  if ((e.target as HTMLElement).classList.contains('modal-backdrop')) emit('close')
}
async function select(id: string) {
  loading.value = id
  emit('load', id)
}
async function selectLearn(id: string) {
  loading.value = id
  emit('loadLearn', id)
}
</script>

<template>
  <div class="modal-backdrop" @mousedown="onBackdrop">
    <div class="modal" role="dialog" aria-label="Samples">
      <!-- Header -->
      <div class="modal-header">
        <div class="modal-title-group">
          <h2 class="modal-title">Open Sample</h2>
          <p class="modal-subtitle">Load a dataset, learning canvas, or community template</p>
        </div>
        <button class="close-btn" title="Close" @click="emit('close')">
          <svg viewBox="0 0 16 16" fill="none">
            <line x1="3" y1="3" x2="13" y2="13" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>
            <line x1="13" y1="3" x2="3" y2="13" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>
          </svg>
        </button>
      </div>

      <!-- Section tabs -->
      <div class="section-tabs">
        <button
          v-for="s in (['builtin', 'learn', 'community'] as Section[])"
          :key="s"
          class="section-tab"
          :class="{ active: activeSection === s }"
          @click="activeSection = s"
        >
          <template v-if="s === 'builtin'">
            <svg viewBox="0 0 14 14" fill="none"><rect x="1" y="1" width="12" height="12" rx="1.5" stroke="currentColor" stroke-width="1.2"/><line x1="1" y1="4.5" x2="13" y2="4.5" stroke="currentColor" stroke-width="1.2"/><line x1="4.5" y1="4.5" x2="4.5" y2="13" stroke="currentColor" stroke-width="1.2"/></svg>
            Built-in
          </template>
          <template v-else-if="s === 'learn'">
            <svg viewBox="0 0 14 14" fill="none"><path d="M7 1L1 4.5v1l6 3.5 6-3.5v-1L7 1z" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"/><path d="M1 8l6 3.5L13 8" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/></svg>
            Learn SQL
          </template>
          <template v-else>
            <svg viewBox="0 0 14 14" fill="none"><circle cx="7" cy="7" r="5.5" stroke="currentColor" stroke-width="1.2"/><path d="M1.8 7h10.4M7 1.5c1.6 1.5 2.5 3.4 2.5 5.5S8.6 11 7 12.5M7 1.5C5.4 3 4.5 4.9 4.5 7S5.4 11 7 12.5" stroke="currentColor" stroke-width="1.1"/></svg>
            Community
          </template>
        </button>
      </div>

      <!-- Built-in datasets -->
      <div v-if="activeSection === 'builtin'" class="dataset-grid">
        <div
          v-for="ds in datasets"
          :key="ds.id"
          class="dataset-card"
          :class="{ loading: loading === ds.id }"
        >
          <div class="card-icon">{{ ds.icon }}</div>
          <div class="card-body">
            <div class="card-name">{{ ds.name }}</div>
            <div class="card-desc">{{ ds.description }}</div>
            <div class="card-meta">
              <span class="card-tables">{{ ds.tables?.length ?? 0 }} tables</span>
              <span class="card-dot">·</span>
              <span class="card-rows">{{ ds.rowCount.toLocaleString() }} rows</span>
            </div>
            <div class="card-tags">
              <span v-for="t in ds.tables" :key="t" class="tag">{{ t }}</span>
            </div>
          </div>
          <button class="load-btn" :disabled="loading !== null" @click="select(ds.id)">
            <span v-if="loading === ds.id" class="spinner" />
            <span v-else>Load</span>
          </button>
        </div>
      </div>

      <!-- Learn SQL tracks -->
      <div v-else-if="activeSection === 'learn'" class="dataset-grid">
        <div
          v-for="lt in learnTracks"
          :key="lt.id"
          class="dataset-card learn-card"
          :class="{ loading: loading === lt.id }"
        >
          <div class="card-icon">{{ lt.icon }}</div>
          <div class="card-body">
            <div class="card-name">
              {{ lt.name }}
              <span class="level-badge" :class="`level-${lt.level.toLowerCase()}`">{{ lt.level }}</span>
            </div>
            <div class="card-desc">{{ lt.description }}</div>
            <div class="card-meta">
              <span>{{ lt.chapters }} chapters</span>
              <span class="card-dot">·</span>
              <span>{{ lt.tables?.length ?? 0 }} tables</span>
              <span class="card-dot">·</span>
              <span>{{ lt.rowCount.toLocaleString() }} rows</span>
            </div>
            <div class="card-tags">
              <span v-for="tag in lt.tags" :key="tag" class="tag">{{ tag }}</span>
            </div>
          </div>
          <button class="load-btn" :disabled="loading !== null" @click="selectLearn(lt.id)">
            <span v-if="loading === lt.id" class="spinner" />
            <span v-else>Open</span>
          </button>
        </div>
        <div v-if="learnTracks.length === 0" class="empty-section">
          No learning tracks available.
        </div>
      </div>

      <!-- Community templates -->
      <div v-else class="community-panel">
        <!-- Web sandbox notice -->
        <div v-if="!IS_DESKTOP" class="community-state">
          <svg viewBox="0 0 48 48" fill="none">
            <rect x="6" y="9" width="36" height="24" rx="2.5" stroke="currentColor" stroke-width="1.5" opacity="0.5"/>
            <path d="M18 39h12M24 33v6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" opacity="0.5"/>
          </svg>
          <h3>Community templates need the desktop app</h3>
          <p>
            Templates open in their own locked window in the sql.garden desktop app and aren't available in the web sandbox.
          </p>
        </div>

        <!-- Loading -->
        <div v-else-if="communityStatus === 'loading'" class="community-state">
          <span class="spinner spinner-lg" />
          <p>Loading community templates…</p>
        </div>

        <!-- Fetch error -->
        <div v-else-if="communityStatus === 'error'" class="community-state" role="alert">
          <h3>Couldn't load community templates</h3>
          <p class="community-error-text">{{ communityError }}</p>
          <button type="button" class="retry-btn" @click="loadCommunityTemplates">Retry</button>
        </div>

        <!-- Loaded -->
        <template v-else>
          <div v-if="communityTemplates.length === 0" class="community-state">
            <h3>No community templates yet</h3>
            <p>Published templates will appear here once they are added to the catalog.</p>
            <button type="button" class="community-link" @click="emit('openLink')">Have a link? Open it…</button>
          </div>

          <template v-else>
            <div class="community-controls">
              <input
                v-model="searchQuery"
                type="search"
                class="community-search"
                placeholder="Search templates…"
                aria-label="Search community templates"
              />
              <button type="button" class="community-link" @click="emit('openLink')">Have a link? Open it…</button>
              <div v-if="availableTags.length > 0" class="community-tag-bar">
                <button
                  type="button"
                  class="tag-filter-btn"
                  :class="{ active: selectedTag === null }"
                  @click="selectedTag = null"
                >
                  All
                </button>
                <button
                  v-for="tag in availableTags"
                  :key="tag"
                  type="button"
                  class="tag-filter-btn"
                  :class="{ active: selectedTag === tag }"
                  @click="toggleTag(tag)"
                >
                  {{ tag }}
                </button>
              </div>
            </div>

            <div v-if="communityOpenError" class="community-open-error" role="alert">
              <span class="community-open-error-msg">{{ communityOpenError }}</span>
              <button
                type="button"
                class="community-open-error-dismiss"
                title="Dismiss error"
                @click="communityOpenError = null"
              >
                ×
              </button>
            </div>

            <div v-if="filteredTemplates.length === 0" class="empty-section">
              <p>No templates match your filter.</p>
              <button type="button" class="retry-btn" @click="clearFilters">Clear filters</button>
            </div>

            <div v-else class="dataset-grid community-grid">
              <div
                v-for="tpl in filteredTemplates"
                :key="tpl.id"
                class="dataset-card community-card"
                :class="{
                  loading: openingTemplateId === tpl.id,
                  'community-card-disabled': hasWebDataHosts(tpl),
                }"
              >
                <div class="card-body">
                  <div class="card-name">{{ tpl.title }}</div>
                  <div class="card-meta">
                    <span>by {{ tpl.author }}</span>
                    <span class="card-dot">·</span>
                    <span>{{ tpl.license }}</span>
                  </div>
                  <div class="card-desc">{{ tpl.description }}</div>
                  <div v-if="hasWebDataHosts(tpl)" class="web-data-notice">
                    Can't be opened yet — downloads data from {{ (tpl.webDataHosts ?? []).join(', ') }}
                  </div>
                  <div v-if="(tpl.tags ?? []).length > 0" class="card-tags">
                    <button
                      v-for="tag in tpl.tags"
                      :key="tag"
                      type="button"
                      class="tag tag-btn"
                      :class="{ active: selectedTag === tag }"
                      @click="toggleTag(tag)"
                    >
                      {{ tag }}
                    </button>
                  </div>
                </div>
                <button
                  type="button"
                  class="load-btn"
                  :disabled="openingTemplateId !== null || hasWebDataHosts(tpl)"
                  @click="openTemplate(tpl)"
                >
                  <span v-if="openingTemplateId === tpl.id" class="spinner" />
                  <span v-else>Open</span>
                </button>
              </div>
            </div>
          </template>
        </template>
      </div>

      <div class="modal-footer">
        <p class="footer-note">
          <template v-if="activeSection === 'community'">
            Templates open in a new window with file and network access off. Your current canvas isn't touched.
          </template>
          <template v-else>
            Loading a sample will clear your current canvas. Attached databases stay connected.
          </template>
        </p>
        <button class="skip-btn" @click="emit('close')">Start blank</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.modal {
  width: 680px;
  max-height: 82vh;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  box-shadow: 0 32px 80px rgba(0, 0, 0, 0.5);
}

/* Header */
.modal-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 20px 22px 16px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}
.modal-title-group { display: flex; flex-direction: column; gap: 3px; }
.modal-title { font-size: 15px; font-weight: 600; color: var(--text-primary); margin: 0; }
.modal-subtitle { font-size: 12px; color: var(--text-muted); margin: 0; }
.close-btn {
  width: 26px; height: 26px;
  display: flex; align-items: center; justify-content: center;
  color: var(--text-muted); background: transparent; border: none; border-radius: 5px;
  flex-shrink: 0; margin-top: 2px; transition: color 0.15s, background 0.15s;
}
.close-btn:hover { color: var(--text-primary); background: var(--surface-2); }
.close-btn svg { width: 14px; height: 14px; }

/* Section tabs */
.section-tabs {
  display: flex;
  border-bottom: 1px solid var(--border);
  background: var(--surface-0);
  flex-shrink: 0;
}
.section-tab {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 9px 18px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-secondary);
  background: none;
  border: none;
  border-bottom: 2px solid transparent;
  cursor: pointer;
  transition: color 0.1s, border-color 0.1s;
  white-space: nowrap;
}
.section-tab svg { width: 13px; height: 13px; flex-shrink: 0; }
.section-tab:hover:not(.active) { color: var(--text-primary); }
.section-tab.active { color: var(--accent); border-bottom-color: var(--accent); }

/* Dataset grid */
.dataset-grid {
  overflow-y: auto;
  padding: 14px 22px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  flex: 1;
}

.dataset-card {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 14px 16px;
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 8px;
  transition: border-color 0.15s, background 0.15s;
}
.dataset-card:hover { border-color: var(--accent); background: var(--surface-1); }
.dataset-card.loading { opacity: 0.7; }
.community-card-disabled:hover { border-color: var(--border); background: var(--surface-0); }

.card-icon { font-size: 26px; line-height: 1; flex-shrink: 0; margin-top: 2px; }
.card-body { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 0; }
.card-name {
  font-size: 13px; font-weight: 600; color: var(--text-primary);
  display: flex; align-items: center; gap: 7px;
}
.card-desc { font-size: 12px; color: var(--text-secondary); line-height: 1.5; }
.card-meta { display: flex; align-items: center; gap: 5px; font-size: 11px; color: var(--text-muted); }
.card-dot { opacity: 0.5; }
.card-tags { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 2px; }
.tag {
  font-family: var(--font-mono); font-size: 10.5px;
  color: var(--text-secondary); background: var(--surface-2);
  border: 1px solid var(--border); border-radius: 3px; padding: 1px 5px;
}
.tag-btn {
  cursor: pointer;
  transition: color 0.12s, border-color 0.12s, background 0.12s;
}
.tag-btn:hover { color: var(--text-primary); border-color: var(--accent); }
.tag-btn.active {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--surface-1);
}

/* Level badge */
.level-badge {
  font-size: 9px; font-weight: 700; letter-spacing: 0.05em;
  border-radius: 3px; padding: 1px 5px; flex-shrink: 0;
}
.level-beginner { background: rgba(16,185,129,0.15); color: #34d399; }
.level-intermediate { background: rgba(245,158,11,0.15); color: #f59e0b; }
.level-advanced { background: rgba(239,68,68,0.15); color: #f87171; }

/* Load button */
.load-btn {
  flex-shrink: 0; padding: 6px 16px; font-size: 12px; font-weight: 500;
  color: #fff; background: var(--accent); border: none; border-radius: 6px;
  transition: opacity 0.15s; min-width: 60px;
  display: flex; align-items: center; justify-content: center; align-self: center;
  cursor: pointer;
}
.load-btn:hover:not(:disabled) { opacity: 0.85; }
.load-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.spinner {
  width: 12px; height: 12px;
  border: 2px solid rgba(255,255,255,0.3); border-top-color: #fff;
  border-radius: 50%; animation: spin 0.7s linear infinite;
}
.spinner-lg {
  width: 22px; height: 22px;
  border-color: var(--border); border-top-color: var(--accent);
}
@keyframes spin { to { transform: rotate(360deg); } }

.empty-section {
  padding: 32px; text-align: center; color: var(--text-muted); font-size: 13px;
  display: flex; flex-direction: column; align-items: center; gap: 10px;
}
.empty-section p { margin: 0; }

/* Community panel */
.community-panel {
  flex: 1;
  min-height: 260px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.community-state {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 40px;
  text-align: center;
  color: var(--text-muted);
}
.community-state svg { width: 48px; height: 48px; }
.community-state h3 { font-size: 14px; font-weight: 600; color: var(--text-secondary); margin: 0; }
.community-state p { font-size: 12.5px; line-height: 1.6; max-width: 380px; margin: 0; }
.community-error-text { color: #f87171; }

.community-controls {
  padding: 12px 22px 10px;
  border-bottom: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex-shrink: 0;
}

.community-search {
  width: 100%;
  box-sizing: border-box;
  padding: 7px 10px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  outline: none;
}
.community-search:focus { border-color: var(--accent); }

.community-link {
  align-self: flex-start;
  padding: 0;
  font-size: 11.5px;
  color: var(--accent);
  background: none;
  border: none;
  cursor: pointer;
}
.community-link:hover { text-decoration: underline; }

.community-tag-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.tag-filter-btn {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-secondary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 2px 7px;
  cursor: pointer;
  transition: color 0.12s, border-color 0.12s, background 0.12s;
}
.tag-filter-btn:hover { color: var(--text-primary); border-color: var(--accent); }
.tag-filter-btn.active {
  color: #fff;
  background: var(--accent);
  border-color: var(--accent);
}

.community-open-error {
  margin: 10px 22px 0;
  padding: 8px 12px;
  background: rgba(239, 68, 68, 0.12);
  border: 1px solid rgba(239, 68, 68, 0.35);
  border-radius: 6px;
  color: #fca5a5;
  font-size: 12px;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  flex-shrink: 0;
}
.community-open-error-msg { line-height: 1.4; word-break: break-word; }
.community-open-error-dismiss {
  background: none;
  border: none;
  color: inherit;
  font-size: 15px;
  line-height: 1;
  cursor: pointer;
  padding: 0 2px;
  opacity: 0.8;
}
.community-open-error-dismiss:hover { opacity: 1; }

.community-grid { padding-top: 12px; }

.web-data-notice {
  margin-top: 2px;
  font-size: 11px;
  color: #f59e0b;
  line-height: 1.4;
}

.retry-btn {
  padding: 6px 14px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-primary);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 6px;
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s;
}
.retry-btn:hover { background: var(--surface-3); border-color: var(--accent); }

/* Footer */
.modal-footer {
  border-top: 1px solid var(--border); padding: 14px 22px;
  display: flex; align-items: center; justify-content: space-between;
  flex-shrink: 0; gap: 16px;
}
.footer-note { font-size: 11.5px; color: var(--text-muted); line-height: 1.5; flex: 1; }
.skip-btn {
  flex-shrink: 0; padding: 6px 14px; font-size: 12px;
  color: var(--text-secondary); background: var(--surface-2);
  border: 1px solid var(--border); border-radius: 6px;
  transition: color 0.15s, background 0.15s; white-space: nowrap;
}
.skip-btn:hover { color: var(--text-primary); background: var(--surface-3); }
</style>
