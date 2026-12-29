<script setup lang="ts">
// A view's name in its header bar: rename in place, and its menu.
import { computed, nextTick, ref, watch } from 'vue'
import { useViewMenu } from '../composables/useViewMenu'
import { useViewRename } from '../composables/useViewRename'
import { useSchemaStore, type CanvasView } from '../stores/schema'
import ViewMenu from './ViewMenu.vue'

const props = defineProps<{ canvasName: string; view?: CanvasView }>()
const emit = defineEmits<{ duplicate: [id: string] }>()

const schemaStore = useSchemaStore()
const { renamingViewId } = useViewRename()
const { menu, openMenu, closeMenu } = useViewMenu()
const name = ref('')
const input = ref<HTMLInputElement | null>(null)
const naming = computed(() => !!props.view && renamingViewId.value === props.view.id)
watch(naming, (on) => {
  if (!on) return
  name.value = props.view!.name
  nextTick(() => input.value?.select())
}, { immediate: true })

function commit() {
  if (naming.value) schemaStore.renameView(props.view!.id, name.value)
  renamingViewId.value = null
}

defineExpose({ openMenu: (e: MouseEvent) => { if (props.view) openMenu(e, props.view.id) } })
</script>

<template>
  <h1 class="doc-title">
    {{ view ? `${canvasName}:` : canvasName }}
    <template v-if="view">
      <input
        v-if="naming"
        ref="input"
        v-model="name"
        class="doc-view-name"
        aria-label="View name"
        @keydown.stop
        @keydown.enter.prevent="commit"
        @keydown.escape.prevent="renamingViewId = null"
        @blur="commit"
      />
      <span v-else class="doc-view-title" title="Double-click to rename" @dblclick="renamingViewId = view.id">{{ view.name }}</span>
    </template>
  </h1>
  <button v-if="view" type="button" class="view-more" title="View options" aria-label="View options" aria-haspopup="true" :aria-expanded="!!menu" @click="menu ? closeMenu() : openMenu($event, view.id)">
    <svg viewBox="0 0 14 14" width="14" height="14" fill="currentColor"><circle cx="3" cy="7" r="1.3" /><circle cx="7" cy="7" r="1.3" /><circle cx="11" cy="7" r="1.3" /></svg>
  </button>
  <ViewMenu v-if="menu" v-bind="menu" @rename="renamingViewId = $event" @duplicate="emit('duplicate', $event)" @close="closeMenu" />
</template>

<style scoped>
.doc-title { margin: 0; font-size: 14px; font-weight: 600; color: var(--text-primary); white-space: nowrap; }
.doc-view-name { width: 180px; font: inherit; color: var(--text-primary); background: var(--surface-1); border: 1px solid var(--accent); border-radius: 4px; padding: 0 5px; outline: none; }
.view-more { display: flex; align-self: center; padding: 2px 4px; border: none; border-radius: 4px; background: none; color: var(--text-muted); cursor: pointer; }
.view-more:hover, .view-more[aria-expanded="true"] { background: var(--surface-2); color: var(--text-primary); }
</style>
