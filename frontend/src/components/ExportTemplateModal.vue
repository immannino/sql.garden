<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { ExploreLayout } from '../lib/exploreLayout'
import type { ExportTemplateResult } from '../../bindings/sql.garden/models'

const props = defineProps<{
  canvasName: string
  multiCanvas?: boolean
  locked?: boolean
  defaultTitle?: string
  explore: ExploreLayout[]
  paramCards: string[]
  prepare?: () => Promise<void>
}>()

const emit = defineEmits<{ close: [] }>()

const title = ref((props.defaultTitle ?? props.canvasName ?? '').trim().slice(0, 80))
const description = ref('')
const author = ref('')
const license = ref('CC-BY-4.0')
const busy = ref(false)
const error = ref('')
const result = ref<ExportTemplateResult | null>(null)
const titleInput = ref<HTMLInputElement | null>(null)

onMounted(() => titleInput.value?.focus())

const canSubmit = computed(() =>
  !props.locked &&
  !busy.value &&
  title.value.trim().length > 0 &&
  title.value.trim().length <= 80 &&
  description.value.trim().length > 0 &&
  description.value.trim().length <= 300 &&
  author.value.trim().length > 0 &&
  license.value.trim().length > 0,
)

function close() {
  if (!busy.value) emit('close')
}

async function submit() {
  if (!canSubmit.value) return
  busy.value = true
  error.value = ''
  try {
    await props.prepare?.()
    const { ExportAsTemplate } = await import('../../bindings/sql.garden/app') // desktop only
    const res = await ExportAsTemplate({
      title: title.value.trim(),
      description: description.value.trim(),
      author: author.value.trim(),
      license: license.value.trim(),
      explore: props.explore,
      paramCards: props.paramCards,
    })
    if (res.path) result.value = res
  } catch (e) {
    error.value = String(e instanceof Error ? e.message : e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="export-backdrop" @mousedown.self="close" @keydown.esc="close">
    <div v-if="result" class="export-modal" role="dialog" aria-label="Export as Template">
      <h2>{{ result.problems?.length ? 'Template exported with problems' : 'Template exported' }}</h2>
      <p class="export-summary">
        Wrote {{ result.tables }} {{ result.tables === 1 ? 'table' : 'tables' }},
        {{ result.nodes }} {{ result.nodes === 1 ? 'card' : 'cards' }}<template v-if="result.explore">,
        {{ result.explore }} Explore {{ result.explore === 1 ? 'tab' : 'tabs' }}</template>.
      </p>
      <code class="export-path">{{ result.path }}</code>

      <div v-if="result.problems?.length" class="export-section problems">
        <h3>Validation problems ({{ result.problems.length }})</h3>
        <ul>
          <li v-for="(p, i) in result.problems" :key="i">{{ p }}</li>
        </ul>
      </div>
      <p v-else class="export-ok">Passed <code>sqlgarden template check</code> with no problems.</p>

      <div v-if="result.omitted?.length" class="export-section">
        <h3>Left out of the template</h3>
        <ul>
          <li v-for="(item, i) in result.omitted" :key="i">{{ item }}</li>
        </ul>
      </div>

      <div class="export-actions">
        <button type="button" class="export-btn primary" @click="close">Done</button>
      </div>
    </div>

    <form v-else class="export-modal" role="dialog" aria-label="Export as Template" @submit.prevent="submit">
      <h2>Export as Template</h2>
      <p>
        Exports the active canvas (<strong>{{ canvasName }}</strong>) only<template v-if="multiCanvas"> — other canvas tabs are not included</template>,
        writing <code>template.json</code>, <code>canvas.json</code>, <code>README.md</code>, and one CSV per table or data card into a new empty folder (max 5 MB).
        Data cards become ordinary tables; ingest cards, server connections, and query-variable values are left out.
      </p>
      <p class="export-error">
        Every row of those tables is written to the folder, including data copied from a server. Check it before you share the template.
      </p>

      <p v-if="locked" class="export-error">
        This window is a template, so file access is off. Save it as a workspace folder first.
      </p>

      <label class="export-field">
        <span>Title <small>{{ title.trim().length }}/80</small></span>
        <input
          ref="titleInput"
          v-model="title"
          class="export-input"
          maxlength="80"
          placeholder="Personal Finance"
          :disabled="busy || locked"
          required
        />
      </label>

      <label class="export-field">
        <span>Description <small>{{ description.trim().length }}/300</small></span>
        <textarea
          v-model="description"
          class="export-input export-textarea"
          maxlength="300"
          rows="3"
          placeholder="A short summary of the data, queries, and charts in this template."
          :disabled="busy || locked"
          required
        />
      </label>

      <div class="export-row">
        <label class="export-field">
          <span>Author</span>
          <input
            v-model="author"
            class="export-input"
            placeholder="Your Name"
            :disabled="busy || locked"
            required
          />
        </label>
        <label class="export-field">
          <span>License</span>
          <input
            v-model="license"
            class="export-input"
            placeholder="CC-BY-4.0"
            :disabled="busy || locked"
            required
          />
        </label>
      </div>

      <p v-if="error" class="export-error">{{ error }}</p>

      <div class="export-actions">
        <button type="button" class="export-btn" :disabled="busy" @click="close">Cancel</button>
        <button type="submit" class="export-btn primary" :disabled="!canSubmit">
          {{ busy ? 'Exporting…' : 'Choose Folder & Export…' }}
        </button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.export-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}
.export-modal {
  width: 500px;
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 64px);
  overflow: auto;
  padding: 18px 20px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.45);
  display: flex;
  flex-direction: column;
  gap: 10px;
}
h2 { font-size: 14px; font-weight: 600; color: var(--text-primary); margin: 0; }
h3 { font-size: 12px; font-weight: 600; color: var(--text-primary); margin: 0 0 4px; }
p { font-size: 12px; color: var(--text-muted); margin: 0; line-height: 1.45; }
code {
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-primary);
}
.export-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
}
.export-field span {
  display: flex;
  justify-content: space-between;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--text-secondary);
}
.export-field small { font-weight: 400; color: var(--text-muted); }
.export-row { display: flex; gap: 10px; }
.export-input {
  font: inherit;
  font-size: 12px;
  padding: 7px 9px;
  background: transparent;
  color: var(--text-primary);
  border: 1px solid var(--border);
  border-radius: 5px;
}
.export-textarea { resize: vertical; min-height: 62px; }
.export-path {
  display: block;
  padding: 6px 8px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 5px;
  overflow-wrap: anywhere;
}
.export-ok { color: #10b981; }
.export-section {
  padding: 8px 10px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 5px;
}
.export-section.problems {
  border-color: rgba(229, 83, 75, 0.45);
  background: rgba(229, 83, 75, 0.08);
}
.export-section.problems h3 { color: #e5534b; }
.export-section ul {
  margin: 0;
  padding-left: 16px;
  max-height: 160px;
  overflow: auto;
}
.export-section li {
  font-size: 11.5px;
  color: var(--text-primary);
  padding: 2px 0;
  overflow-wrap: anywhere;
}
.export-error { color: #e5534b; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 140px; overflow: auto; }
.export-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 2px; }
.export-btn {
  font-size: 12px;
  padding: 5px 12px;
  border: 1px solid var(--border);
  border-radius: 5px;
  background: transparent;
  color: var(--text-primary);
  cursor: pointer;
}
.export-btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
.export-btn:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
