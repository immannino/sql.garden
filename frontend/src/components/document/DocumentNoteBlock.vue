<script setup lang="ts">
import { documentContext } from './context'
import { computed, nextTick, onUnmounted, ref, watch, inject } from 'vue'
import { renderMarkdown } from '../../lib/markdown'
import { useSchemaStore, type MarkdownNode } from '../../stores/schema'

const props = defineProps<{ node: MarkdownNode }>()
const schemaStore = useSchemaStore()
const context = inject(documentContext, null)

const isEditing = ref(!props.node.content.trim())
const localContent = ref(props.node.content)
const textareaRef = ref<HTMLTextAreaElement | null>(null)

watch(() => props.node.content, (v) => {
  if (v !== localContent.value) localContent.value = v
})

const rendered = computed(() => renderMarkdown(localContent.value))

let contentTimer: ReturnType<typeof setTimeout> | null = null
function onContentInput() {
  resizeTextarea()
  if (contentTimer) clearTimeout(contentTimer)
  contentTimer = setTimeout(() => {
    contentTimer = null
    schemaStore.updateMarkdownContent(props.node.id, localContent.value, true)
  }, 300)
}

function resizeTextarea() {
  const el = textareaRef.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.max(96, el.scrollHeight)}px`
}

const reading = computed(() => context?.editing.value === false)

function enterEdit() {
  if (reading.value) return
  isEditing.value = true
  nextTick(() => {
    resizeTextarea()
    textareaRef.value?.focus()
  })
}

function exitEdit() {
  if (contentTimer) { clearTimeout(contentTimer); contentTimer = null }
  if (localContent.value !== props.node.content) {
    schemaStore.updateMarkdownContent(props.node.id, localContent.value, true)
  }
  isEditing.value = false
}

// ── Rename ────────────────────────────────────────────────────────────────────
const isRenaming = ref(false)
const renameValue = ref('')
const renameInputRef = ref<HTMLInputElement | null>(null)

function startRename() {
  isRenaming.value = true
  renameValue.value = props.node.name
  nextTick(() => renameInputRef.value?.select())
}

function commitRename() {
  if (!isRenaming.value) return
  const next = renameValue.value.trim()
  isRenaming.value = false
  if (next && next !== props.node.name) schemaStore.renameNode(props.node.id, next)
}

function onRenameKey(e: KeyboardEvent) {
  if (e.key === 'Enter') { e.preventDefault(); commitRename() }
  if (e.key === 'Escape') { isRenaming.value = false }
}

// ── Delete (two-click confirm) ────────────────────────────────────────────────
const deleteConfirm = ref(false)
let deleteTimer: ReturnType<typeof setTimeout> | null = null

function onDelete(e: MouseEvent) {
  if (!deleteConfirm.value) {
    deleteConfirm.value = true
    ;(e?.currentTarget as HTMLElement | null)?.focus()
    deleteTimer = setTimeout(() => { deleteConfirm.value = false }, 3000)
    return
  }
  if (deleteTimer) clearTimeout(deleteTimer)
  if (context?.view.value) context.removeFromView(props.node.id)
  else schemaStore.removeNode(props.node.id)
}

onUnmounted(() => {
  if (contentTimer) {
    clearTimeout(contentTimer)
    contentTimer = null
    if (localContent.value !== props.node.content) {
      schemaStore.updateMarkdownContent(props.node.id, localContent.value, true)
    }
  }
  if (deleteTimer) clearTimeout(deleteTimer)
})
</script>

<template>
  <article class="doc-block doc-note" :data-doc-node-id="node.id">
    <div class="doc-note-bar">
      <span class="doc-accent" :style="{ background: node.color }" />
      <input
        v-if="isRenaming"
        ref="renameInputRef"
        v-model="renameValue"
        class="doc-rename-input"
        aria-label="Note title"
        @keydown="onRenameKey"
        @blur="commitRename"
      />
      <span v-else class="doc-note-label" title="Double-click to rename" @dblclick="startRename">{{ node.name }}</span>
      <span class="doc-spacer" />
      <button type="button" class="doc-btn" @click="isEditing ? exitEdit() : enterEdit()">
        {{ isEditing ? 'Done' : 'Edit' }}
      </button>
      <button
        type="button"
        class="doc-btn danger"
        :class="{ confirming: deleteConfirm }"
        :title="deleteConfirm ? 'Click again to delete' : context?.view.value ? 'Remove from this view' : 'Delete note'"
        @keydown.escape.stop="deleteConfirm = false"
        @click="onDelete"
      >
        {{ deleteConfirm ? (context?.view.value ? 'Remove?' : 'Delete?') : '✕' }}
      </button>
    </div>

    <textarea
      v-if="isEditing && !reading"
      ref="textareaRef"
      v-model="localContent"
      class="doc-note-editor"
      placeholder="Write a note, question, or conclusion in Markdown…"
      @input="onContentInput"
      @keydown.escape.stop="exitEdit"
    />
    <div
      v-else
      class="doc-note-prose"
      @dblclick="enterEdit"
      v-html="rendered || (reading ? '' : '<p class=&quot;doc-note-empty&quot;>Double-click to write a note…</p>')"
    />
  </article>
</template>

<style scoped>
.doc-note {
  border-radius: 8px;
  border: 1px solid transparent;
  padding: 10px 14px;
  transition: border-color 0.12s, background 0.12s;
}
.doc-note:hover,
.doc-note:focus-within {
  border-color: var(--border);
  background: var(--surface-1);
}

.doc-note-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
  opacity: 0.65;
  transition: opacity 0.12s;
}
.doc-note:hover .doc-note-bar,
.doc-note:focus-within .doc-note-bar {
  opacity: 1;
}

.doc-accent {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.doc-note-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-muted);
  cursor: text;
}

.doc-rename-input {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text-primary);
  background: var(--surface-0);
  border: 1px solid var(--accent);
  border-radius: 4px;
  padding: 1px 6px;
  outline: none;
}

.doc-spacer { flex: 1; }

.doc-btn {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 4px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-secondary);
  cursor: pointer;
}
.doc-btn:hover { color: var(--text-primary); border-color: var(--text-muted); }
.doc-btn.danger.confirming {
  background: rgba(248, 81, 73, 0.16);
  border-color: var(--error, #f85149);
  color: var(--error, #f85149);
}

.doc-note-editor {
  width: 100%;
  min-height: 96px;
  resize: vertical;
  box-sizing: border-box;
  padding: 10px 12px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--surface-0);
  color: var(--text-primary);
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 12.5px;
  line-height: 1.55;
  outline: none;
}
.doc-note-editor:focus { border-color: var(--accent); }

.doc-note-prose {
  color: var(--text-primary);
  font-size: 14px;
  line-height: 1.65;
  cursor: text;
  user-select: text;
}
.doc-note-prose :deep(h1) { font-size: 20px; margin: 4px 0 10px; }
.doc-note-prose :deep(h2) { font-size: 17px; margin: 12px 0 8px; }
.doc-note-prose :deep(h3) { font-size: 14.5px; margin: 10px 0 6px; }
.doc-note-prose :deep(p) { margin: 0 0 8px; }
.doc-note-prose :deep(p:last-child) { margin-bottom: 0; }
.doc-note-prose :deep(ul),
.doc-note-prose :deep(ol) { margin: 4px 0 8px; padding-left: 22px; }
.doc-note-prose :deep(code) {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 12.5px;
  background: var(--surface-2);
  padding: 1px 4px;
  border-radius: 3px;
}
.doc-note-prose :deep(pre) {
  background: var(--surface-0);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 8px 10px;
  overflow-x: auto;
}
.doc-note-prose :deep(pre code) { background: none; padding: 0; }
.doc-note-prose :deep(blockquote) {
  margin: 8px 0;
  padding: 4px 12px;
  border-left: 3px solid var(--accent);
  color: var(--text-secondary);
}
.doc-note-prose :deep(table) {
  border-collapse: collapse;
  font-size: 12.5px;
  margin: 8px 0;
}
.doc-note-prose :deep(th),
.doc-note-prose :deep(td) {
  border: 1px solid var(--border);
  padding: 4px 8px;
}
.doc-note-prose :deep(.doc-note-empty) {
  color: var(--text-muted);
  font-style: italic;
}
</style>
