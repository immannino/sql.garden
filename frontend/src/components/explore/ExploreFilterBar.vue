<script setup lang="ts">
// Tab-level filter bar for Explore: one input per named query variable used
// across the tab's panes. Values take effect only on Apply (never on open, tab
// switch, or typing); Reset clears them back to pane/SQL defaults.
import { computed, reactive, watch } from 'vue'
import {
  affectedPaneIds,
  filterPlaceholder,
  panesUsingNames,
  validateTabFilters,
  type TabFilter,
} from '../../lib/exploreFilters'
import { clearParamValues, paramValues, setParamValues, tabParams } from '../../composables/useParams'

const props = defineProps<{
  tabId: string
  workspaceKey: string
  filters: TabFilter[]
}>()

const emit = defineEmits<{
  apply: [paneIds: string[]]
  reset: [paneIds: string[]]
}>()

const draft = reactive<Record<string, string>>({})
const errors = reactive<Record<string, string>>({})

const applied = computed(() => paramValues(tabParams(props.tabId)))
const draftValue = (name: string) => (Object.hasOwn(draft, name) ? draft[name] : '')
const appliedValue = (name: string) => (Object.hasOwn(applied.value, name) ? applied.value[name] : '')
const isDirty = (name: string) => draftValue(name) !== appliedValue(name)
const isActive = (name: string) => appliedValue(name) !== ''

function syncFromApplied() {
  for (const k of Object.keys(draft)) delete draft[k]
  for (const k of Object.keys(errors)) delete errors[k]
  for (const [k, v] of Object.entries(applied.value)) draft[k] = v
}

watch([() => props.tabId, () => props.workspaceKey], syncFromApplied, { immediate: true })

watch(
  () => props.filters,
  (list) => {
    const validNames = new Set(list.map((f) => f.name))
    for (const f of list) {
      if (!Object.hasOwn(draft, f.name)) draft[f.name] = appliedValue(f.name)
    }
    for (const k of Object.keys(errors)) {
      if (!validNames.has(k)) delete errors[k]
    }
  },
  { immediate: true },
)

const errorMessages = computed(() => Object.values(errors))
const hasDirty = computed(() => props.filters.some((f) => isDirty(f.name)))
const hasApplied = computed(() => props.filters.some((f) => isActive(f.name)))
const hasAnyDraft = computed(() => props.filters.some((f) => draftValue(f.name) !== ''))
const canApply = computed(() => hasDirty.value || hasApplied.value)
const canReset = computed(() => hasAnyDraft.value || hasApplied.value || errorMessages.value.length > 0)

function onInput(name: string, value: string) {
  draft[name] = value
  delete errors[name]
}

function onApply() {
  for (const k of Object.keys(errors)) delete errors[k]
  const nextErrors = validateTabFilters(props.filters, draft)
  if (Object.keys(nextErrors).length) {
    Object.assign(errors, nextErrors)
    return
  }
  const affected = affectedPaneIds(props.filters, applied.value, draft)
  const nextValues: Record<string, string> = { ...applied.value }
  for (const f of props.filters) nextValues[f.name] = draftValue(f.name)
  setParamValues(tabParams(props.tabId), nextValues)
  if (affected.length) emit('apply', affected)
}

function applyValues(values: Readonly<Record<string, string>>) {
  let updated = false
  for (const [name, value] of Object.entries(values)) {
    if (!props.filters.some((f) => f.name === name)) continue
    onInput(name, value)
    updated = true
  }
  if (updated) onApply()
}

function onReset() {
  const prevActive = new Set(props.filters.filter((f) => isActive(f.name)).map((f) => f.name))
  const affected = panesUsingNames(props.filters, prevActive)
  for (const k of Object.keys(draft)) delete draft[k]
  for (const k of Object.keys(errors)) delete errors[k]
  for (const f of props.filters) draft[f.name] = ''
  clearParamValues(tabParams(props.tabId))
  if (affected.length) emit('reset', affected)
}

defineExpose({ applyValues })
</script>

<template>
  <div v-if="filters.length" class="filter-bar" role="region" aria-label="Tab filters" @mousedown.stop @keydown.stop>
    <div class="filter-row">
      <span class="filter-label">Filters</span>
      <label v-for="f in filters" :key="f.name" class="filter-field" :title="`${f.name} (${f.type})`">
        <span class="filter-name">{{ f.name }}</span>
        <select
          v-if="f.type === 'bool'"
          :value="draftValue(f.name)"
          :aria-label="f.name"
          :aria-invalid="!!errors[f.name]"
          :class="{ invalid: !!errors[f.name], active: isActive(f.name) && !isDirty(f.name), dirty: isDirty(f.name) }"
          @change="onInput(f.name, ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ filterPlaceholder(f) }}</option>
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
        <input
          v-else
          type="text"
          :inputmode="f.type === 'int' ? 'numeric' : f.type === 'number' ? 'decimal' : undefined"
          :value="draftValue(f.name)"
          :placeholder="filterPlaceholder(f)"
          :aria-label="f.name"
          :aria-invalid="!!errors[f.name]"
          :class="{ invalid: !!errors[f.name], active: isActive(f.name) && !isDirty(f.name), dirty: isDirty(f.name) }"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          @input="onInput(f.name, ($event.target as HTMLInputElement).value)"
          @keydown.enter.prevent="onApply"
        />
      </label>
      <div class="filter-actions">
        <button type="button" class="pane-btn primary" :disabled="!canApply" @click="onApply">Apply</button>
        <button type="button" class="pane-btn" :disabled="!canReset" @click="onReset">Reset</button>
      </div>
    </div>
    <p v-if="errorMessages.length" class="filter-errors" role="alert">{{ errorMessages.join(' · ') }}</p>
  </div>
</template>

<style scoped>
.filter-bar {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 5px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-1);
}
.filter-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
}
.filter-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.filter-field {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  color: var(--text-muted);
}
.filter-name {
  font-family: var(--font-mono, ui-monospace, monospace);
}
.filter-field input,
.filter-field select {
  width: 120px;
  padding: 2px 6px;
  font: inherit;
  color: var(--text-primary);
  background: var(--surface-0, var(--surface-2));
  border: 1px solid var(--border);
  border-radius: 4px;
}
.filter-field .active {
  border-color: var(--accent);
}
.filter-field .dirty {
  border-color: var(--accent);
  border-style: dashed;
}
.filter-field .invalid {
  border-color: var(--error, #f85149);
}
.filter-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}
.filter-errors {
  margin: 0;
  font-size: 11.5px;
  color: var(--error, #f85149);
}
</style>
