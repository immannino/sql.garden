<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { IS_DESKTOP } from '../lib/env'
import { codeItems, type BundleNode } from '../lib/bundle'

// Shows the code in an import before any of it is on the canvas.
const props = defineProps<{
  source: string
  nodes: BundleNode[]
  /** What accepting does, when it isn't an import: save a template as a
      workspace, open a workspace folder for the first time, or run SQL that
      has arrived in an open one. */
  purpose?: 'save' | 'open' | 'changed'
}>()
const emit = defineEmits<{ cancel: []; confirm: []; always: [] }>()

const items = computed(() => codeItems(props.nodes))
const atOnce = computed(() => items.value.filter((i) => i.runsAtOnce).length)
const flagged = computed(() => items.value.filter((i) => i.warnings.length).length)

const cancelBtn = ref<HTMLButtonElement | null>(null)
function onWindowKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    emit('cancel')
    return
  }
  if (e.key !== 'Tab' && !(e.target as HTMLElement)?.closest?.('.review-dialog')) {
    e.stopPropagation()
  }
}
onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown, true)
  cancelBtn.value?.focus()
})
onUnmounted(() => window.removeEventListener('keydown', onWindowKeydown, true))

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
</script>

<template>
  <div class="review-backdrop" tabindex="-1" @mousedown.self="purpose !== 'changed' && emit('cancel')" @keydown.stop @keydown.esc.stop="emit('cancel')">
    <div class="review-dialog" role="dialog" aria-modal="true" :aria-label="purpose ? 'Review workspace' : 'Review import'">
      <h3>{{ purpose === 'save' ? 'Review before saving as a workspace' : purpose === 'open' ? 'Review before opening this workspace' : purpose === 'changed' ? 'New SQL in this workspace' : 'Review before importing' }}</h3>
      <code class="review-source">{{ source }}</code>
      <p v-if="purpose === 'open'">
        You haven't opened this folder before. Its queries and charts run when it opens, with access to your
        files and the network. Open it only if you trust where it came from. You won't be asked again for this folder.
      </p>
      <p v-else-if="purpose === 'changed'">
        Files in this folder changed outside sql.garden, and these cards have SQL you haven't seen. It can read
        and write files on your computer and use the network, so run it only if you trust the change.
      </p>
      <p v-else-if="purpose === 'save'">
        A workspace runs its queries and charts when it opens, with access to your files and the network.
        Save only what you trust. Tables are saved as the template has them.
      </p>
      <p v-else-if="items.length">
        This adds {{ plural(nodes.length, 'card') }}.
        <template v-if="atOnce">{{ atOnce }} of them {{ atOnce === 1 ? 'runs' : 'run' }} SQL as soon as you import.</template>
        <template v-if="IS_DESKTOP">SQL can read and write files on your computer, so import</template><template v-else>Import</template>
        only what you trust.
      </p>
      <p v-else>This adds {{ plural(nodes.length, 'card') }}. None of them contain SQL.</p>
      <p v-if="flagged" class="review-flag">{{ plural(flagged, 'item') }} below {{ flagged === 1 ? 'uses' : 'use' }} files or the network, or {{ flagged === 1 ? 'changes' : 'change' }} data.</p>

      <ul v-if="items.length" class="review-list">
        <li v-for="(item, i) in items" :key="i">
          <div class="review-head">
            <strong>{{ item.name }}</strong>
            <span class="review-kind">{{ item.kind }}</span>
            <span class="review-runs">{{ purpose && item.runsAtOnce ? 'Runs when opened' : item.runs }}</span>
            <span v-for="w in item.warnings" :key="w" class="review-warning">{{ w }}</span>
          </div>
          <details v-if="item.spoiler">
            <summary>Show the check’s SQL (it may give away the answer)</summary>
            <pre>{{ item.code }}</pre>
          </details>
          <pre v-else>{{ item.code }}</pre>
        </li>
      </ul>

      <div class="review-actions">
        <button ref="cancelBtn" class="review-cancel" @click="emit('cancel')">{{ purpose === 'changed' ? 'Close Folder' : 'Cancel' }}</button>
        <button v-if="purpose === 'changed'" class="review-cancel" title="Don't review changes to this folder again" @click="emit('always')">Always Trust This Folder</button>
        <button class="review-confirm" @click="emit('confirm')">{{ purpose === 'save' ? 'Save as Workspace…' : purpose === 'open' ? 'Trust and Open' : purpose === 'changed' ? 'Run' : atOnce ? 'Import and Run' : 'Import' }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.review-backdrop {
  position: fixed;
  inset: 0;
  z-index: 9100;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
}
.review-dialog {
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 24px;
  width: 640px;
  max-width: calc(100vw - 40px);
  max-height: calc(100vh - 80px);
  box-shadow: 0 24px 64px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
h3 { font-size: 15px; font-weight: 700; color: var(--text-primary); margin: 0; }
p { font-size: 13px; color: var(--text-secondary); margin: 0; line-height: 1.5; }
.review-source {
  font-size: 11px;
  font-family: var(--font-mono);
  color: var(--accent);
  word-break: break-all;
}
.review-flag { color: var(--text-primary); font-weight: 600; }
.review-list {
  list-style: none;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.review-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 8px; font-size: 12px; color: var(--text-primary); }
.review-kind, .review-runs { font-size: 11px; color: var(--text-muted); }
.review-warning {
  font-size: 11px;
  color: var(--text-primary);
  border: 1px solid #d29922;
  border-radius: 4px;
  padding: 0 5px;
}
pre {
  margin: 4px 0 0;
  padding: 8px 10px;
  font-size: 11px;
  font-family: var(--font-mono);
  color: var(--text-primary);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 5px;
  white-space: pre-wrap;
  word-break: break-word;
}
summary { font-size: 11px; color: var(--text-secondary); cursor: pointer; margin-top: 4px; }
.review-actions { display: flex; justify-content: flex-end; gap: 8px; }
.review-actions button { padding: 6px 16px; font-size: 13px; border-radius: 6px; cursor: pointer; }
.review-cancel { background: var(--surface-2); border: 1px solid var(--border); color: var(--text-primary); }
.review-confirm { background: var(--accent); border: 1px solid transparent; color: white; font-weight: 600; }
</style>
