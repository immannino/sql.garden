<script setup lang="ts">
import { ref, watch, onMounted, onUnmounted } from 'vue'
import { EditorView, keymap } from '@codemirror/view'
import { EditorState, Prec, Compartment } from '@codemirror/state'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { tags } from '@lezer/highlight'
import { basicSetup } from 'codemirror'
import { sql, PostgreSQL } from '@codemirror/lang-sql'

import { IS_DESKTOP } from '../lib/env'
import { DUCKDB_FUNCTIONS } from '../lib/duckdbFunctions'
import { POSTGRES_FUNCTIONS } from '../lib/postgresFunctions'
import { columnSource } from '../lib/sqlCompletions'
import type { CompletionSource } from '@codemirror/autocomplete'

const props = defineProps<{
  modelValue: string
  height?: number
  schema?: Record<string, readonly string[]>
  /** The SQL runs on a Postgres server, so suggest its functions. */
  postgres?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
  /** ⌘/Ctrl+Enter, with the highlighted text when there is some. */
  'run': [selection?: string]
  /** Whether any text is highlighted. */
  'selection': [has: boolean]
}>()

const container = ref<HTMLElement>()
let view: EditorView | null = null

const sqlCompartment = new Compartment()

function makeSqlExt(schema?: Record<string, readonly string[]>) {
  return [
    sql({ dialect: PostgreSQL, schema: schema ?? {} }),
    PostgreSQL.language.data.of({ autocomplete: props.postgres ? postgresFunctions : duckdbFunctions }),
    PostgreSQL.language.data.of({ autocomplete: columnSource(schema ?? {}) }),
  ]
}

const theme = EditorView.theme({
  '&': {
    backgroundColor: 'transparent',
    color: 'var(--text-primary)',
    height: '100%',
  },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': {
    fontFamily: 'var(--font-mono, "JetBrains Mono", ui-monospace, monospace)',
    fontSize: '12px',
    lineHeight: '1.55',
    overflow: 'auto',
  },
  '.cm-content': {
    caretColor: '#58a6ff',
    padding: '5px 0',
    minHeight: '48px',
  },
  '.cm-line': { padding: '0 8px' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: '#58a6ff' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': {
    backgroundColor: 'rgba(88, 166, 255, 0.22)',
  },
  '.cm-activeLine': { backgroundColor: 'rgba(255,255,255,0.04)' },
  '.cm-activeLineGutter': { backgroundColor: 'rgba(255,255,255,0.04)' },
  '.cm-gutters': {
    backgroundColor: 'rgba(0,0,0,0.18)',
    color: '#4a5568',
    border: 'none',
    borderRight: '1px solid rgba(48,54,61,0.9)',
  },
  '.cm-lineNumbers .cm-gutterElement': {
    padding: '0 8px 0 4px',
    minWidth: '28px',
  },
  '.cm-matchingBracket': {
    color: 'inherit',
    backgroundColor: 'rgba(88,166,255,0.18)',
    outline: '1px solid rgba(88,166,255,0.35)',
    borderRadius: '2px',
  },
  '.cm-searchMatch': {
    backgroundColor: 'rgba(247,185,85,0.2)',
    outline: '1px solid rgba(247,185,85,0.4)',
  },
  '.cm-searchMatch.cm-searchMatch-selected': {
    backgroundColor: 'rgba(247,185,85,0.35)',
  },
  '.cm-tooltip': {
    backgroundColor: '#1c2128',
    border: '1px solid #30363d',
    borderRadius: '4px',
    boxShadow: '0 4px 16px rgba(0,0,0,0.5)',
  },
  '.cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]': {
    backgroundColor: 'rgba(88,166,255,0.15)',
  },
  '.cm-completionIcon': { paddingRight: '4px' },
}, { dark: true })

// Function completions — require 2+ chars so they don't drown out
// context-sensitive schema completions; boost -1 keeps them below schema results.
function functionSource(names: readonly string[], detail: string): CompletionSource {
  const options = names.map((label) => ({ label, type: 'function', detail, boost: -1 }))
  return (context) => {
    const word = context.matchBefore(/\w+/)
    if (!word || word.to - word.from < 2) return null
    return { from: word.from, options, filter: true }
  }
}
const duckdbFunctions = functionSource(DUCKDB_FUNCTIONS, 'DuckDB')
const postgresFunctions = functionSource(POSTGRES_FUNCTIONS, 'Postgres')

const sqlHighlight = Prec.highest(
  syntaxHighlighting(
    HighlightStyle.define([
      { tag: tags.keyword,            color: 'var(--sql-keyword)', fontWeight: '600' },
      { tag: tags.operatorKeyword,    color: 'var(--sql-keyword)', fontWeight: '600' },
      { tag: tags.string,             color: 'var(--sql-string)' },
      { tag: tags.number,             color: 'var(--sql-number)' },
      { tag: tags.comment,            color: 'var(--text-muted)', fontStyle: 'italic' },
      { tag: tags.operator,           color: 'var(--sql-keyword)' },
      { tag: tags.punctuation,        color: 'var(--text-secondary)' },
      { tag: tags.name,               color: 'var(--text-primary)' },
      { tag: tags.variableName,       color: 'var(--sql-name)' },
      { tag: tags.typeName,           color: 'var(--sql-name)' },
      { tag: tags.function(tags.name),color: 'var(--sql-function)' },
      { tag: tags.bool,               color: 'var(--sql-literal)' },
      { tag: tags.null,               color: 'var(--sql-literal)' },
      { tag: tags.special(tags.string), color: 'var(--sql-string)' },
    ])
  )
)

// ── Clipboard helpers ─────────────────────────────────────────────────────────
// CodeMirror's copy/cut/paste keymaps use these. On desktop they go through the
// Go clipboard, which avoids WKWebView's paste-permission popup that
// navigator.clipboard.readText() triggers; on web they use the Clipboard API.
// (Plain <input>/<textarea> rely on the native Edit menu set in app.go.)

async function clipboardRead(): Promise<string> {
  if (IS_DESKTOP) {
    const { ClipboardGet } = await import('../../bindings/sql.garden/app')
    return ClipboardGet()
  }
  return navigator.clipboard.readText().catch(() => '')
}

async function clipboardWrite(text: string): Promise<void> {
  if (IS_DESKTOP) {
    const { ClipboardSet } = await import('../../bindings/sql.garden/app')
    ClipboardSet(text)
  } else {
    navigator.clipboard.writeText(text).catch(() => {})
  }
}

const clipboardKeymap = Prec.highest(keymap.of([
  {
    key: 'Mod-c',
    run(view) {
      const { from, to } = view.state.selection.main
      const text = view.state.sliceDoc(from, to)
      if (text) clipboardWrite(text)
      return true
    },
  },
  {
    key: 'Mod-x',
    run(view) {
      const { from, to } = view.state.selection.main
      const text = view.state.sliceDoc(from, to)
      if (text) {
        clipboardWrite(text)
        view.dispatch({ changes: { from, to, insert: '' } })
      }
      return true
    },
  },
  {
    key: 'Mod-v',
    run(view) {
      clipboardRead().then((text) => {
        if (!text) return
        const { from, to } = view.state.selection.main
        view.dispatch({
          changes: { from, to, insert: text },
          selection: { anchor: from + text.length },
        })
      })
      return true
    },
  },
]))

/** The highlighted text, or '' when there is none. */
function selection(): string {
  if (!view) return ''
  const { from, to } = view.state.selection.main
  return view.state.sliceDoc(from, to).trim()
}
defineExpose({ selection })

// Prec.highest so our Mod-Enter overrides defaultKeymap's insertBlankLine binding
const runKeymap = Prec.highest(keymap.of([
  {
    key: 'Mod-Enter',
    run() { emit('run', selection() || undefined); return true },
  },
]))

function createView(parent: HTMLElement) {
  const state = EditorState.create({
    doc: props.modelValue,
    extensions: [
      basicSetup,
      sqlCompartment.of(makeSqlExt(props.schema)),
      theme,
      sqlHighlight,
      clipboardKeymap,
      runKeymap,
      EditorView.updateListener.of((update) => {
        if (update.selectionSet || update.docChanged) emit('selection', !update.state.selection.main.empty)
        if (update.docChanged) {
          emit('update:modelValue', update.state.doc.toString())
        }
      }),
      EditorView.lineWrapping,
    ],
  })
  return new EditorView({ state, parent })
}

onMounted(() => {
  if (!container.value) return
  view = createView(container.value)
})

onUnmounted(() => {
  view?.destroy()
  view = null
})

// Live schema updates — reconfigure the sql() extension in-place
watch([() => props.schema, () => props.postgres], ([newSchema]) => {
  view?.dispatch({ effects: sqlCompartment.reconfigure(makeSqlExt(newSchema)) })
})

// Sync external modelValue changes (e.g. loading a different node)
// The echo of what was just typed already matches the document.
watch(() => props.modelValue, (newVal) => {
  if (!view) return
  const current = view.state.doc.toString()
  if (current !== newVal) {
    view.dispatch({
      changes: { from: 0, to: current.length, insert: newVal },
    })
  }
})
</script>

<template>
  <div
    ref="container"
    class="sql-editor-wrap"
    :style="height ? { height: `${height}px` } : {}"
  />
</template>

<style scoped>
.sql-editor-wrap {
  width: 100%;
  overflow: hidden;
  border-radius: 0;
}

.sql-editor-wrap :deep(.cm-editor) {
  height: 100%;
}

.sql-editor-wrap :deep(.cm-scroller) {
  height: 100%;
}
</style>
