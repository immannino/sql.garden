<script setup lang="ts">
// One input per variable in a query. An empty box uses the SQL's default.
import { computed } from 'vue'
import { listParams, type Param } from '../lib/params'
import { paramValues } from '../composables/useParams'

const props = defineProps<{ sql: string; cardId: string }>()
const emit = defineEmits<{ change: [name: string, value: string]; run: [] }>()

const params = computed(() => listParams(props.sql))
const values = computed(() => paramValues(props.cardId))
const valueOf = (name: string) => (Object.hasOwn(values.value, name) ? values.value[name] : undefined)

function placeholder(p: Param): string {
  if (p.default !== undefined) return p.default === '' ? '(empty)' : p.default
  return p.null || p.optional ? 'NULL' : p.type === 'text' ? 'value' : p.type
}
const needed = (p: Param) => p.default === undefined && !p.null && !p.optional && !valueOf(p.name)

const changed = (name: string, e: Event) => emit('change', name, (e.target as HTMLInputElement).value)
</script>

<template>
  <div v-if="params.length" class="params" @mousedown.stop @keydown.stop>
    <label v-for="p in params" :key="p.name" class="param">
      <span class="param-name">{{ p.name }}</span>
      <select v-if="p.type === 'bool'" :value="valueOf(p.name) ?? ''" :class="{ needed: needed(p) }" @change="changed(p.name, $event)">
        <option value="">{{ placeholder(p) }}</option>
        <option value="true">true</option>
        <option value="false">false</option>
      </select>
      <input
        v-else
        :value="valueOf(p.name) ?? ''"
        :placeholder="placeholder(p)"
        :class="{ needed: needed(p) }"
        spellcheck="false"
        autocomplete="off"
        autocapitalize="off"
        @input="changed(p.name, $event)"
        @keydown.enter="emit('run')"
      />
    </label>
  </div>
</template>

<style scoped>
.params { display: flex; flex-wrap: wrap; gap: 4px 10px; padding: 5px 10px; border-top: 1px solid var(--border); }
.param { display: flex; align-items: center; gap: 4px; min-width: 0; font-size: 11px; color: var(--text-muted); }
.param-name { font-family: var(--font-mono, monospace); }
.param input, .param select {
  width: 110px;
  padding: 1px 5px;
  font: inherit;
  color: var(--text-primary);
  background: var(--surface-0, transparent);
  border: 1px solid var(--border);
  border-radius: 4px;
}
.param .needed { border-color: var(--accent); }
</style>
