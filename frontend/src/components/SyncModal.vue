<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { SharedChanges } from '../../bindings/sql.garden/models'

// The canvas is saved, and autosave stopped, while this is open.
const emit = defineEmits<{ close: []; synced: [] }>()

const changes = ref<SharedChanges | null>(null)
const keep = ref<Record<string, boolean>>({})
const busy = ref(true)
const error = ref('')
// Once a sync has been tried the files may differ from the canvas, so closing
// reloads.
const touched = ref(false)
const dialog = ref<HTMLElement | null>(null)

const bindings = () => import('../../bindings/sql.garden/app') // desktop only
const message = (e: unknown) => String(e instanceof Error ? e.message : e)
const nothing = (c: SharedChanges) => !c.incoming?.length && !c.conflicts?.length

onMounted(async () => {
  dialog.value?.focus()
  try {
    const app = await bindings()
    const found = await app.CheckSharedWorkspace()
    // No files to change, though the repository may have moved on.
    if (nothing(found)) await app.SyncSharedWorkspace(found, [])
    for (const file of found.conflicts ?? []) keep.value[file] = true
    changes.value = found
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
})

function close() {
  if (busy.value) return
  if (touched.value) emit('synced')
  else emit('close')
}

async function sync() {
  if (busy.value || !changes.value) return
  busy.value = true
  touched.value = true
  error.value = ''
  try {
    const app = await bindings()
    await app.SyncSharedWorkspace(changes.value, Object.keys(keep.value).filter(f => keep.value[f]))
    emit('synced')
  } catch (e) {
    error.value = message(e)
    busy.value = false
  }
}
</script>

<template>
  <div class="sync-backdrop" @mousedown.self="close" @keydown.esc="close">
    <div ref="dialog" class="sync-modal" role="dialog" aria-label="Sync Shared Workspace" tabindex="-1">
      <h2>Sync Shared Workspace</h2>
      <p v-if="busy">{{ changes ? 'Updating…' : 'Checking the repository…' }}</p>
      <template v-else-if="changes">
        <p v-if="nothing(changes)">Nothing to update.</p>
        <template v-if="changes.incoming?.length">
          <p>Updated in the repository:</p>
          <ul>
            <li v-for="file in changes.incoming" :key="file">{{ file }}</li>
          </ul>
        </template>
        <template v-if="changes.conflicts?.length">
          <p>Changed both here and in the repository:</p>
          <ul>
            <li v-for="file in changes.conflicts" :key="file" class="conflict">
              <span>{{ file }}</span>
              <label><input v-model="keep[file]" type="radio" :name="file" :value="true" /> Keep mine</label>
              <label><input v-model="keep[file]" type="radio" :name="file" :value="false" /> Use theirs</label>
            </li>
          </ul>
        </template>
      </template>
      <p v-if="error" class="sync-error">{{ error }}</p>
      <div class="sync-actions">
        <button type="button" class="sync-btn" :disabled="busy" @click="close">
          {{ changes && !nothing(changes) ? 'Cancel' : 'Close' }}
        </button>
        <button v-if="changes && !nothing(changes)" type="button" class="sync-btn primary" :disabled="busy" @click="sync">Sync</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sync-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}
.sync-modal {
  width: 520px;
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
p, li { font-size: 12px; color: var(--text-muted); margin: 0; }
ul { margin: 0; padding: 0; list-style: none; max-height: 220px; overflow: auto; color: var(--text-primary); }
li { color: var(--text-primary); padding: 3px 0; overflow-wrap: anywhere; }
.conflict { display: flex; gap: 12px; align-items: center; }
.conflict span { flex: 1; }
.conflict label { white-space: nowrap; color: var(--text-muted); }
.sync-error { color: #e5534b; white-space: pre-wrap; overflow-wrap: anywhere; }
.sync-actions { display: flex; justify-content: flex-end; gap: 8px; }
.sync-btn {
  font-size: 12px;
  padding: 5px 12px;
  border: 1px solid var(--border);
  border-radius: 5px;
  background: transparent;
  color: var(--text-primary);
  cursor: pointer;
}
.sync-btn.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
.sync-btn:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
