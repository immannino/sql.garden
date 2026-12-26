<script setup lang="ts">
import AppSelect from './AppSelect.vue'
import { ref, watch, onMounted, onUnmounted } from 'vue'
import { useTheme, type Theme } from '../composables/useTheme'
import { usePrefs } from '../composables/usePrefs'
import { IS_DESKTOP } from '../lib/env'
import { useSchemaStore } from '../stores/schema'
import { webTables } from '../composables/useWebTables'
import { IS_MAC } from '../lib/menus'
import { useUpdater } from '../composables/useUpdater'
import type * as main from '../../bindings/sql.garden/models'

const props = defineProps<{ initialTab?: 'appearance' | 'mcp' | 'updates' | 's3' | 'environments' | 'changelog' | 'beta' }>()
const emit = defineEmits<{ close: []; 'environments-changed': [] }>()

const { theme, setTheme } = useTheme()

// ── Web: kept table data ──────────────────────────────────────────────────────
const schemaStore = useSchemaStore()
const tablesCleared = ref(false)
async function clearTables() {
  const names = schemaStore.canvases.flatMap((c) => c.nodes)
    .filter((n) => n.kind === 'table' || n.kind === 'data').map((n) => n.name)
  await webTables.clear(names).catch(console.warn)
  tablesCleared.value = true
}
const { showGrid, exploreBeta } = usePrefs()

type Tab = 'appearance' | 'mcp' | 'updates' | 's3' | 'environments' | 'changelog' | 'beta'
const activeTab = ref<Tab>(props.initialTab ?? 'appearance')

// ── MCP ───────────────────────────────────────────────────────────────────────
const mcpPort = 37421
const copiedKey = ref<string | null>(null)
const mcpConfigStatus = ref<main.MCPConfigStatus | null>(null)
const mcpWriting = ref(false)
const mcpWriteResult = ref<'ok' | 'err' | null>(null)

const jsonSnippet = `{
  "mcpServers": {
    "sql-garden": {
      "url": "http://127.0.0.1:${mcpPort}/mcp"
    }
  }
}`

const CLIENTS = [
  {
    id: 'claude-code',
    label: 'Claude Code',
    hint: 'Run in your terminal:',
    snippet: `mcp add --transport http sql-garden http://127.0.0.1:${mcpPort}/mcp`,
    mono: true,
  },
  {
    id: 'claude-desktop',
    label: 'Claude Desktop',
    hint: 'Add to claude_desktop_config.json → mcpServers:',
    snippet: jsonSnippet,
    mono: false,
  },
  {
    id: 'cursor',
    label: 'Cursor',
    hint: 'Add to ~/.cursor/mcp.json → mcpServers:',
    snippet: jsonSnippet,
    mono: false,
  },
  {
    id: 'windsurf',
    label: 'Windsurf',
    hint: 'Add to ~/.codeium/windsurf/mcp_config.json → mcpServers:',
    snippet: jsonSnippet,
    mono: false,
  },
]

function copySnippet(id: string, text: string) {
  navigator.clipboard.writeText(text)
  copiedKey.value = id
  setTimeout(() => { if (copiedKey.value === id) copiedKey.value = null }, 2000)
}

async function loadMCPStatus() {
  if (!IS_DESKTOP) return
  const { GetMCPConfigStatus } = await import('../../bindings/sql.garden/app')
  mcpConfigStatus.value = await GetMCPConfigStatus()
}

async function autoConfigureClaude() {
  if (mcpWriting.value) return
  mcpWriting.value = true; mcpWriteResult.value = null
  try {
    const { WriteMCPToClaudeDesktop } = await import('../../bindings/sql.garden/app')
    await WriteMCPToClaudeDesktop()
    mcpWriteResult.value = 'ok'
    await loadMCPStatus()
  } catch {
    mcpWriteResult.value = 'err'
  } finally {
    mcpWriting.value = false
  }
}

// ── Updates ───────────────────────────────────────────────────────────────────
const updater = useUpdater()
const { info: updateInfo, checking: checkingUpdate, checkFailed: updateError } = updater

async function checkForUpdates() {
  if (!IS_DESKTOP) return
  await updater.check()
}

// ── S3 Credentials ────────────────────────────────────────────────────────────
const s3Creds = ref({ key: '', secret: '', region: 'us-east-1', endpoint: '' })
const s3Saving = ref(false)
const s3SaveResult = ref<'ok' | 'err' | null>(null)

async function loadS3Creds() {
  if (!IS_DESKTOP) return
  const { GetS3Credentials } = await import('../../bindings/sql.garden/app')
  const c = await GetS3Credentials()
  s3Creds.value = { key: c.key ?? '', secret: c.secret ?? '', region: c.region || 'us-east-1', endpoint: c.endpoint ?? '' }
}

async function saveS3Creds() {
  if (s3Saving.value) return
  s3Saving.value = true; s3SaveResult.value = null
  try {
    const { SaveS3Credentials } = await import('../../bindings/sql.garden/app')
    await SaveS3Credentials(s3Creds.value)
    s3SaveResult.value = 'ok'
  } catch {
    s3SaveResult.value = 'err'
  } finally {
    s3Saving.value = false
    setTimeout(() => { s3SaveResult.value = null }, 3000)
  }
}

// ── Changelog ─────────────────────────────────────────────────────────────────
interface ReleaseEntry {
  tag_name: string
  name: string
  body: string
  published_at: string
  html_url: string
}

const releases = ref<ReleaseEntry[]>([])
const changelogLoading = ref(false)
const changelogError = ref(false)

function retryChangelog() {
  releases.value = []
  changelogError.value = false
  loadChangelog()
}

async function loadChangelog() {
  if (changelogLoading.value || releases.value.length > 0) return
  changelogLoading.value = true
  changelogError.value = false
  try {
    const res = await fetch('https://api.github.com/repos/immannino/sql.garden/releases?per_page=10', {
      headers: { 'Accept': 'application/vnd.github+json', 'X-GitHub-Api-Version': '2022-11-28' }
    })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    releases.value = await res.json()
  } catch {
    changelogError.value = true
  } finally {
    changelogLoading.value = false
  }
}

function formatReleaseDate(iso: string): string {
  try {
    return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
  } catch {
    return iso
  }
}

// ── Environments ──────────────────────────────────────────────────────────────
// Named sets of variables; the active one fills in { env: NAME } references in
// a workspace's connections.yml. Secret values never come back to the window.

interface EnvVar { name: string; value: string; secret: boolean }
const envInfo = ref<{ names: string[]; active: string }>({ names: [], active: '' })
const envEditing = ref('')
const envVars = ref<EnvVar[]>([])
const envNewName = ref('')
const envError = ref('')
const varDraft = ref<EnvVar>({ name: '', value: '', secret: false })
const SECRET_WORDS = ['PASS', 'PWD', 'SECRET', 'TOKEN', 'KEY', 'CREDENTIAL', 'DSN', 'PRIVATE']
const looksSecret = (n: string) => SECRET_WORDS.some((w) => n.toUpperCase().includes(w))
watch(() => varDraft.value.name, (n, old) => {
  if (looksSecret(n) && !looksSecret(old ?? '')) varDraft.value.secret = true
})

async function envCall(f: () => Promise<unknown>) {
  envError.value = ''
  try {
    await f()
    emit('environments-changed')
  } catch (e) {
    envError.value = e instanceof Error ? e.message : String(e)
  }
}

async function loadEnvironments() {
  const { ListEnvironments } = await import('../../bindings/sql.garden/app')
  const info = await ListEnvironments()
  envInfo.value = { names: info.names ?? [], active: info.active }
  if (!envInfo.value.names.includes(envEditing.value)) {
    const next = envInfo.value.active || envInfo.value.names[0] || ''
    if (next !== envEditing.value) { envEditing.value = next; return } // the watch loads it
  }
  await loadEnvVars()
}

async function loadEnvVars() {
  if (!envEditing.value) { envVars.value = []; return }
  const { EnvironmentVariables } = await import('../../bindings/sql.garden/app')
  envVars.value = ((await EnvironmentVariables(envEditing.value)) ?? []).map((v) => ({ name: v.name, value: v.value, secret: v.secret }))
}

async function setActiveEnv(name: string) {
  const { SetActiveEnvironment } = await import('../../bindings/sql.garden/app')
  await envCall(() => SetActiveEnvironment(name))
  await loadEnvironments()
}

async function createEnv() {
  const name = envNewName.value.trim()
  if (!name) return
  const { CreateEnvironment } = await import('../../bindings/sql.garden/app')
  await envCall(() => CreateEnvironment(name))
  if (!envError.value) {
    envNewName.value = ''
    envEditing.value = name
    await loadEnvironments()
  }
}

async function deleteEnv() {
  const name = envEditing.value
  if (!name || !window.confirm(`Delete ${name} and its variables? Its secrets are removed from your credential store.`)) return
  const { DeleteEnvironment } = await import('../../bindings/sql.garden/app')
  await envCall(() => DeleteEnvironment(name))
  envEditing.value = ''
  await loadEnvironments()
}

async function saveVar(v: EnvVar) {
  const { SetEnvironmentVariable } = await import('../../bindings/sql.garden/app')
  await envCall(() => SetEnvironmentVariable(envEditing.value, { name: v.name, value: v.value, secret: v.secret }))
  await loadEnvVars()
}

async function addVar() {
  const v = { ...varDraft.value, name: varDraft.value.name.trim() }
  if (!v.name) return
  await saveVar(v)
  if (!envError.value) varDraft.value = { name: '', value: '', secret: false }
}

async function removeVar(name: string) {
  const { UnsetEnvironmentVariable } = await import('../../bindings/sql.garden/app')
  await envCall(() => UnsetEnvironmentVariable(envEditing.value, name))
  await loadEnvVars()
}

watch(envEditing, () => { loadEnvVars() })

function loadTab(tab: Tab) {
  if (tab === 'environments' && IS_DESKTOP) loadEnvironments()
  if (tab === 'updates' && !updateInfo.value && !checkingUpdate.value) checkForUpdates()
  if (tab === 'mcp' && !mcpConfigStatus.value) loadMCPStatus()
  if (tab === 's3' && !s3Creds.value.key && !s3Creds.value.secret) loadS3Creds()
  if (tab === 'changelog') loadChangelog()
}
watch(activeTab, loadTab)

// ── Lifecycle ─────────────────────────────────────────────────────────────────
onMounted(() => {
  window.addEventListener('keydown', onKey)
  loadTab(activeTab.value) // it may open on any tab
})
onUnmounted(() => window.removeEventListener('keydown', onKey))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}

function onBackdrop(e: MouseEvent) {
  if ((e.target as HTMLElement).classList.contains('modal-backdrop')) emit('close')
}
</script>

<template>
  <div class="modal-backdrop" @mousedown="onBackdrop">
    <div class="modal" role="dialog" aria-label="Settings">
      <!-- Header -->
      <div class="modal-header">
        <h2 class="modal-title">Settings</h2>
        <button class="close-btn" title="Close" @click="emit('close')">
          <svg viewBox="0 0 16 16" fill="none">
            <line x1="3" y1="3" x2="13" y2="13" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>
            <line x1="13" y1="3" x2="3" y2="13" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>
          </svg>
        </button>
      </div>

      <div class="modal-body">
        <!-- Sidebar tabs -->
        <nav class="settings-nav">
          <button :class="['nav-item', { active: activeTab === 'appearance' }]" @click="activeTab = 'appearance'">
            <svg viewBox="0 0 16 16" fill="none">
              <circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.3"/>
              <path d="M8 1.5v13M1.5 8h13" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" opacity=".4"/>
              <circle cx="8" cy="8" r="2.5" fill="currentColor" opacity=".7"/>
            </svg>
            Appearance
          </button>
          <button v-if="IS_DESKTOP" :class="['nav-item', { active: activeTab === 'mcp' }]" @click="activeTab = 'mcp'">
            <svg viewBox="0 0 16 16" fill="none">
              <rect x="1" y="4" width="14" height="8" rx="1.5" stroke="currentColor" stroke-width="1.3"/>
              <path d="M4 8h2M7 8h5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
              <circle cx="4" cy="2.5" r="1" fill="currentColor" opacity=".5"/>
              <circle cx="8" cy="2.5" r="1" fill="currentColor" opacity=".5"/>
              <circle cx="12" cy="2.5" r="1" fill="currentColor" opacity=".5"/>
            </svg>
            MCP
          </button>
          <button v-if="IS_DESKTOP" :class="['nav-item', { active: activeTab === 's3' }]" @click="activeTab = 's3'">
            <svg viewBox="0 0 16 16" fill="none">
              <ellipse cx="8" cy="4.5" rx="5.5" ry="2" stroke="currentColor" stroke-width="1.3"/>
              <path d="M2.5 4.5v7c0 1.1 2.46 2 5.5 2s5.5-.9 5.5-2v-7" stroke="currentColor" stroke-width="1.3"/>
              <path d="M2.5 8c0 1.1 2.46 2 5.5 2s5.5-.9 5.5-2" stroke="currentColor" stroke-width="1.3" opacity="0.5"/>
            </svg>
            S3 Storage
          </button>
          <button v-if="IS_DESKTOP" :class="['nav-item', { active: activeTab === 'environments' }]" @click="activeTab = 'environments'">
            <svg viewBox="0 0 16 16" fill="none">
              <rect x="2" y="3" width="12" height="10" rx="1.5" stroke="currentColor" stroke-width="1.3"/>
              <path d="M5 7h6M5 10h4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            </svg>
            Environments
          </button>
          <button v-if="IS_DESKTOP" :class="['nav-item', { active: activeTab === 'updates' }]" @click="activeTab = 'updates'">
            <span class="nav-icon-wrap">
              <svg viewBox="0 0 16 16" fill="none">
                <circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.3"/>
                <line x1="8" y1="5" x2="8" y2="8.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>
                <circle cx="8" cy="11" r=".8" fill="currentColor"/>
              </svg>
              <span v-if="updateInfo?.hasUpdate" class="update-dot" />
            </span>
            Updates
          </button>
          <button :class="['nav-item', { active: activeTab === 'beta' }]" @click="activeTab = 'beta'">
            <svg viewBox="0 0 16 16" fill="none">
              <path d="M6 1.8h4M6.8 1.8v4.1L3.2 12.4a1.2 1.2 0 0 0 1.05 1.8h7.5a1.2 1.2 0 0 0 1.05-1.8L9.2 5.9V1.8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
              <path d="M5.2 10h5.6" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" opacity=".5"/>
            </svg>
            Beta
          </button>
          <button :class="['nav-item', { active: activeTab === 'changelog' }]" @click="activeTab = 'changelog'">
            <svg viewBox="0 0 16 16" fill="none">
              <path d="M2 3h12M2 6h9M2 9h11M2 12h7" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
            </svg>
            What's New
          </button>
        </nav>

        <!-- Panes -->
        <div class="settings-pane">

          <!-- Appearance -->
          <template v-if="activeTab === 'beta'">
            <h3 class="pane-title">Beta</h3>
            <p class="pane-desc">Features still being built. They can change or go away.</p>
            <label class="beta-option">
              <input v-model="exploreBeta" type="checkbox" />
              <span>
                <strong>Explore tab</strong>
                <em>Queries, tables and charts in tiled panes, next to your canvas tabs. Its layout is saved on this computer, not in workspace files.</em>
              </span>
            </label>
          </template>

          <template v-if="activeTab === 'appearance'">
            <h3 class="pane-title">Appearance</h3>

            <div class="field-group">
              <label class="field-label">Theme</label>
              <div class="theme-toggle">
                <button
                  v-for="opt in ([['dark','Dark'],['system','System'],['light','Light']] as [Theme,string][])"
                  :key="opt[0]"
                  :class="['theme-btn', { active: theme === opt[0] }]"
                  @click="setTheme(opt[0])"
                >
                  <svg v-if="opt[0] === 'dark'" viewBox="0 0 16 16" fill="none">
                    <path d="M13.5 10.5A6 6 0 0 1 5.5 2.5a6 6 0 1 0 8 8z" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"/>
                  </svg>
                  <svg v-else-if="opt[0] === 'system'" viewBox="0 0 16 16" fill="none">
                    <rect x="1" y="2" width="14" height="10" rx="1.5" stroke="currentColor" stroke-width="1.3"/>
                    <path d="M5 14h6M8 12v2" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                  </svg>
                  <svg v-else viewBox="0 0 16 16" fill="none">
                    <circle cx="8" cy="8" r="3.5" stroke="currentColor" stroke-width="1.3"/>
                    <path d="M8 1v2M8 13v2M1 8h2M13 8h2M3.1 3.1l1.4 1.4M11.5 11.5l1.4 1.4M3.1 12.9l1.4-1.4M11.5 4.5l1.4-1.4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/>
                  </svg>
                  {{ opt[1] }}
                </button>
              </div>
            </div>

            <div v-if="!IS_DESKTOP" class="field-group">
              <label class="field-label">Table data</label>
              <p class="field-hint">Tables on your canvases are kept in this browser, so they're still here after a reload.</p>
              <button class="clear-data-btn" :disabled="tablesCleared" @click="clearTables">
                {{ tablesCleared ? 'Cleared' : 'Clear saved table data' }}
              </button>
            </div>

            <div class="field-group">
              <label class="field-label">Canvas grid</label>
              <label class="toggle-row">
                <input type="checkbox" v-model="showGrid" class="toggle-check" />
                <span class="toggle-track"><span class="toggle-thumb" /></span>
                <span class="toggle-desc">Show dot grid overlay</span>
              </label>
            </div>
          </template>

          <!-- MCP (desktop only) -->
          <template v-if="IS_DESKTOP && activeTab === 'mcp'">
            <h3 class="pane-title">MCP Server</h3>
            <p class="pane-desc">sql.garden runs a local MCP server so AI assistants can query your data, add nodes, and build dashboards autonomously.</p>

            <div class="field-group">
              <label class="field-label">Status</label>
              <span class="status-badge running">● Running on port {{ mcpPort }}</span>
            </div>

            <!-- Per-client setup -->
            <div v-for="client in CLIENTS" :key="client.id" class="field-group">
              <label class="field-label">{{ client.label }}</label>
              <span class="field-hint" style="margin-top: -2px;">{{ client.hint }}</span>
              <div :class="['code-block', { 'code-block--multi': !client.mono }]">
                <code v-if="client.mono">{{ client.snippet }}</code>
                <pre v-else>{{ client.snippet }}</pre>
                <button class="copy-btn" @click="copySnippet(client.id, client.snippet)">
                  {{ copiedKey === client.id ? '✓' : 'Copy' }}
                </button>
              </div>

              <!-- Auto-configure button for Claude Desktop -->
              <div v-if="client.id === 'claude-desktop'" class="auto-configure-row">
                <button
                  class="auto-btn"
                  :disabled="mcpWriting || mcpConfigStatus?.configured"
                  @click="autoConfigureClaude"
                >
                  <span v-if="mcpWriting" class="spinner" />
                  {{ mcpConfigStatus?.configured ? 'Already configured ✓' : 'Auto-configure Claude Desktop' }}
                </button>
                <span v-if="mcpConfigStatus?.path" class="config-path">{{ mcpConfigStatus.path }}</span>
                <span v-if="mcpWriteResult === 'ok'" class="write-result ok">Config updated successfully</span>
                <span v-if="mcpWriteResult === 'err'" class="write-result err">Failed to write config</span>
              </div>
            </div>
          </template>

          <!-- Updates (desktop only) -->
          <template v-if="IS_DESKTOP && activeTab === 'updates'">
            <h3 class="pane-title">Updates</h3>

            <!-- Loading -->
            <div v-if="checkingUpdate" class="update-checking">
              <span class="spinner" />
              Checking for updates…
            </div>

            <!-- Error -->
            <div v-else-if="updateError" class="update-row">
              <span class="update-badge error">Could not check — no internet?</span>
              <button class="retry-btn" @click="checkForUpdates">Retry</button>
            </div>

            <!-- Result -->
            <template v-else-if="updateInfo">
              <div class="field-group">
                <label class="field-label">Installed</label>
                <span class="version-badge">{{ updateInfo.currentVersion }}</span>
              </div>

              <div class="field-group">
                <label class="field-label">Latest</label>
                <div class="update-row">
                  <span class="version-badge">{{ updateInfo.latestVersion || '—' }}</span>
                  <span v-if="updateInfo.hasUpdate" class="update-badge new">Update available</span>
                  <span v-else class="update-badge ok">Up to date</span>
                </div>
              </div>

              <template v-if="updateInfo.hasUpdate && updateInfo.canInstall">
                <button class="update-cta" :disabled="updater.installing.value" @click="updater.install()">
                  {{ updater.installing.value ? updater.status.value : `Install ${updateInfo.latestVersion} and Restart` }}
                </button>
                <progress v-if="updater.installing.value" class="update-progress" max="100" :value="updater.progress.value ?? undefined" aria-label="Update progress" />
                <p v-if="updater.installError.value" class="pane-desc update-error">Couldn't update: {{ updater.installError.value }}</p>
                <a class="ext-link" :href="updateInfo.releaseURL" target="_blank">
                  What's in {{ updateInfo.latestVersion }}
                  <svg viewBox="0 0 12 12" fill="none">
                    <path d="M2 10L10 2M5 2h5v5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
                  </svg>
                </a>
              </template>

              <a v-else-if="updateInfo.hasUpdate && updateInfo.releaseURL" class="update-cta" :href="updateInfo.releaseURL" target="_blank">
                Download {{ updateInfo.latestVersion }}
                <svg viewBox="0 0 12 12" fill="none">
                  <path d="M2 10L10 2M5 2h5v5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
                </svg>
              </a>

              <a v-else class="ext-link" href="https://github.com/immannino/sql.garden/releases" target="_blank">
                View all releases
                <svg viewBox="0 0 12 12" fill="none">
                  <path d="M2 10L10 2M5 2h5v5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>
                </svg>
              </a>
            </template>

            <p v-if="updateInfo?.hasUpdate && !updateInfo.canInstall && updateInfo.installNote" class="pane-desc update-note">
              This copy can't update itself: {{ updateInfo.installNote }}. Download the new version and replace the app.
            </p>
            <p v-else class="pane-desc update-note">
              Updates are checked against the release's checksums{{ IS_MAC ? ' and its Apple code signature' : '' }} before they're installed. Your canvases are saved first.
            </p>
          </template>

          <!-- S3 Credentials -->
          <template v-else-if="activeTab === 's3'">
            <h3 class="pane-title">S3 / Object Storage</h3>
            <p class="pane-desc">Configure credentials for importing files from <code>s3://</code> URLs. Works with AWS S3, Cloudflare R2, MinIO, and any S3-compatible store.</p>

            <div class="field-group">
              <label class="field-label">Access Key ID</label>
              <input v-model="s3Creds.key" class="settings-input" type="text" placeholder="AKIAIOSFODNN7EXAMPLE" autocomplete="off" spellcheck="false" />
            </div>

            <div class="field-group">
              <label class="field-label">Secret Access Key</label>
              <input v-model="s3Creds.secret" class="settings-input" type="password" placeholder="••••••••••••••••••••••••••••••••••••••••" autocomplete="off" />
            </div>

            <div class="field-group">
              <label class="field-label">Region</label>
              <input v-model="s3Creds.region" class="settings-input" type="text" placeholder="us-east-1" />
            </div>

            <div class="field-group">
              <label class="field-label">Endpoint URL <span class="field-optional">(optional — leave blank for AWS)</span></label>
              <input v-model="s3Creds.endpoint" class="settings-input" type="text" placeholder="https://your-account.r2.cloudflarestorage.com" />
            </div>

            <div class="field-group field-row">
              <button class="save-btn" :disabled="s3Saving" @click="saveS3Creds">
                {{ s3Saving ? 'Saving…' : 'Save Credentials' }}
              </button>
              <span v-if="s3SaveResult === 'ok'" class="save-ok">Saved</span>
              <span v-else-if="s3SaveResult === 'err'" class="save-err">Failed to save</span>
            </div>

            <p class="pane-tip">Once configured, paste any <code>s3://bucket/path/file.parquet</code> URL into the import modal's URL tab.</p>
          </template>

          <!-- Environments -->
          <template v-if="IS_DESKTOP && activeTab === 'environments'">
            <h3 class="pane-title">Environments</h3>
            <p class="pane-desc">Named sets of variables, such as <code>dev</code> and <code>prod</code>. A workspace's <code>connections.yml</code> refers to values like hosts and passwords as <code>{ env: NAME }</code>; the active environment fills them in, so the same workspace connects to dev or prod. Secret values are kept in your credential store and never shown.</p>

            <div class="field-group">
              <label class="field-label">Active environment</label>
              <AppSelect class="settings-input" :value="envInfo.active" @change="setActiveEnv(($event.target as HTMLSelectElement).value)">
                <option value="">None</option>
                <option v-for="n in envInfo.names" :key="n" :value="n">{{ n }}</option>
              </AppSelect>
            </div>

            <div class="field-group">
              <label class="field-label">Edit</label>
              <div class="env-edit-row">
                <AppSelect v-model="envEditing" class="settings-input" :disabled="!envInfo.names.length">
                  <option v-if="!envInfo.names.length" value="">No environments yet</option>
                  <option v-for="n in envInfo.names" :key="n" :value="n">{{ n }}</option>
                </AppSelect>
                <button v-if="envEditing" class="env-btn env-btn-danger" @click="deleteEnv">Delete</button>
              </div>
              <div class="env-edit-row">
                <input v-model="envNewName" class="settings-input" placeholder="New environment, e.g. staging" spellcheck="false" @keydown.enter="createEnv" />
                <button class="env-btn" :disabled="!envNewName.trim()" @click="createEnv">Add</button>
              </div>
            </div>

            <div v-if="envEditing" class="field-group">
              <label class="field-label">Variables in {{ envEditing }}</label>
              <div v-for="v in envVars" :key="v.name" class="env-var-row">
                <code class="env-var-name" :title="v.name">{{ v.name }}</code>
                <input
                  v-model="v.value"
                  class="settings-input env-var-value"
                  :type="v.secret ? 'password' : 'text'"
                  :placeholder="v.secret ? 'secret (unchanged)' : ''"
                  autocomplete="off" spellcheck="false"
                  @keydown.enter="saveVar(v)" @blur="!v.secret || v.value ? saveVar(v) : undefined"
                />
                <label class="env-secret" title="Keep the value in the credential store and never show it">
                  <input type="checkbox" :checked="v.secret" @change="v.secret = ($event.target as HTMLInputElement).checked; saveVar(v)" /> secret
                </label>
                <button class="env-btn" title="Remove" @click="removeVar(v.name)">✕</button>
              </div>
              <div class="env-var-row">
                <input v-model="varDraft.name" class="settings-input env-var-name-input" placeholder="NAME" spellcheck="false" autocomplete="off" />
                <input v-model="varDraft.value" class="settings-input env-var-value" :type="varDraft.secret ? 'password' : 'text'" placeholder="value" autocomplete="off" spellcheck="false" @keydown.enter="addVar" />
                <label class="env-secret"><input v-model="varDraft.secret" type="checkbox" /> secret</label>
                <button class="env-btn" :disabled="!varDraft.name.trim()" @click="addVar">Add</button>
              </div>
            </div>

            <p v-if="envError" class="save-err env-error">{{ envError }}</p>
            <p class="pane-tip">From a terminal: <code>sqlgarden env set prod WAREHOUSE_PASSWORD --from-env PGPASSWORD</code>, <code>sqlgarden env use prod</code>.</p>
          </template>

          <!-- Changelog / What's New -->
          <template v-if="activeTab === 'changelog'">
            <h3 class="pane-title">What's New</h3>

            <div v-if="changelogLoading" class="update-checking">
              <span class="spinner" />
              Loading releases…
            </div>

            <div v-else-if="changelogError" class="update-row">
              <span class="update-badge error">Could not load — no internet?</span>
              <button class="retry-btn" @click="retryChangelog">Retry</button>
            </div>

            <div v-else-if="releases.length === 0" class="update-checking">
              No releases found.
            </div>

            <div v-else class="changelog-list">
              <div v-for="rel in releases" :key="rel.tag_name" class="changelog-entry">
                <div class="changelog-header">
                  <a class="changelog-tag" :href="rel.html_url" target="_blank">{{ rel.tag_name }}</a>
                  <span class="changelog-date">{{ formatReleaseDate(rel.published_at) }}</span>
                </div>
                <pre v-if="rel.body" class="changelog-body">{{ rel.body.trim() }}</pre>
                <p v-else class="changelog-empty">No release notes.</p>
              </div>
            </div>
          </template>

        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.clear-data-btn { align-self: flex-start; padding: 6px 12px; border-radius: 6px; border: 1px solid var(--border); background: transparent; color: inherit; cursor: pointer; font-size: 12px; }
.clear-data-btn:disabled { opacity: 0.6; cursor: default; }
.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.modal {
  width: 580px;
  max-height: 560px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.45);
}

.modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px 14px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.modal-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
}

.close-btn {
  width: 24px;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  background: transparent;
  border: none;
  border-radius: 4px;
  transition: color 0.15s, background 0.15s;
}
.close-btn:hover { color: var(--text-primary); background: var(--surface-2); }
.close-btn svg { width: 14px; height: 14px; }

.modal-body {
  display: flex;
  flex: 1;
  overflow: hidden;
}

/* Sidebar nav */
.settings-nav {
  width: 140px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 12px 8px;
  border-right: 1px solid var(--border);
  background: var(--surface-0);
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  font-size: 12.5px;
  color: var(--text-secondary);
  background: transparent;
  border: none;
  border-radius: 6px;
  text-align: left;
  transition: color 0.15s, background 0.15s;
}
.nav-item svg { width: 14px; height: 14px; }
.nav-icon-wrap { position: relative; display: flex; flex-shrink: 0; }
.update-dot {
  position: absolute;
  top: -2px;
  right: -3px;
  width: 6px;
  height: 6px;
  background: #f0a800;
  border-radius: 50%;
  border: 1.5px solid var(--surface-0);
}
.nav-item:hover { color: var(--text-primary); background: var(--surface-2); }
.nav-item.active { color: var(--accent); background: rgba(88, 166, 255, 0.1); font-weight: 500; }
[data-theme="light"] .nav-item.active { background: rgba(9, 105, 218, 0.08); }

/* Settings pane */
.settings-pane {
  flex: 1;
  padding: 20px 24px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.pane-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  margin-bottom: -4px;
}

.pane-desc {
  font-size: 12px;
  color: var(--text-muted);
  line-height: 1.6;
  margin-top: -8px;
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.toggle-row {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
}
.toggle-check { display: none; }
.toggle-track {
  position: relative;
  width: 32px;
  height: 18px;
  border-radius: 7px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  flex-shrink: 0;
  transition: background 0.15s;
}
.toggle-check:checked + .toggle-track { background: var(--accent); border-color: var(--accent); }
.toggle-thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 12px;
  height: 12px;
  border-radius: 50%;
  background: var(--text-muted);
  transition: transform 0.15s, background 0.15s;
}
.toggle-check:checked + .toggle-track .toggle-thumb {
  transform: translateX(14px);
  background: #fff;
}
.toggle-desc { font-size: 12px; color: var(--text-secondary); }

.field-input, .field-select {
  padding: 7px 10px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  outline: none;
  transition: border-color 0.15s;
  width: 100%;
}
.field-input:focus, .field-select:focus { border-color: var(--accent); }

.field-hint {
  font-size: 11px;
  color: var(--text-muted);
}
.field-hint code {
  font-family: var(--font-mono);
  background: var(--surface-2);
  padding: 1px 4px;
  border-radius: 3px;
}

/* Theme toggle */
.theme-toggle {
  display: flex;
  gap: 6px;
}

.theme-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 14px;
  font-size: 12.5px;
  color: var(--text-secondary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  transition: color 0.15s, border-color 0.15s, background 0.15s;
  flex: 1;
  justify-content: center;
}
.theme-btn svg { width: 13px; height: 13px; }
.theme-btn:hover { color: var(--text-primary); border-color: var(--text-muted); }
.theme-btn.active {
  color: var(--accent);
  border-color: var(--accent);
  background: rgba(88, 166, 255, 0.08);
  font-weight: 500;
}
[data-theme="light"] .theme-btn.active { background: rgba(9, 105, 218, 0.06); }

/* Code blocks */
.code-block {
  display: flex;
  align-items: center;
  gap: 8px;
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 8px 12px;
}
.code-block code {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--text-primary);
  flex: 1;
  word-break: break-all;
}
.code-block--multi {
  align-items: flex-start;
}
.code-block--multi pre {
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--text-primary);
  flex: 1;
  white-space: pre;
}

.copy-btn {
  padding: 3px 10px;
  font-size: 11px;
  color: var(--text-secondary);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 4px;
  flex-shrink: 0;
  transition: color 0.15s, background 0.15s;
}
.copy-btn:hover { color: var(--text-primary); background: var(--surface-3); }

/* Status badges */
.status-badge {
  font-size: 12px;
  font-weight: 500;
}
.status-badge.running { color: var(--success); }

/* Version badge */
.version-badge {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text-secondary);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 4px;
  padding: 3px 8px;
  width: fit-content;
}

/* External link */
.ext-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  color: var(--accent);
  text-decoration: none;
}
.ext-link:hover { text-decoration: underline; }
.ext-link svg { width: 11px; height: 11px; }

.update-note { margin-top: -8px; }

/* Update check UI */
.update-checking {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--text-muted);
}

.spinner {
  display: inline-block;
  width: 12px;
  height: 12px;
  border: 1.5px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  flex-shrink: 0;
}

@keyframes spin { to { transform: rotate(360deg); } }

.update-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.update-badge {
  font-size: 11px;
  font-weight: 500;
  padding: 2px 8px;
  border-radius: 20px;
}
.update-badge.ok {
  color: var(--success);
  background: rgba(63, 185, 80, 0.1);
  border: 1px solid rgba(63, 185, 80, 0.25);
}
.update-badge.new {
  color: #f0a800;
  background: rgba(240, 168, 0, 0.1);
  border: 1px solid rgba(240, 168, 0, 0.25);
}
.update-badge.error {
  color: var(--danger, #f85149);
  background: rgba(248, 81, 73, 0.08);
  border: 1px solid rgba(248, 81, 73, 0.2);
}

.retry-btn {
  font-size: 11.5px;
  color: var(--accent);
  background: transparent;
  border: none;
  padding: 0;
  text-decoration: underline;
}
.retry-btn:hover { opacity: 0.8; }

.update-cta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 8px 16px;
  font-size: 12.5px;
  font-weight: 500;
  color: #fff;
  background: var(--accent);
  border-radius: 6px;
  text-decoration: none;
  width: fit-content;
  transition: opacity 0.15s;
}
.update-cta:hover { opacity: 0.88; }
button.update-cta { border: none; cursor: pointer; font-family: inherit; }
button.update-cta:disabled { opacity: 0.6; cursor: default; }
.update-error { color: var(--error, #e5534b); }
.beta-option { display: flex; gap: 10px; align-items: flex-start; cursor: pointer; font-size: 13px; }
.beta-option span { display: flex; flex-direction: column; gap: 3px; }
.beta-option em { font-style: normal; font-size: 12px; color: var(--text-secondary); }
.update-progress { width: 100%; height: 6px; }
.update-cta svg { width: 11px; height: 11px; }

/* Auto-configure Claude Desktop */
.auto-configure-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.auto-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  background: rgba(88, 166, 255, 0.08);
  border: 1px solid rgba(88, 166, 255, 0.3);
  border-radius: 6px;
  width: fit-content;
  transition: background 0.15s, opacity 0.15s;
}
.auto-btn:hover:not(:disabled) { background: rgba(88, 166, 255, 0.15); }
.auto-btn:disabled { opacity: 0.6; }
[data-theme="light"] .auto-btn { background: rgba(9, 105, 218, 0.06); border-color: rgba(9, 105, 218, 0.25); }

.config-path {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-muted);
  word-break: break-all;
}

.write-result {
  font-size: 11.5px;
  font-weight: 500;
}
.write-result.ok { color: var(--success); }
.write-result.err { color: var(--danger, #f85149); }

/* S3 credentials pane */
.settings-input {
  padding: 7px 10px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  outline: none;
  transition: border-color 0.15s;
  width: 100%;
}
.settings-input:focus { border-color: var(--accent); }

.field-optional {
  font-size: 10px;
  color: var(--text-muted);
  font-weight: 400;
}

.field-row {
  flex-direction: row;
  align-items: center;
}

.save-btn {
  padding: 6px 14px;
  font-size: 12px;
  font-weight: 500;
  color: #fff;
  background: var(--accent);
  border: none;
  border-radius: 6px;
  transition: opacity 0.15s;
}
.save-btn:hover:not(:disabled) { opacity: 0.88; }
.save-btn:disabled { opacity: 0.55; }

.save-ok {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--success);
}
.save-err {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--danger, #f85149);
}

.env-edit-row, .env-var-row { display: flex; gap: 6px; align-items: center; margin-bottom: 6px; }
.env-var-name {
  width: 38%; flex-shrink: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  font-family: var(--font-mono); font-size: 12px; color: var(--text-primary);
}
.env-var-name-input { width: 38%; flex-shrink: 0; font-family: var(--font-mono); }
.env-var-value { flex: 1; min-width: 0; }
.env-secret { display: flex; align-items: center; gap: 3px; font-size: 11px; color: var(--text-muted); flex-shrink: 0; }
.env-btn {
  flex-shrink: 0; padding: 5px 10px; border-radius: 5px; font-size: 12px;
  background: var(--surface-2); border: 1px solid var(--border); color: var(--text-secondary); cursor: pointer;
}
.env-btn:hover:not(:disabled) { color: var(--accent); border-color: var(--accent); }
.env-btn:disabled { opacity: 0.5; cursor: default; }
.env-btn-danger:hover:not(:disabled) { color: #f87171; border-color: rgba(248,113,113,0.5); }
.env-error { margin-top: 4px; }
.pane-tip {
  margin-top: 4px;
  font-size: 11px;
  color: var(--text-muted);
  font-style: italic;
}
.pane-tip code { font-family: var(--font-mono); font-style: normal; }

/* Changelog */
.changelog-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
  overflow-y: auto;
  max-height: 380px;
  padding-right: 4px;
}

.changelog-entry {
  border: 1px solid var(--border);
  border-radius: 6px;
  overflow: hidden;
}

.changelog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: var(--surface-2);
  border-bottom: 1px solid var(--border);
}

.changelog-tag {
  font-size: 12px;
  font-weight: 600;
  color: var(--accent);
  text-decoration: none;
}
.changelog-tag:hover { text-decoration: underline; }

.changelog-date {
  font-size: 11px;
  color: var(--text-muted);
}

.changelog-body {
  margin: 0;
  padding: 10px 12px;
  font-family: var(--font-mono);
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
  background: transparent;
  max-height: 200px;
  overflow-y: auto;
}

.changelog-empty {
  margin: 0;
  padding: 10px 12px;
  font-size: 11px;
  color: var(--text-muted);
  font-style: italic;
}
</style>
