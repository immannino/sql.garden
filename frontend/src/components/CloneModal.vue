<script setup lang="ts">
import { onMounted, ref } from 'vue'

const emit = defineEmits<{ close: []; cloned: [path: string] }>()

const address = ref('')
const busy = ref(false)
const error = ref('')
const input = ref<HTMLInputElement | null>(null)

onMounted(() => input.value?.focus())

// A clone in progress can't be stopped, so the dialog stays up until it ends.
function close() {
  if (!busy.value) emit('close')
}

async function clone() {
  if (busy.value || !address.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    const { CloneWorkspace } = await import('../../bindings/sql.garden/app') // desktop only
    const opened = await CloneWorkspace(address.value)
    // A template has already opened in its own window; a workspace opens here.
    if (opened.path) emit('cloned', opened.path)
    else if (opened.template) emit('close')
  } catch (e) {
    error.value = String(e instanceof Error ? e.message : e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="clone-backdrop" @mousedown.self="close" @keydown.esc="close">
    <form class="clone-modal" role="dialog" aria-label="Open from Git URL" @submit.prevent="clone">
      <h2>Open from Git URL</h2>
      <p>A shared workspace or a template, fetched with your own git. A workspace shows you its SQL before anything runs; a template opens with file and network access off.</p>
      <input
        ref="input"
        v-model="address"
        class="clone-input"
        placeholder="https://github.com/team/queries"
        spellcheck="false"
        autocapitalize="off"
        :disabled="busy"
      />
      <p v-if="error" class="clone-error">{{ error }}</p>
      <div class="clone-actions">
        <button type="button" class="clone-btn" :disabled="busy" @click="close">Cancel</button>
        <button type="submit" class="clone-btn primary" :disabled="busy || !address.trim()">
          {{ busy ? 'Fetching…' : 'Open' }}
        </button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.clone-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}
.clone-modal {
  width: 460px;
  max-width: calc(100vw - 32px);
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
p { font-size: 12px; color: var(--text-muted); margin: 0; }
.clone-input {
  font: inherit;
  font-size: 12px;
  padding: 7px 9px;
  background: transparent;
  color: var(--text-primary);
  border: 1px solid var(--border);
  border-radius: 5px;
}
.clone-error { color: #e5534b; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 120px; overflow: auto; }
.clone-actions { display: flex; justify-content: flex-end; gap: 8px; }
.clone-btn {
  font-size: 12px;
  padding: 5px 12px;
  border: 1px solid var(--border);
  border-radius: 5px;
  background: transparent;
  color: var(--text-primary);
  cursor: pointer;
}
.clone-btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
.clone-btn:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
