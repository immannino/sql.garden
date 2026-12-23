<script setup lang="ts">
// The chart preview window: the properties panel on the left edits a draft
// copy of the chart, drawn on the right by the real chart card. Apply saves
// the draft to the chart as one undo step; Cancel or Esc throws it away.
import { computed, onMounted, onUnmounted, reactive, ref, toRaw, watchEffect } from 'vue'
import ChartCard from './ChartCard.vue'
import ChartPropertiesPanel from './ChartPropertiesPanel.vue'
import { useSchemaStore, type ChartNode } from '../stores/schema'
import { useChartPanel } from '../composables/useChartPanel'
import { useChartResults } from '../composables/useChartResults'

const schemaStore = useSchemaStore()
const { previewChartId, closePreview, panelChartId, openPanel, closePanel } = useChartPanel()
const { chartResults, setChartResult, clearChartResult } = useChartResults()

// The settings the window edits: everything updateChartConfig takes.
const CONFIG_KEYS = [
  'sourceId', 'sql', 'chartType', 'xColumn', 'yColumn', 'colorColumn', 'labelColumn',
  'chartLabel', 'trueText', 'falseText', 'trueColor', 'falseColor',
  'conditions', 'mermaidCode', 'matrixColumns', 'tableColumnConfigs', 'connection',
] as const
type ConfigKey = typeof CONFIG_KEYS[number]
type Config = Partial<Pick<ChartNode, ConfigKey>>

function configOf(n: ChartNode): Config {
  const out: Record<string, unknown> = {}
  for (const k of CONFIG_KEYS) out[k] = n[k] === undefined ? undefined : JSON.parse(JSON.stringify(toRaw(n[k])))
  return out as Config
}

// The window is keyed by chart id (App.vue), so the id is fixed for its life.
const chartId = previewChartId.value!
const chart = computed(() => {
  const n = schemaStore.nodes.find((n) => n.id === chartId)
  return n?.kind === 'chart' ? n : null
})

const draftId = `${chartId}__preview`
const original = chart.value!
const startConfig = JSON.stringify(configOf(original))
const draft = reactive<ChartNode>({
  ...JSON.parse(JSON.stringify(toRaw(original))),
  id: draftId,
  x: 0,
  y: 0,
  viewMode: 'default',
})

// Start from the chart's current result, so the preview draws without rerunning.
const existing = chartResults[chartId]
if (existing) setChartResult(draftId, { ...existing })

// The sidebar would show stale values after Apply; hide it while the window is open.
const sidebarWasOpen = panelChartId.value === chartId
if (sidebarWasOpen) closePanel()

const dirty = computed(() => JSON.stringify(configOf(draft)) !== startConfig)
const confirmingDiscard = ref(false)

// ── Preview size: the chart's own size on the canvas, or the whole pane ──────
const sizeMode = ref<'card' | 'fill'>('fill')
const stage = ref<HTMLElement | null>(null)
const stageSize = ref({ w: 0, h: 0 })
let observer: ResizeObserver | null = null

const CARD_CHROME_H = 70 // header and footer around the chart area
watchEffect(() => {
  if (sizeMode.value === 'card' || !stageSize.value.w) {
    draft.w = original.w ?? 340
    draft.h = original.h ?? 180
  } else {
    draft.w = Math.max(280, stageSize.value.w - 48)
    draft.h = Math.max(140, stageSize.value.h - 48 - CARD_CHROME_H)
  }
})

const result = computed(() => (draft.sourceId ? null : chartResults[draftId]))

// ── Apply / Cancel ────────────────────────────────────────────────────────────
function finish() {
  clearChartResult(draftId)
  closePreview()
  if (sidebarWasOpen && chart.value) openPanel(chartId)
}

function apply() {
  if (!chart.value) { finish(); return }
  if (dirty.value) {
    schemaStore.snapshot()
    schemaStore.updateChartConfig(chartId, configOf(draft))
    // Keep the result of inline SQL run here, so the card needn't run it again.
    const r = chartResults[draftId]
    if (!draft.sourceId && r && !r.isRunning) setChartResult(chartId, { ...r })
  }
  finish()
}

function cancel() {
  if (dirty.value && !confirmingDiscard.value) { confirmingDiscard.value = true; return }
  finish()
}

function onKey(e: KeyboardEvent) {
  // An open dropdown takes Escape and Enter for itself.
  if ((e.target as HTMLElement)?.closest?.('.app-select-pop')) return
  if (e.key === 'Escape') {
    e.preventDefault(); e.stopPropagation()
    if (confirmingDiscard.value) confirmingDiscard.value = false
    else cancel()
  } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
    e.preventDefault(); e.stopPropagation()
    apply()
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKey, true)
  if (stage.value) {
    observer = new ResizeObserver(([entry]) => {
      stageSize.value = { w: entry.contentRect.width, h: entry.contentRect.height }
    })
    observer.observe(stage.value)
  }
})
onUnmounted(() => {
  window.removeEventListener('keydown', onKey, true)
  observer?.disconnect()
})

// The chart was deleted (by an agent, or undo) while the window was open.
const gone = computed(() => !chart.value)
</script>

<template>
  <Teleport to="body">
    <div class="cpm-backdrop" @mousedown.self="cancel">
      <div class="cpm" role="dialog" aria-modal="true" :aria-label="`Edit chart ${original.name}`">
        <header class="cpm-header">
          <span class="cpm-title">Edit chart <strong>{{ original.name }}</strong></span>
          <span v-if="dirty" class="cpm-dirty">Unsaved changes</span>
          <div class="cpm-spacer" />
          <div class="cpm-seg" role="group" aria-label="Preview size">
            <button :class="{ active: sizeMode === 'card' }" title="The chart at its size on the canvas" @click="sizeMode = 'card'">Card size</button>
            <button :class="{ active: sizeMode === 'fill' }" title="The chart filling the preview" @click="sizeMode = 'fill'">Fill</button>
          </div>
          <button class="cpm-btn" title="Discard changes (Esc)" @click="cancel">Cancel</button>
          <button class="cpm-btn primary" :disabled="gone" title="Save to the chart (⌘S)" @click="apply">Apply</button>
        </header>

        <div v-if="confirmingDiscard" class="cpm-confirm">
          <span>Discard your changes to this chart?</span>
          <button class="cpm-btn" @click="confirmingDiscard = false">Keep editing</button>
          <button class="cpm-btn danger" @click="finish">Discard</button>
        </div>
        <div v-else-if="gone" class="cpm-confirm">
          <span>This chart was deleted from the canvas.</span>
          <button class="cpm-btn" @click="finish">Close</button>
        </div>

        <div class="cpm-body">
          <aside class="cpm-settings">
            <ChartPropertiesPanel :draft="draft" embedded />
          </aside>
          <section ref="stage" class="cpm-stage">
            <div class="cpm-card-wrap">
              <ChartCard :node="draft" preview />
            </div>
            <p v-if="result?.error" class="cpm-error">{{ result.error }}</p>
          </section>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.cpm-backdrop {
  position: fixed;
  inset: 0;
  z-index: 900;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.45);
}

.cpm {
  width: min(1400px, 90vw);
  height: 86vh;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 12px;
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.5);
  overflow: hidden;
}

.cpm-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}
.cpm-title { font-size: 13px; color: var(--text-secondary); }
.cpm-title strong { color: var(--text-primary); font-weight: 600; }
.cpm-dirty { font-size: 11px; color: var(--text-muted); }
.cpm-spacer { flex: 1; }

.cpm-seg {
  display: flex;
  border: 1px solid var(--border);
  border-radius: 6px;
  overflow: hidden;
}
.cpm-seg button {
  padding: 4px 10px;
  font-size: 12px;
  color: var(--text-secondary);
  background: transparent;
  border: none;
  cursor: pointer;
}
.cpm-seg button + button { border-left: 1px solid var(--border); }
.cpm-seg button.active { color: var(--text-primary); background: var(--surface-2); }

.cpm-btn {
  padding: 5px 14px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 6px;
  cursor: pointer;
}
.cpm-btn:hover:not(:disabled) { border-color: var(--text-muted); }
.cpm-btn:disabled { opacity: 0.4; cursor: not-allowed; }
.cpm-btn.primary { color: #fff; background: var(--accent); border-color: var(--accent); }
.cpm-btn.primary:hover:not(:disabled) { background: var(--accent-hover); }
.cpm-btn.danger { color: #fff; background: var(--error, #f85149); border-color: var(--error, #f85149); }

.cpm-confirm {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  font-size: 12.5px;
  color: var(--text-primary);
  background: rgba(240, 168, 0, 0.12);
  border-bottom: 1px solid rgba(240, 168, 0, 0.3);
}
.cpm-confirm span { flex: 1; }

.cpm-body {
  flex: 1;
  min-height: 0;
  display: flex;
}

.cpm-settings {
  width: 380px;
  flex-shrink: 0;
  border-right: 1px solid var(--border);
  overflow: hidden;
}

.cpm-stage {
  flex: 1;
  min-width: 0;
  position: relative;
  overflow: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background-color: var(--canvas-bg);
  background-image: radial-gradient(circle, var(--border) 1px, transparent 1.25px);
  background-size: 24px 24px;
}

.cpm-card-wrap { flex-shrink: 0; }

.cpm-error {
  max-width: 80%;
  margin-top: 12px;
  font-family: var(--font-mono);
  font-size: 11.5px;
  color: var(--error, #f85149);
  white-space: pre-wrap;
}
</style>
